package rancher

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// Target selects which Rancher (and optionally cluster/namespace) a command
// runs against. Server is the configured Rancher's name; Cluster and Namespace
// scope downstream reads. An empty field means "leave as-is".
type Target struct {
	Server    string
	Cluster   string
	Namespace string
}

// CommandSpec describes one rancher-cli invocation. Args is the command without
// `-o json` or scope flags (Run adds those). Stdin feeds the command (e.g. a
// token for `--token-stdin`); a secret must go here, never in Args.
type CommandSpec struct {
	Args   []string
	Stdin  io.Reader
	Target Target
}

// Run executes one rancher-cli command with `-o json`, decodes the envelope and
// maps a non-zero exit to a typed *ExitError. Calls are serialized; the active
// Rancher is selected via the current-server abstraction (ensureServer).
func (c *Client) Run(ctx context.Context, spec CommandSpec) (*Envelope, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.ensureServer(ctx, spec.Target.Server); err != nil {
		return nil, err
	}

	args := make([]string, 0, len(spec.Args)+6)
	args = append(args, spec.Args...)
	args = append(args, "-o", "json")
	if spec.Target.Cluster != "" {
		args = append(args, "--cluster", spec.Target.Cluster)
	}
	if spec.Target.Namespace != "" {
		args = append(args, "--namespace", spec.Target.Namespace)
	}

	stdout, stderr, code, err := c.run(ctx, c.env(), spec.Stdin, c.bin, args...)
	if err != nil {
		return nil, fmt.Errorf("running rancher-cli: %w", err)
	}
	if code != ExitOK {
		return nil, c.exitError(code, stdout, stderr)
	}

	env, err := parseEnvelope(stdout)
	if err != nil {
		return nil, err
	}
	if env.APIVersion != EnvelopeAPIVersion {
		return nil, fmt.Errorf("%w: got %q, want %q", ErrIncompatibleAPIVersion, env.APIVersion, EnvelopeAPIVersion)
	}
	return env, nil
}

// ensureServer selects server as the current server when it differs from the
// last one set. It is the beta.2 implementation of "target this Rancher";
// beta.3/main will replace it with a per-call `--profile` flag.
func (c *Client) ensureServer(ctx context.Context, server string) error {
	if server == "" || server == c.curServer {
		return nil
	}
	_, stderr, code, err := c.run(ctx, c.env(), nil, c.bin, "config", "use-server", server)
	if err != nil {
		return fmt.Errorf("selecting server %q: %w", server, err)
	}
	if code != ExitOK {
		return c.exitError(code, nil, stderr)
	}
	c.curServer = server
	return nil
}

// exitError builds an *ExitError from a failed run, parsing the error envelope
// from stdout or stderr and falling back to the raw output.
func (c *Client) exitError(code int, stdout, stderr []byte) error {
	for _, b := range [][]byte{stdout, stderr} {
		if len(b) == 0 {
			continue
		}
		if env, err := parseEnvelope(b); err == nil && env.Kind == "Error" {
			if api := parseAPIError(env.Data); api != nil {
				return &ExitError{ExitCode: code, API: api}
			}
		}
	}
	raw := strings.TrimSpace(string(stderr))
	if raw == "" {
		raw = strings.TrimSpace(string(stdout))
	}
	return &ExitError{ExitCode: code, Raw: raw}
}
