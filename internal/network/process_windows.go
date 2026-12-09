//go:build windows

package network

import (
	"os/exec"
	"sort"
	"strings"
	"syscall"
)

var ignoredSystemProcesses = map[string]struct{}{
	"audiodg.exe": {}, "applicationframehost.exe": {}, "backgroundtaskhost.exe": {},
	"conhost.exe": {}, "csrss.exe": {}, "ctfmon.exe": {}, "dllhost.exe": {},
	"dwm.exe": {}, "elevenbox.exe": {}, "fontdrvhost.exe": {}, "idle.exe": {},
	"lsass.exe": {}, "memory compression.exe": {}, "msmpeng.exe": {},
	"powershell.exe": {}, "registry.exe": {}, "runtimebroker.exe": {},
	"searchhost.exe": {}, "searchindexer.exe": {}, "securityhealthservice.exe": {},
	"services.exe": {}, "shellexperiencehost.exe": {}, "sihost.exe": {},
	"sing-box.exe": {}, "smartscreen.exe": {}, "smss.exe": {}, "spoolsv.exe": {},
	"startmenuexperiencehost.exe": {}, "svchost.exe": {}, "system.exe": {},
	"taskhostw.exe": {}, "textinputhost.exe": {}, "wininit.exe": {},
	"winlogon.exe": {}, "wmiprvse.exe": {},
}

// ListRunningProcesses returns unique running user-facing Windows process names (e.g. "chrome.exe").
func ListRunningProcesses() []string {
	cmd := exec.Command("powershell", "-NoProfile", "-Command",
		`Get-Process | Where-Object { $_.ProcessName -ne '' } | Select-Object -ExpandProperty ProcessName -Unique`)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return []string{}
	}
	seen := make(map[string]struct{})
	var procs []string
	for _, raw := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(name), ".exe") {
			name += ".exe"
		}
		lower := strings.ToLower(name)
		if _, skip := ignoredSystemProcesses[lower]; skip {
			continue
		}
		if _, dup := seen[lower]; dup {
			continue
		}
		seen[lower] = struct{}{}
		procs = append(procs, name)
	}
	sort.Slice(procs, func(i, j int) bool {
		return strings.ToLower(procs[i]) < strings.ToLower(procs[j])
	})
	return procs
}
