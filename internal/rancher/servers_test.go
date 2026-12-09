package rancher

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Real `config list-servers -o json` shape (two entries, one current).
const serverListJSON = `{
  "apiVersion": "cli.rancher.io/v1",
  "kind": "ServerList",
  "data": [
    { "current": true,  "name": "dev",   "url": "https://rancher-dev.example.com" },
    { "current": false, "name": "stage", "url": "https://rancher-stage.example.com" }
  ]
}`

func TestListServers(t *testing.T) {
	c, _ := newTestClient(t, okResp(serverListJSON))
	servers, err := c.ListServers(context.Background())
	require.NoError(t, err)
	require.Len(t, servers, 2)
	assert.Equal(t, "dev", servers[0].Name)
	assert.Equal(t, "https://rancher-dev.example.com", servers[0].URL)
	assert.True(t, servers[0].Current)
	assert.False(t, servers[1].Current)
}

func TestListServersEmpty(t *testing.T) {
	c, _ := newTestClient(t, okResp(serverListEmptyJSON))
	servers, err := c.ListServers(context.Background())
	require.NoError(t, err)
	assert.Empty(t, servers)
}

func TestAddServerLogsInViaStdinWithoutTokenInArgs(t *testing.T) {
	c, f := newTestClient(t, okResp(`{"apiVersion":"cli.rancher.io/v1","kind":"LoginResult","data":{}}`))
	const token = "token-abc12:supersecret"
	err := c.AddServer(context.Background(), "dev", "https://rancher-dev.example.com", strings.NewReader(token), AddOptions{})
	require.NoError(t, err)

	call := f.lastMain()
	assert.Equal(t, []string{"auth", "login", "dev", "--url", "https://rancher-dev.example.com", "--token-stdin", "-o", "json"}, call.args)
	assert.Equal(t, token, call.stdin, "token must be piped via stdin")
	for _, a := range call.args {
		assert.NotContains(t, a, "supersecret", "token must never appear in argv")
	}
}

func TestAddServerPassesTLSOptions(t *testing.T) {
	c, f := newTestClient(t, okResp(`{"apiVersion":"cli.rancher.io/v1","kind":"LoginResult","data":{}}`))
	err := c.AddServer(context.Background(), "dev", "https://r.example.com", strings.NewReader("t:s"),
		AddOptions{CACert: "/tmp/ca.pem", NoVerify: true})
	require.NoError(t, err)
	args := f.lastMain().args
	assert.True(t, hasFlagValue(args, "--cacert", "/tmp/ca.pem"))
	assert.True(t, contains(args, "--no-verify"))
}

func TestDeleteServer(t *testing.T) {
	c, f := newTestClient(t, okResp(`{"apiVersion":"cli.rancher.io/v1","kind":"ServerDeleted","data":{}}`))
	err := c.DeleteServer(context.Background(), "stage")
	require.NoError(t, err)
	assert.Equal(t, []string{"config", "delete-server", "stage", "-o", "json"}, f.lastMain().args)
}

func TestServerStatusReportsNotLoggedIn(t *testing.T) {
	c, _ := newTestClient(t, func([]string) ([]byte, []byte, int, error) {
		return []byte(notLoggedInErrorJSON), nil, ExitValidation, nil
	})
	_, err := c.ServerStatus(context.Background(), "dev")
	require.Error(t, err)
	assert.True(t, IsNotLoggedIn(err))
}

func TestGetBuildsScopedArgs(t *testing.T) {
	c, f := newTestClient(t, okResp(serverListEmptyJSON))
	_, err := c.Get(context.Background(), Target{Server: "dev", Cluster: "local", Namespace: "cattle-system"}, "pods")
	require.NoError(t, err)
	args := f.lastMain().args
	assert.Equal(t, "get", args[0])
	assert.Equal(t, "pods", args[1])
	assert.True(t, hasFlagValue(args, "--cluster", "local"))
	assert.True(t, hasFlagValue(args, "--namespace", "cattle-system"))
	assert.Equal(t, []string{"dev"}, f.useServerCalls(), "Get must target the requested server")
}

func TestInspectBuildsArgs(t *testing.T) {
	c, f := newTestClient(t, okResp(`{"apiVersion":"cli.rancher.io/v1","kind":"Cluster","data":{}}`))
	_, err := c.Inspect(context.Background(), Target{Server: "dev", Cluster: "local"}, "cluster", "local")
	require.NoError(t, err)
	args := f.lastMain().args
	assert.Equal(t, []string{"inspect", "cluster", "local"}, args[:3])
}
