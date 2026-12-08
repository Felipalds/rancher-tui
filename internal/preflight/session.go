package preflight

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// runCommand runs an external command and returns its combined output, so tests
// can stub the AWS CLI call.
var runCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// sessionCheckTimeout bounds the STS call so a stuck credential refresh cannot
// hang the deploy.
const sessionCheckTimeout = 30 * time.Second

// CheckProfileSession asks STS who the AWS CLI profile is, which fails fast when
// the profile's credentials are not usable. It works for any profile type, since
// the CLI resolves the credentials itself. It returns nil when the AWS CLI is not
// installed: the check is skipped, and the OpenTofu error reports it later.
func CheckProfileSession(profile string) error {
	if _, err := lookPath("aws"); err != nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), sessionCheckTimeout)
	defer cancel()

	out, err := runCommand(ctx, "aws", "sts", "get-caller-identity", "--profile", profile)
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
