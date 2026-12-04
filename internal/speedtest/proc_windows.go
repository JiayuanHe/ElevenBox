//go:build windows

package speedtest

import (
	"os/exec"
	"syscall"
)

func hideProbeWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
	}
}
