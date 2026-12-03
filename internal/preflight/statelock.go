package preflight

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// stateLockFile is the file OpenTofu/Terraform writes while it holds the local
// state lock for a working directory. Its presence means a tofu operation
// (apply, destroy, …) is in progress — or crashed and left a stale lock.
const stateLockFile = ".terraform.tfstate.lock.info"

// LockInfo mirrors the JSON OpenTofu writes into the state lock file. Fields are
// best-effort: a partially written file may leave some empty.
type LockInfo struct {
	ID        string `json:"ID"`
	Operation string `json:"Operation"`
	Who       string `json:"Who"`
	Version   string `json:"Version"`
	Created   string `json:"Created"`
	Path      string `json:"Path"`
}

// StateLock reports whether the OpenTofu state in buildDir is currently locked,
// returning the parsed lock info or nil when it is free (no lock file). A lock
// file that exists but cannot be parsed still counts as locked, with whatever
// fields were readable, so we fail safe rather than deploy into a conflict.
func StateLock(buildDir string) *LockInfo {
	data, err := os.ReadFile(filepath.Join(buildDir, stateLockFile))
	if err != nil {
		return nil // no lock file -> not locked
	}
	var info LockInfo
	_ = json.Unmarshal(data, &info) // tolerate partial/garbled files
	return &info
}

// Summary returns a one-line, user-facing description of who holds the lock and
// since when, for surfacing in the TUI.
func (l *LockInfo) Summary() string {
	who := l.Who
	if who == "" {
		who = "another process"
	}
	if l.Created == "" {
		return fmt.Sprintf("locked by %s", who)
	}
	return fmt.Sprintf("locked by %s since %s", who, l.Created)
}

// ForceUnlockHint returns the exact command to clear the lock if the user has
// confirmed nothing is actually running (a stale lock).
func (l *LockInfo) ForceUnlockHint(buildDir string) string {
	id := l.ID
	if id == "" {
		id = "<lock-id>"
	}
	return fmt.Sprintf("cd %s && tofu force-unlock %s", buildDir, id)
}
