package rancher

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinnedConstants(t *testing.T) {
	assert.Equal(t, "v0.1.0-beta.2", RancherCLIVersion)
	assert.Equal(t, "cli.rancher.io/v1", EnvelopeAPIVersion)
}

func TestNewFailsWhenBinaryMissing(t *testing.T) {
	// No injected runner → the real exec runner is used; a nonexistent binary
	// must make New fail with an actionable error (install hint).
	_, err := New(Options{Binary: filepath.Join(t.TempDir(), "does-not-exist-rancher")})
	require.Error(t, err)
}

func TestNewToleratesVersionSkew(t *testing.T) {
	// A binary whose version differs from the pin should warn, not fail.
	f := &fakeRunner{
		version: "rancher version v0.1.0-beta.1",
		respond: okResp(serverListEmptyJSON),
	}
	c, err := New(Options{Binary: "rancher", ConfigDir: t.TempDir(), runner: f.run})
	require.NoError(t, err)
	require.NotNil(t, c)
	// The client still works against such a binary.
	_, err = c.Run(context.Background(), CommandSpec{Args: []string{"config", "list-servers"}})
	assert.NoError(t, err)
}

func TestDefaultDirsHonorXDGDataHome(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/xdg/data")
	assert.Equal(t, "/xdg/data/rancher-tui", DataDir())
	assert.Equal(t, "/xdg/data/rancher-tui/bin/rancher", DefaultBinary())
	assert.Equal(t, "/xdg/data/rancher-tui/rancher-cli", DefaultConfigDir())
}

func TestDefaultDirsFallBackToHome(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "/home/tester")
	assert.Equal(t, "/home/tester/.local/share/rancher-tui", DataDir())
}
