package workflow

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

// tsWriter records the wall-clock time of each Write so a test can assert output
// arrived incrementally (streamed) rather than all at once at process exit.
type tsWriter struct {
	mu    sync.Mutex
	times []time.Time
	data  []byte
}

func (w *tsWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.times = append(w.times, time.Now())
	w.data = append(w.data, p...)
	return len(p), nil
}

// TestRunCommand_StreamsOutputLive is the regression test for the frozen-log bug:
// the long Ansible phase used to be run with CombinedOutput(), which buffers all
// output until the process exits, so the TUI log sat silent for minutes. Output
// must now stream as the child produces it.
func TestRunCommand_StreamsOutputLive(t *testing.T) {
	w := &tsWriter{}
	r := &ModularRunner{Logger: zap.NewNop(), Out: w}

	start := time.Now()
	// Print, sleep, print: if output is buffered both lines land together near the
	// end; if streamed, the first write happens well before the command returns.
	err := r.runCommand(context.Background(), "sh",
		[]string{"-c", "echo first; sleep 1; echo second"}, t.TempDir())
	assert.NoError(t, err)

	assert.Contains(t, string(w.data), "first")
	assert.Contains(t, string(w.data), "second")

	w.mu.Lock()
	defer w.mu.Unlock()
	assert.NotEmpty(t, w.times, "expected at least one write")
	// The first line must appear well before the ~1s total runtime — proving it
	// was flushed live, not buffered until exit.
	assert.Less(t, w.times[0].Sub(start), 800*time.Millisecond,
		"first line must stream before the command finishes")
}

// TestRunCommand_WritesErrorLogOnFailure ensures the on-failure dump still
// captures the command output after the switch away from CombinedOutput().
func TestRunCommand_WritesErrorLogOnFailure(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	w := &tsWriter{}
	r := &ModularRunner{Logger: zap.NewNop(), Out: w}

	err := r.runCommand(context.Background(), "sh",
		[]string{"-c", "echo boom >&2; exit 3"}, dir)
	assert.Error(t, err)

	logBytes, readErr := os.ReadFile(filepath.Join("logs", "sh_error.log"))
	assert.NoError(t, readErr, "a failing command must dump its output to logs/")
	assert.Contains(t, string(logBytes), "boom")
}
