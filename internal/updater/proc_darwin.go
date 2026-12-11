//go:build darwin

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
	time.Sleep(150 * time.Millisecond)
}

// LaunchUpdatedExecutable spawns the newly replaced macOS .app bundle (or binary),
// passing the current PID so the new instance waits until this process exits.
func LaunchUpdatedExecutable(exePath string, currentPID int) error {
	waitArg := fmt.Sprintf("--wait-pid=%d", currentPID)
	if bundlePath := appBundlePath(exePath); bundlePath != "" {
		cmd := exec.Command("open", "-n", bundlePath, "--args", waitArg, "--updated")
		return cmd.Start()
	}
	cmd := exec.Command(exePath, waitArg, "--updated")
	return cmd.Start()
}
