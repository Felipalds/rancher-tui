package upgrade

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRunManagedCommand_Timeout is the watchdog backstop: a command that never
// returns must be killed at the timeout and reported as a timeout, not hang.
func TestRunManagedCommand_Timeout(t *testing.T) {
	start := time.Now()
	err := runManagedCommand(t.TempDir(), os.Environ(), 1*time.Second, nil, "sleep", "30")
	elapsed := time.Since(start)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "timed out")
	assert.Less(t, elapsed, 12*time.Second, "must be killed near the timeout, not run to completion")
}

func TestRunManagedCommand_Success(t *testing.T) {
	assert.NoError(t, runManagedCommand(t.TempDir(), os.Environ(), 10*time.Second, nil, "true"))
}

func TestRunManagedCommand_NonZeroExit(t *testing.T) {
	err := runManagedCommand(t.TempDir(), os.Environ(), 10*time.Second, nil, "false")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed")
	assert.NotContains(t, err.Error(), "timed out")
}

// TestRunManagedCommand_PassesEnv proves the ssh-keepalive env reaches the child.
func TestRunManagedCommand_PassesEnv(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.log")
	f, err := os.Create(out)
	require.NoError(t, err)
	defer func() { _ = f.Close() }()

	env := append(os.Environ(), "ANSIBLE_SSH_ARGS="+sshKeepaliveArgs)
	err = runManagedCommand(t.TempDir(), env, 10*time.Second, f, "sh", "-c", "printenv ANSIBLE_SSH_ARGS")
	require.NoError(t, err)

	b, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(b), "ServerAliveInterval=30")
	assert.Contains(t, string(b), "ConnectTimeout=10")
}
