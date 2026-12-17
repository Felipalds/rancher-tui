package rancher

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
)

// Server is one configured Rancher, as `config list-servers` reports it.
type Server struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Current bool   `json:"current"`
}

// ListServers returns every configured Rancher (no network). This is what feeds
// the server switcher.
func (c *Client) ListServers(ctx context.Context) ([]Server, error) {
	env, err := c.Run(ctx, CommandSpec{Args: []string{"config", "list-servers"}})
	if err != nil {
		return nil, err
	}
	var servers []Server
	if err := json.Unmarshal(env.Data, &servers); err != nil {
		return nil, fmt.Errorf("decoding server list: %w", err)
	}
	return servers, nil
}

// AddOptions tunes TLS handling for AddServer. CACert is a CA PEM or a path to
// one; NoVerify stores the token without the authenticated round-trip (used for
// self-signed test servers where no CA is supplied).
type AddOptions struct {
	CACert   string
	NoVerify bool
}

// AddServer adds and logs into a Rancher server. The token is read from token
// and piped to `--token-stdin`; it never appears in argv and is never stored by
// rancher-tui (rancher-cli writes it to the credential store). Logging in
// changes the CLI's current server, so the cached selection is invalidated.
func (c *Client) AddServer(ctx context.Context, name, url string, token io.Reader, opts AddOptions) error {
	args := []string{"auth", "login", name, "--url", url, "--token-stdin"}
	if opts.CACert != "" {
		args = append(args, "--cacert", opts.CACert)
	}
	if opts.NoVerify {
		args = append(args, "--no-verify")
	}
	_, err := c.Run(ctx, CommandSpec{Args: args, Stdin: token})
	if err != nil {
		return err
	}
	c.resetCurrentServer()
	return nil
}

// DeleteServer removes a configured server and its stored credentials.
func (c *Client) DeleteServer(ctx context.Context, name string) error {
	_, err := c.Run(ctx, CommandSpec{Args: []string{"config", "delete-server", name}})
	if err != nil {
		return err
	}
	c.resetCurrentServer()
	return nil
}

// ServerStatus checks connectivity and credentials of a server. A nil error
// means reachable and logged in; otherwise the typed error says why (classify
// with IsNotLoggedIn/IsAuth/IsTLSTrust).
func (c *Client) ServerStatus(ctx context.Context, server string) (*Envelope, error) {
	return c.Run(ctx, CommandSpec{Args: []string{"auth", "status"}, Target: Target{Server: server}})
}

// Get reads one kind against a target (server/cluster/namespace). Names are
// optional; with none it lists. The envelope's Data is the raw result (a bare
// array for a list) — typed decoding is the caller's.
func (c *Client) Get(ctx context.Context, target Target, kind string, names ...string) (*Envelope, error) {
	args := append([]string{"get", kind}, names...)
	return c.Run(ctx, CommandSpec{Args: args, Target: target})
}

// Inspect runs a composite read (`inspect <kind> <name>`) against a target.
func (c *Client) Inspect(ctx context.Context, target Target, kind, name string) (*Envelope, error) {
	return c.Run(ctx, CommandSpec{Args: []string{"inspect", kind, name}, Target: target})
}

// resetCurrentServer forgets the cached current server, forcing the next
// targeted call to re-issue `config use-server`.
func (c *Client) resetCurrentServer() {
	c.mu.Lock()
	c.curServer = ""
	c.mu.Unlock()
}
