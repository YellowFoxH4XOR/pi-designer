//go:build unix

package devserver

import (
	"os/exec"
	"syscall"
)

// setProcessGroup puts the child in its own process group so the dev server
// and the tools it spawns (esbuild) can be signalled together.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessGroup kills the child's whole process group. The child is its
// own group leader, so the group id is its pid.
func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		_ = cmd.Process.Kill()
	}
}
