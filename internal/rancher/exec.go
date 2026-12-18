package rancher

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
)

// commandRunner executes a prepared rancher-cli command and returns its stdout,
// stderr and process exit code. err is non-nil only for an execution failure
// (binary not found, could not start, context cancelled) — a non-zero process
// exit is reported through exitCode with a nil err, so the caller can read the
// structured error envelope. It is a seam so tests can run without the binary.
type commandRunner func(ctx context.Context, env []string, stdin io.Reader, name string, args ...string) (stdout, stderr []byte, exitCode int, err error)

// execRunner is the production commandRunner, backed by os/exec.
func execRunner(ctx context.Context, env []string, stdin io.Reader, name string, args ...string) ([]byte, []byte, int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	cmd.Stdin = stdin
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	err := cmd.Run()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			// The process ran and exited non-zero; that is a normal outcome we
			// classify from the exit code and the error envelope, not a failure.
			return outBuf.Bytes(), errBuf.Bytes(), ee.ExitCode(), nil
		}
		// Could not find or start the binary (or the context ended).
		return outBuf.Bytes(), errBuf.Bytes(), -1, err
	}
	return outBuf.Bytes(), errBuf.Bytes(), 0, nil
}
