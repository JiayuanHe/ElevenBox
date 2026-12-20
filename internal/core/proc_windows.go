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

// Restrict orphan cleanup to this data directory, even with a shared custom core.
func cleanupStaleOwnCore(corePath, configPath string) {
	if !filepath.IsAbs(corePath) || !filepath.IsAbs(configPath) {
		return
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	psCmd := "$core=" + quote(corePath) + "; $cfg=" + quote(configPath) + "; " + `
 Get-CimInstance Win32_Process -Filter ('Name=' + [char]39 + [IO.Path]::GetFileName($core).Replace("'","''") + [char]39) -ErrorAction SilentlyContinue |
 Where-Object {
   $_.ExecutablePath -eq $core -and $_.CommandLine -match (' run -c "?' + [regex]::Escape($cfg) + '"?$')
 } | ForEach-Object { Invoke-CimMethod -InputObject $_ -MethodName Terminate -ErrorAction SilentlyContinue | Out-Null; Write-Output "KILLED" }`
	cmd := exec.Command("powershell", "-NoProfile", "-Command", psCmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.Output(); err == nil && strings.Contains(string(out), "KILLED") {
		time.Sleep(250 * time.Millisecond)
	}
}
