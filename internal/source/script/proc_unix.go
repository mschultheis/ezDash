//go:build unix

package script

import (
	"os/exec"
	"syscall"
)

// setProcessGroup starts the command as leader of a new process group so that
// the whole group (including background children) can be killed at once.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killGroup sends SIGKILL to the process group led by pid.
func killGroup(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}
