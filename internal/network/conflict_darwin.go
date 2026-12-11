//go:build darwin

package network

import (
	"os/exec"
	"path/filepath"
	"strings"
)

var conflictingProxyCores = map[string]struct{}{
	"sing-box":            {},
	"mihomo":              {},
	"clash":               {},
	"clash-meta":          {},
	"clash-verge-service": {},
	"xray":                {},
	"v2ray":               {},
}

// DetectConflictingProxy checks if another proxy core process is currently running on macOS.
// macOS uses utun interfaces natively for Apple services, so we only check proxy core processes.
func DetectConflictingProxy(selfCorePath string) string {
	out, err := exec.Command("ps", "-axo", "pid=,args=").Output()
	if err != nil {
		return ""
	}

	selfClean := cleanPathLower(selfCorePath)
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		cmdPath := fields[1]
		fullArgs := strings.Join(fields[1:], " ")
		if strings.Contains(fullArgs, "ElevenBox.app") {
			continue
		}

		base := strings.ToLower(filepath.Base(cmdPath))
		if _, match := conflictingProxyCores[base]; !match {
			continue
		}
		if selfClean != "" && cleanPathLower(cmdPath) == selfClean {
			continue
		}
		if cmdPath != "" && cmdPath != base {
			return base + " (" + cmdPath + ")"
		}
		return base
	}
	return ""
}

func cleanPathLower(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	if abs, err := filepath.Abs(trimmed); err == nil {
		trimmed = abs
	}
	return strings.ToLower(filepath.Clean(trimmed))
}
