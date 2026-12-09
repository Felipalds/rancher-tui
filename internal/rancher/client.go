package rancher

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"go.uber.org/zap"
)

// BinaryEnv overrides which rancher-cli binary the runner uses.
const BinaryEnv = "RANCHER_TUI_RANCHER_BIN"

// resolveBinary picks the rancher-cli binary, in precedence order:
//  1. an explicit path (Options.Binary),
//  2. the RANCHER_TUI_RANCHER_BIN env var,
//  3. the rancher-tui-owned DefaultBinary() when it exists,
//  4. a `rancher` found on PATH (dev convenience; may be the classic CLI),
//  5. otherwise DefaultBinary(), so errors name the expected install path.
func resolveBinary(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if env := os.Getenv(BinaryEnv); env != "" {
		return env
	}
	def := DefaultBinary()
	if fi, err := os.Stat(def); err == nil && !fi.IsDir() {
		return def
	}
	if p, err := exec.LookPath("rancher"); err == nil {
		return p
	}
	return def
}

// Options configures a Client. The zero value is usable: Binary and ConfigDir
// default to the rancher-tui-owned locations, and Logger defaults to a no-op.
type Options struct {
	// Binary is the absolute path to the rancher-cli executable. Defaults to
	// DefaultBinary() (a rancher-tui-owned path, invoked by absolute path to
	// avoid the `rancher` name clash with the classic Rancher CLI).
	Binary string
	// ConfigDir is RANCHER_CLI_CONFIG_DIR, isolated from the user's own
	// ~/.config/rancher. Defaults to DefaultConfigDir().
	ConfigDir string
	// Logger receives diagnostics (never tokens). Defaults to a no-op logger.
	Logger *zap.Logger

	// runner is a test seam; nil selects execRunner.
	runner commandRunner
}

// Client runs rancher-cli commands against one or more Rancher servers. All
// calls are serialized (see Run): beta.2 selects the active Rancher with a
// stateful "current server", so concurrent calls to different servers would
// otherwise race on that shared state.
type Client struct {
	bin       string
	configDir string
	log       *zap.Logger
	run       commandRunner

	mu        sync.Mutex
	curServer string // last server set via `config use-server`, to avoid redundant switches
}

// New builds a Client and verifies the rancher-cli binary is runnable. It fails
// if the binary cannot be found/run; it only warns on a version that differs
// from the pinned RancherCLIVersion (the real gate is the envelope apiVersion).
func New(opts Options) (*Client, error) {
	bin := resolveBinary(opts.Binary)
	configDir := opts.ConfigDir
	if configDir == "" {
		configDir = DefaultConfigDir()
	}
	log := opts.Logger
	if log == nil {
		log = zap.NewNop()
	}
	runner := opts.runner
	if runner == nil {
		runner = execRunner
	}

	c := &Client{bin: bin, configDir: configDir, log: log, run: runner}
	if err := c.checkVersion(context.Background()); err != nil {
		return nil, err
	}
	return c, nil
}

// env returns the process environment with the isolated config dir set.
func (c *Client) env() []string {
	return append(os.Environ(), "RANCHER_CLI_CONFIG_DIR="+c.configDir)
}

// checkVersion confirms the binary runs and warns on a version mismatch.
func (c *Client) checkVersion(ctx context.Context) error {
	stdout, stderr, code, err := c.run(ctx, c.env(), nil, c.bin, "--version")
	if err != nil {
		return fmt.Errorf("rancher-cli not found or not runnable at %q: %w; install it (see docs/rancher-cli-integration.md) or set Options.Binary", c.bin, err)
	}
	if code != ExitOK {
		return fmt.Errorf("rancher-cli --version failed (exit %d): %s", code, strings.TrimSpace(string(stderr)))
	}
	if got := parseVersion(string(stdout)); got != "" && got != RancherCLIVersion {
		c.log.Warn("rancher-cli version differs from the pinned version",
			zap.String("found", got), zap.String("pinned", RancherCLIVersion))
	}
	return nil
}

// parseVersion extracts the version token from `rancher --version` output, e.g.
// "rancher version v0.1.0-beta.2" -> "v0.1.0-beta.2".
func parseVersion(s string) string {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

// DataDir is the rancher-tui-owned data directory: $XDG_DATA_HOME/rancher-tui,
// or ~/.local/share/rancher-tui.
func DataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "rancher-tui")
	}
	return filepath.Join(homeDir(), ".local", "share", "rancher-tui")
}

// DefaultBinary is where rancher-tui keeps the pinned rancher-cli binary.
func DefaultBinary() string { return filepath.Join(DataDir(), "bin", "rancher") }

// DefaultConfigDir is the isolated RANCHER_CLI_CONFIG_DIR rancher-tui uses.
func DefaultConfigDir() string { return filepath.Join(DataDir(), "rancher-cli") }

func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return os.Getenv("HOME")
}
