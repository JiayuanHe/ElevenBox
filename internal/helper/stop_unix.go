//go:build !windows

package helper

import (
	"os/exec"
	"syscall"
	"time"
)

const gracefulStopWait = 2500 * time.Millisecond

func stopManagedProcess(cmd *exec.Cmd, done <-chan struct{}) {
	if cmd == nil || cmd.Process == nil {
		waitProcessExit(done, 3*time.Second)
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	if waitProcessExit(done, gracefulStopWait) {
		return
	}
	_ = cmd.Process.Kill()
	waitProcessExit(done, 3*time.Second)
}

func waitProcessExit(done <-chan struct{}, timeout time.Duration) bool {
	if done == nil {
		return false
	}
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}
