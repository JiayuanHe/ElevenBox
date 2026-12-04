//go:build windows

package network

import (
	"os/exec"
	"strings"
	"syscall"
)

// DetectConflictingProxy checks if another proxy core process or an active third-party TUN adapter
// (e.g. v2rayN's singbox_tun or Clash's Meta/Wintun adapter) is currently running.
func DetectConflictingProxy(selfCorePath string) string {
	// 1. Check active third-party TUN network adapters first (catches elevated background services too)
	adapterCmd := exec.Command("powershell", "-NoProfile", "-Command",
		`Get-NetAdapter | Where-Object { $_.Status -eq 'Up' -and ($_.InterfaceDescription -match 'Wintun|sing-tun' -or $_.Name -match 'singbox_tun|Clash|Mihomo|Meta') -and $_.Name -notlike 'eb-tun-*' } | Select-Object -First 1 | ForEach-Object { "$($_.Name) ($($_.InterfaceDescription))" }`)
	adapterCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := adapterCmd.Output(); err == nil {
		if adapter := strings.TrimSpace(string(out)); adapter != "" {
			return "已启用的虚拟网卡 " + adapter
		}
	}

	// 2. Check conflicting proxy core processes
	procCmd := exec.Command("powershell", "-NoProfile", "-Command",
		`Get-Process | Where-Object { $_.ProcessName -match '^(sing-box|mihomo|clash|clash-meta|clash-verge-service|xray|v2ray)$' } | ForEach-Object { "$($_.ProcessName)|$($_.Path)" }`)
	procCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := procCmd.Output()
	if err != nil {
		return ""
	}

	selfNorm := strings.ToLower(strings.TrimSpace(selfCorePath))
	lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		procName := parts[0]
		procPath := ""
		if len(parts) > 1 {
			procPath = strings.TrimSpace(parts[1])
		}
		if selfNorm != "" && strings.ToLower(procPath) == selfNorm {
			continue
		}
		if procPath != "" {
			return procName + " (" + procPath + ")"
		}
		return procName
	}
	return ""
}
