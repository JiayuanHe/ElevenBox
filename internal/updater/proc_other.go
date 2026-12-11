//go:build !windows && !darwin

package updater

import (
	"fmt"
	"os/exec"
	"syscall"
	"time"
)

// WaitForProcessExit waits until the given PID is no longer alive or timeout elapses.
func WaitForProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// LaunchUpdatedExecutable spawns the newly replaced binary.
func LaunchUpdatedExecutable(exePath string, currentPID int) error {
	cmd := exec.Command(exePath, fmt.Sprintf("--wait-pid=%d", currentPID), "--updated")
	return cmd.Start()
}
