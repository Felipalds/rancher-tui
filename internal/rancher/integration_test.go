//go:build integration

// Opt-in end-to-end smoke test against a REAL rancher-cli binary. It needs no
// Rancher credentials: it only exercises a credential-free success path
// (config list-servers on an empty, isolated config dir) and a typed-error path
// (auth status with no server configured).
//
// Run it with:
//
//	go test -tags integration -run TestE2E -v ./internal/rancher/...
//
// The binary is taken from RANCHER_TUI_RANCHER_BIN, or "rancher" on PATH.
package rancher

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func e2eBinary() string {
	if b := os.Getenv("RANCHER_TUI_RANCHER_BIN"); b != "" {
		return b
	}
	return "rancher"
}

func TestE2ESmoke(t *testing.T) {
	c, err := New(Options{Binary: e2eBinary(), ConfigDir: t.TempDir()})
	require.NoError(t, err, "New should find and run the real rancher-cli binary")

	t.Run("config list-servers succeeds on an empty config dir", func(t *testing.T) {
		env, err := c.Run(context.Background(), CommandSpec{Args: []string{"config", "list-servers"}})
		require.NoError(t, err)
		assert.Equal(t, "ServerList", env.Kind)
		var items []json.RawMessage
		require.NoError(t, json.Unmarshal(env.Data, &items))
		assert.Empty(t, items, "a fresh config dir has no servers")
	})

	t.Run("auth status returns a typed not-logged-in error", func(t *testing.T) {
		_, err := c.Run(context.Background(), CommandSpec{Args: []string{"auth", "status"}})
		require.Error(t, err)
		assert.True(t, IsNotLoggedIn(err) || IsAuth(err), "expected an auth/not-logged-in error, got: %v", err)
	})
}
