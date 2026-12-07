//go:build windows

package updater

import (
	"fmt"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// WaitForProcessExit blocks until the given PID exits or timeout elapses.
// Used after self-update so the old instance finishes releasing SingleInstanceLock and file locks.
func WaitForProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// Process already exited
		return
	}
	defer windows.CloseHandle(h)

	ms := uint32(timeout.Milliseconds())
	if ms == 0 {
		ms = 8000
	}
	_, _ = windows.WaitForSingleObject(h, ms)
	// Tiny grace period for Windows kernel to release file/mutex handles
	time.Sleep(150 * time.Millisecond)
}

// LaunchUpdatedExecutable spawns the newly replaced ElevenBox.exe, passing the current PID
// so the new instance waits cleanly until this process exits.
func LaunchUpdatedExecutable(exePath string, currentPID int) error {
	cmd := exec.Command(exePath, fmt.Sprintf("--wait-pid=%d", currentPID), "--updated")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd.Start()
}
