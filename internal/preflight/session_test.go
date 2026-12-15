package preflight

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func stubSession(t *testing.T, awsInstalled bool, stsOutput []byte, stsErr error) *int {
	t.Helper()
	origLook, origRun := lookPath, runCommand
	t.Cleanup(func() { lookPath, runCommand = origLook, origRun })

	lookPath = func(name string) (string, error) {
		if name == "aws" && !awsInstalled {
			return "", errors.New("not found")
		}
		return "/usr/bin/" + name, nil
	}
	calls := 0
	runCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		calls++
		return stsOutput, stsErr
	}
	return &calls
}

func TestCheckProfileSession(t *testing.T) {
	t.Run("aws cli missing skips the check", func(t *testing.T) {
		calls := stubSession(t, false, nil, nil)
		assert.NoError(t, CheckProfileSession(context.Background(), "dev", "eu-west-1"))
		assert.Equal(t, 0, *calls)
	})

	t.Run("valid session passes", func(t *testing.T) {
		calls := stubSession(t, true, []byte(`{"Account":"123"}`), nil)
		assert.NoError(t, CheckProfileSession(context.Background(), "dev", "eu-west-1"))
		assert.Equal(t, 1, *calls)
	})

	t.Run("failed session reports the last CLI line", func(t *testing.T) {
		stubSession(t, true, []byte("some context\nThe security token included in the request is expired"), errors.New("exit status 255"))
		err := CheckProfileSession(context.Background(), "dev", "eu-west-1")
		assert.Error(t, err)
		assert.Equal(t, `AWS profile "dev" has no valid session: The security token included in the request is expired`, err.Error())
	})

	t.Run("empty output falls back to the error", func(t *testing.T) {
		stubSession(t, true, []byte("  \n"), errors.New("exit status 255"))
		err := CheckProfileSession(context.Background(), "dev", "eu-west-1")
		assert.Equal(t, `AWS profile "dev" has no valid session: exit status 255`, err.Error())
	})
}

func TestCheckProfileSessionHonoursCancellation(t *testing.T) {
	stubSession(t, true, nil, nil)
	runCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := CheckProfileSession(ctx, "dev", "eu-west-1")
	assert.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestExecCommandBoundsWaitForChildPipes(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := runCommand(ctx, "sh", "-c", "sleep 10 & wait")
	elapsed := time.Since(start)

	assert.Error(t, err)
	assert.Less(t, elapsed, 5*time.Second, "a child holding the output pipe must not block past the deadline")
}

func TestCheckProfileSessionPassesRegion(t *testing.T) {
	stubSession(t, true, []byte("ok"), nil)
	var got []string
	runCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		got = args
		return []byte("ok"), nil
	}
	assert.NoError(t, CheckProfileSession(context.Background(), "gov", "us-gov-west-1"))
	assert.Equal(t, []string{"sts", "get-caller-identity", "--profile", "gov", "--region", "us-gov-west-1"}, got)
}

func TestCheckProfileSessionOmitsRegionWhenUnset(t *testing.T) {
	stubSession(t, true, []byte("ok"), nil)
	var got []string
	runCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		got = args
		return []byte("ok"), nil
	}
	assert.NoError(t, CheckProfileSession(context.Background(), "dev", ""))
	assert.Equal(t, []string{"sts", "get-caller-identity", "--profile", "dev"}, got)
}

func TestExecCommandKillsChildProcessesOnCancel(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = execCommand(ctx, "sh", "-c", "sleep 30 & echo $! > "+pidFile+"; wait")
	}()

	var pid int
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(pidFile); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				pid = n
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("child pid was not written")
	}

	cancel()
	<-done
	time.Sleep(100 * time.Millisecond)
	assert.Error(t, syscall.Kill(pid, 0), "child process %d must not survive cancellation", pid)
}
