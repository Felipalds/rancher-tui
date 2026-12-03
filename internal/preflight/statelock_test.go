package preflight

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStateLock(t *testing.T) {
	t.Run("missing build dir is not locked", func(t *testing.T) {
		assert.Nil(t, StateLock(filepath.Join(t.TempDir(), "nope")))
	})

	t.Run("dir without lock file is not locked", func(t *testing.T) {
		assert.Nil(t, StateLock(t.TempDir()))
	})

	t.Run("valid lock file is parsed", func(t *testing.T) {
		dir := t.TempDir()
		lock := `{"ID":"296c367c","Operation":"OperationTypeApply","Who":"felipalds@host","Version":"1.13.10","Created":"2026-12-02T20:13:03Z","Path":"terraform.tfstate"}`
		require.NoError(t, os.WriteFile(filepath.Join(dir, stateLockFile), []byte(lock), 0600))

		got := StateLock(dir)
		require.NotNil(t, got)
		assert.Equal(t, "296c367c", got.ID)
		assert.Equal(t, "felipalds@host", got.Who)
		assert.Contains(t, got.Summary(), "felipalds@host")
		assert.Contains(t, got.Summary(), "2026-12-02T20:13:03Z")
		assert.Contains(t, got.ForceUnlockHint(dir), "tofu force-unlock 296c367c")
	})

	t.Run("garbled lock file still counts as locked", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, stateLockFile), []byte("{not json"), 0600))

		got := StateLock(dir)
		require.NotNil(t, got, "a present-but-unparsable lock must fail safe as locked")
		assert.Contains(t, got.Summary(), "another process")
	})
}
