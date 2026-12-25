//go:build !unix

package agents

import "os/exec"

func detach(*exec.Cmd) {}
