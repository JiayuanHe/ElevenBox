//go:build windows

package helper

import (
	"os/exec"
	"time"
)

func stopManagedProcess(cmd *exec.Cmd, done <-chan struct{}) {
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
}
