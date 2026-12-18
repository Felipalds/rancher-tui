package preflight

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// commandWaitDelay bounds how long output collection waits after the command is
// killed. A child process (for example a credential_process helper) can keep the
// output pipe open after the CLI dies, which would otherwise block past the
// deadline.
const commandWaitDelay = 2 * time.Second

// runCommand runs an external command and returns its combined output, so tests
// can stub the AWS CLI call.
var runCommand = execCommand

func execCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = commandWaitDelay
	configureProcessGroup(cmd)
	return cmd.CombinedOutput()
}

// sessionCheckTimeout bounds the STS call so a stuck credential refresh cannot
// hang the deploy.
const sessionCheckTimeout = 30 * time.Second

// CheckProfileSession asks STS who the AWS CLI profile is, which fails fast when
// the profile's credentials are not usable. It works for any profile type, since
// the CLI resolves the credentials itself. region is the deployment region, so
// the call goes to the same STS partition the provider uses. ctx is the deployment context: when it
// is cancelled (abort or delete) the check stops at once and the returned error
// wraps ctx.Err(). It returns nil when the AWS CLI is not installed: the check is
// skipped, and the OpenTofu error reports it later.
func CheckProfileSession(ctx context.Context, profile, region string) error {
	if _, err := lookPath("aws"); err != nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, sessionCheckTimeout)
	defer cancel()

	args := []string{"sts", "get-caller-identity", "--profile", profile}
	if region != "" {
		args = append(args, "--region", region)
	}
	out, err := runCommand(ctx, "aws", args...)
	if errors.Is(ctx.Err(), context.Canceled) {
		return fmt.Errorf("AWS profile %q check stopped: %w", profile, ctx.Err())
	}
	if err != nil {
		return fmt.Errorf("AWS profile %q has no valid session: %s", profile, lastLine(out, err))
	}
	return nil
}

// lastLine returns the last non-empty line of the CLI output, or the error text
// when there is none.
func lastLine(out []byte, err error) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return last
	}
	return err.Error()
}
