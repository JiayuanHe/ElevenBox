//go:build darwin

package network

import (
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

var ignoredDarwinProcesses = map[string]struct{}{
	"bash": {}, "bluetoothd": {}, "cfprefsd": {}, "configd": {},
	"controlcenter": {}, "coreaudiod": {}, "distnoted": {}, "dock": {},
	"elevenbox": {}, "finder": {}, "fseventsd": {}, "kernel_task": {},
	"launchd": {}, "logd": {}, "loginwindow": {}, "mdnsresponder": {},
	"mds": {}, "mds_stores": {}, "mdworker": {}, "mdworker_shared": {},
	"notificationcenter": {}, "notifyd": {}, "opendirectoryd": {},
	"ps": {}, "securityd": {}, "sh": {}, "sing-box": {}, "syslogd": {},
	"systemuiserver": {}, "trustd": {}, "usbd": {}, "windowmanager": {},
	"windowserver": {}, "zsh": {},
}

// ListRunningProcesses returns unique running user-facing macOS process names (e.g. "Cursor", "Google Chrome").
func ListRunningProcesses() []string {
	out, err := exec.Command("ps", "-axo", "comm=").Output()
	if err != nil {
		return []string{}
	}

	seen := make(map[string]struct{})
	var procs []string

	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		name := filepath.Base(line)
		if name == "" || name == "." || name == "/" {
			continue
		}
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "com.apple.") {
			continue
		}
		if _, skip := ignoredDarwinProcesses[lower]; skip {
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
