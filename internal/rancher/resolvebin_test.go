package rancher

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveBinaryExplicitWins(t *testing.T) {
	t.Setenv("RANCHER_TUI_RANCHER_BIN", "/env/rancher")
	assert.Equal(t, "/explicit/rancher", resolveBinary("/explicit/rancher"))
}

func TestResolveBinaryEnvOverride(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir()) // default path will not exist
	t.Setenv("RANCHER_TUI_RANCHER_BIN", "/env/rancher")
	assert.Equal(t, "/env/rancher", resolveBinary(""))
}

func TestResolveBinaryPrefersExistingDefault(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("RANCHER_TUI_RANCHER_BIN", "")
	bin := DefaultBinary()
	require.NoError(t, os.MkdirAll(filepath.Dir(bin), 0o755))
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755))
	assert.Equal(t, bin, resolveBinary(""))
}

func TestResolveBinaryFallsBackToPATH(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir()) // default path missing
	t.Setenv("RANCHER_TUI_RANCHER_BIN", "")
	dir := t.TempDir()
	p := filepath.Join(dir, "rancher")
	require.NoError(t, os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755))
	t.Setenv("PATH", dir)
	assert.Equal(t, p, resolveBinary(""))
}

func TestResolveBinaryDefaultWhenNothingFound(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("RANCHER_TUI_RANCHER_BIN", "")
	t.Setenv("PATH", t.TempDir()) // empty dir, no rancher on PATH
	assert.Equal(t, DefaultBinary(), resolveBinary(""))
}
