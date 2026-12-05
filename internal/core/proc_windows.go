//go:build windows

package core

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func configureCommandWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
	}
}

// cleanupStaleOwnCore terminates any orphaned sing-box process left behind by a previous
// killed ElevenBox instance (strictly matching ElevenBox's own core executable path).
func cleanupStaleOwnCore(corePath string) {
	if strings.TrimSpace(corePath) == "" {
		return
	}
	absTarget, err := filepath.Abs(corePath)
	if err != nil {
		absTarget = corePath
	}
	baseName := strings.TrimSuffix(filepath.Base(absTarget), filepath.Ext(absTarget))
	if baseName == "" {
		return
	}

	// Only kill processes whose full executable path matches ElevenBox's own sing-box binary
	escapedPath := strings.ReplaceAll(absTarget, `'`, `''`)
	escapedName := strings.ReplaceAll(baseName, `'`, `''`)
	psCmd := `$procs = Get-Process -Name '` + escapedName + `' -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq '` + escapedPath + `' }; ` +
		`if ($procs) { $procs | Stop-Process -Force -ErrorAction SilentlyContinue; Write-Output "KILLED" }`

	cmd := exec.Command("powershell", "-NoProfile", "-Command", psCmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.Output(); err == nil && strings.Contains(string(out), "KILLED") {
		time.Sleep(250 * time.Millisecond)
	}
}
