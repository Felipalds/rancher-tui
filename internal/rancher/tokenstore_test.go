package rancher

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileTokenStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.yaml")
	s := NewFileTokenStore(path)

	require.NoError(t, s.Save("prod", "access:secret"))
	require.NoError(t, s.Save("dev", "a2:s2"))

	got, err := s.Load("prod")
	require.NoError(t, err)
	assert.Equal(t, "access:secret", got)

	got, err = s.Load("dev")
	require.NoError(t, err)
	assert.Equal(t, "a2:s2", got)
}

func TestFileTokenStoreMissing(t *testing.T) {
	s := NewFileTokenStore(filepath.Join(t.TempDir(), "tokens.yaml"))
	_, err := s.Load("nope")
	assert.ErrorIs(t, err, ErrTokenNotFound)
}

func TestFileTokenStoreDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.yaml")
	s := NewFileTokenStore(path)
	require.NoError(t, s.Save("prod", "t"))
	require.NoError(t, s.Delete("prod"))
	_, err := s.Load("prod")
	assert.ErrorIs(t, err, ErrTokenNotFound)
	// deleting a missing entry is a no-op, not an error
	require.NoError(t, s.Delete("prod"))
}

func TestFileTokenStorePersistsAcrossInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "tokens.yaml")
	require.NoError(t, NewFileTokenStore(path).Save("prod", "tok"))

	got, err := NewFileTokenStore(path).Load("prod")
	require.NoError(t, err)
	assert.Equal(t, "tok", got)
}

func TestFileTokenStoreFilePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.yaml")
	require.NoError(t, NewFileTokenStore(path).Save("prod", "tok"))

	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
}

func TestFileTokenStoreOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.yaml")
	s := NewFileTokenStore(path)
	require.NoError(t, s.Save("prod", "old"))
	require.NoError(t, s.Save("prod", "new"))
	got, err := s.Load("prod")
	require.NoError(t, err)
	assert.Equal(t, "new", got)
}

// compile-time assertion that FileTokenStore satisfies the interface.
var _ TokenStore = (*FileTokenStore)(nil)

func TestErrTokenNotFoundIsDistinct(t *testing.T) {
	assert.False(t, errors.Is(errors.New("x"), ErrTokenNotFound))
}
