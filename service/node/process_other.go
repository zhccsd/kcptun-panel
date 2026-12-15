//go:build !linux && !windows

package node

import (
	"os/exec"
	"time"
)

func configureProcess(cmd *exec.Cmd) {}

func terminateProcess(cmd *exec.Cmd, done <-chan struct{}) {
	if cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}

func processMatchesExecutable(pid int, exe string) bool {
	return false
}

func killStaleProcess(pid int) {}
