package rancher

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// error envelope captured from rancher-cli v0.1.0-beta.2 (`auth status -o json`
// with no server configured); note it exits 2, not 3.
const notLoggedInErrorJSON = `{
  "apiVersion": "cli.rancher.io/v1",
  "kind": "Error",
  "data": { "error": {
    "code": "NOT_LOGGED_IN",
    "message": "not logged in and no RANCHER_CLI_URL set",
    "retryable": false
  } }
}`

type fakeCall struct {
	env   []string
	stdin string
	name  string
	args  []string
}

type fakeRunner struct {
	version string
	calls   []fakeCall
	respond func(args []string) (stdout, stderr []byte, code int, err error)
}

func (f *fakeRunner) run(_ context.Context, env []string, stdin io.Reader, name string, args ...string) ([]byte, []byte, int, error) {
	stdinStr := ""
	if stdin != nil {
		b, _ := io.ReadAll(stdin)
		stdinStr = string(b)
	}
	f.calls = append(f.calls, fakeCall{env: env, stdin: stdinStr, name: name, args: args})
	switch {
	case contains(args, "--version"):
		return []byte(f.version), nil, 0, nil
	case contains(args, "use-server"):
		return []byte(`{"apiVersion":"cli.rancher.io/v1","kind":"UseServerResult","data":{}}`), nil, 0, nil
	default:
		return f.respond(args)
	}
}

func newTestClient(t *testing.T, respond func([]string) ([]byte, []byte, int, error)) (*Client, *fakeRunner) {
	t.Helper()
	f := &fakeRunner{version: "rancher version " + RancherCLIVersion, respond: respond}
	c, err := New(Options{Binary: "rancher", ConfigDir: t.TempDir(), runner: f.run})
	require.NoError(t, err)
	return c, f
}

func okResp(body string) func([]string) ([]byte, []byte, int, error) {
	return func([]string) ([]byte, []byte, int, error) { return []byte(body), nil, 0, nil }
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func hasFlagValue(args []string, flag, val string) bool {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag && args[i+1] == val {
			return true
		}
	}
	return false
}

// lastMain returns the last recorded call that is not --version or use-server.
func (f *fakeRunner) lastMain() fakeCall {
	for i := len(f.calls) - 1; i >= 0; i-- {
		if !contains(f.calls[i].args, "--version") && !contains(f.calls[i].args, "use-server") {
			return f.calls[i]
		}
	}
	return fakeCall{}
}

func (f *fakeRunner) useServerCalls() []string {
	var out []string
	for _, c := range f.calls {
		if contains(c.args, "use-server") {
			out = append(out, c.args[len(c.args)-1])
		}
	}
	return out
}

func TestRunSuccess(t *testing.T) {
	c, _ := newTestClient(t, okResp(serverListEmptyJSON))
	env, err := c.Run(context.Background(), CommandSpec{Args: []string{"config", "list-servers"}})
	require.NoError(t, err)
	assert.Equal(t, "ServerList", env.Kind)
}

func TestRunEnforcesJSONOutput(t *testing.T) {
	c, f := newTestClient(t, okResp(serverListEmptyJSON))
	_, err := c.Run(context.Background(), CommandSpec{Args: []string{"get", "clusters"}})
	require.NoError(t, err)
	assert.True(t, hasFlagValue(f.lastMain().args, "-o", "json"), "Run must append -o json")
}

func TestRunAppendsScopeFlags(t *testing.T) {
	c, f := newTestClient(t, okResp(clusterListJSON))
	_, err := c.Run(context.Background(), CommandSpec{
		Args:   []string{"get", "pods"},
		Target: Target{Cluster: "c-local", Namespace: "cattle-system"},
	})
	require.NoError(t, err)
	args := f.lastMain().args
	assert.True(t, hasFlagValue(args, "--cluster", "c-local"))
	assert.True(t, hasFlagValue(args, "--namespace", "cattle-system"))
}

func TestRunSwitchesServerOnlyWhenTargetChanges(t *testing.T) {
	c, f := newTestClient(t, okResp(serverListEmptyJSON))
	ctx := context.Background()

	_, err := c.Run(ctx, CommandSpec{Args: []string{"get", "clusters"}, Target: Target{Server: "dev"}})
	require.NoError(t, err)
	_, err = c.Run(ctx, CommandSpec{Args: []string{"get", "nodes"}, Target: Target{Server: "dev"}})
	require.NoError(t, err)
	_, err = c.Run(ctx, CommandSpec{Args: []string{"get", "clusters"}, Target: Target{Server: "stage"}})
	require.NoError(t, err)

	assert.Equal(t, []string{"dev", "stage"}, f.useServerCalls(),
		"use-server must fire only when the target server changes")
}

func TestRunPassesStdinAndNeverPutsTokenInArgs(t *testing.T) {
	c, f := newTestClient(t, okResp(`{"apiVersion":"cli.rancher.io/v1","kind":"LoginResult","data":{}}`))
	const token = "token-abc12:supersecret"
	_, err := c.Run(context.Background(), CommandSpec{
		Args:  []string{"auth", "login", "dev", "--url", "https://r.example.com", "--token-stdin"},
		Stdin: strings.NewReader(token),
	})
	require.NoError(t, err)
	call := f.lastMain()
	assert.Equal(t, token, call.stdin, "token must reach the CLI via stdin")
	for _, a := range call.args {
		assert.NotContains(t, a, "supersecret", "token must never appear in argv")
	}
}

func TestRunSetsConfigDirEnv(t *testing.T) {
	c, f := newTestClient(t, okResp(serverListEmptyJSON))
	_, err := c.Run(context.Background(), CommandSpec{Args: []string{"config", "list-servers"}})
	require.NoError(t, err)
	found := false
	for _, e := range f.lastMain().env {
		if strings.HasPrefix(e, "RANCHER_CLI_CONFIG_DIR=") && strings.HasSuffix(e, c.configDir) {
			found = true
		}
	}
	assert.True(t, found, "RANCHER_CLI_CONFIG_DIR must be set to the isolated config dir")
}

func TestRunReturnsTypedErrorOnFailure(t *testing.T) {
	c, _ := newTestClient(t, func([]string) ([]byte, []byte, int, error) {
		return []byte(notLoggedInErrorJSON), nil, ExitValidation, nil
	})
	_, err := c.Run(context.Background(), CommandSpec{Args: []string{"auth", "status"}})
	require.Error(t, err)
	var ee *ExitError
	require.True(t, errors.As(err, &ee))
	assert.Equal(t, ExitValidation, ee.ExitCode)
	require.NotNil(t, ee.API)
	assert.Equal(t, "NOT_LOGGED_IN", ee.API.Code)
	assert.True(t, IsNotLoggedIn(err))
}

func TestRunErrorEnvelopeMayArriveOnStderr(t *testing.T) {
	c, _ := newTestClient(t, func([]string) ([]byte, []byte, int, error) {
		return nil, []byte(notLoggedInErrorJSON), ExitValidation, nil
	})
	_, err := c.Run(context.Background(), CommandSpec{Args: []string{"auth", "status"}})
	var ee *ExitError
	require.True(t, errors.As(err, &ee))
	require.NotNil(t, ee.API)
	assert.Equal(t, "NOT_LOGGED_IN", ee.API.Code)
}

func TestRunNonJSONFailureKeepsRawOutput(t *testing.T) {
	c, _ := newTestClient(t, func([]string) ([]byte, []byte, int, error) {
		return nil, []byte("panic: boom"), 1, nil
	})
	_, err := c.Run(context.Background(), CommandSpec{Args: []string{"get", "pods"}})
	var ee *ExitError
	require.True(t, errors.As(err, &ee))
	assert.Equal(t, 1, ee.ExitCode)
	assert.Contains(t, ee.Raw, "panic: boom")
	assert.Nil(t, ee.API)
}

func TestRunRejectsUnknownAPIVersion(t *testing.T) {
	c, _ := newTestClient(t, okResp(`{"apiVersion":"cli.rancher.io/v2","kind":"ServerList","data":[]}`))
	_, err := c.Run(context.Background(), CommandSpec{Args: []string{"config", "list-servers"}})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrIncompatibleAPIVersion))
}
