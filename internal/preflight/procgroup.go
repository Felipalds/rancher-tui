package preflight

import (
	"os/exec"
	"syscall"
)

// configureProcessGroup runs the command in its own process group and kills the
// whole group on cancel, so helpers it spawned (such as a credential_process)
// do not outlive the check.
func configureProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
