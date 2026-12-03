package workflow

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/stretchr/testify/assert"
)

// TestWaitForSSH_RespectsCancelledContext verifies the concurrent SSH wait aborts
// promptly when the context is cancelled (used by delete-while-deploying and the
// abort action), instead of spinning through 30 retries per node.
func TestWaitForSSH_RespectsCancelledContext(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "key.pem")
	assert.NoError(t, os.WriteFile(keyPath, []byte("dummy"), 0600))

	r := &ModularRunner{
		Config: &config.Config{SSHUser: "ubuntu", SSHPrivateKeyPath: keyPath},
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already cancelled

	start := time.Now()
	err := r.waitForSSH(ctx, []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"})
	assert.Error(t, err, "a cancelled wait must return an error")
	assert.Less(t, time.Since(start), 3*time.Second,
		"cancelled wait must return promptly, not after the full retry budget")
}

// TestWaitForSSH_MissingKeyFailsFast ensures the key preflight still short-circuits
// before any node probing.
func TestWaitForSSH_MissingKeyFailsFast(t *testing.T) {
	r := &ModularRunner{
		Config: &config.Config{SSHUser: "ubuntu", SSHPrivateKeyPath: "/no/such/key.pem"},
	}
	err := r.waitForSSH(context.Background(), []string{"192.0.2.1"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "ssh key not found")
}
