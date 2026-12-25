//go:build !unix

package terminal

import "os/exec"

func hangup(cmd *exec.Cmd)    { _ = cmd.Process.Kill() }
func killGroup(cmd *exec.Cmd) { _ = cmd.Process.Kill() }
