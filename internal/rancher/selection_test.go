package rancher

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelectionRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selection.yaml")
	want := Selection{Server: "dev", Cluster: "local", Namespace: "cattle-system"}
	require.NoError(t, want.Save(path))

	got, err := LoadSelection(path)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestLoadSelectionMissingFileIsZeroValue(t *testing.T) {
	got, err := LoadSelection(filepath.Join(t.TempDir(), "nope.yaml"))
	require.NoError(t, err)
	assert.Equal(t, Selection{}, got)
}

func TestSaveSelectionIsUserOnlyReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selection.yaml")
	require.NoError(t, Selection{Server: "dev"}.Save(path))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestSelectionPathUsesDataDir(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/xdg/data")
	assert.Equal(t, "/xdg/data/rancher-tui/selection.yaml", SelectionPath())
}
