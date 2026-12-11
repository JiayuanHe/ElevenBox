//go:build darwin

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func configureCommandWindow(_ *exec.Cmd) {}

// cleanupStaleOwnCore terminates any orphaned sing-box process left behind by a previous
// killed ElevenBox instance (matching ElevenBox's own core path or ~/.elevenbox runtime config).
func cleanupStaleOwnCore(corePath string) {
	out, err := exec.Command("ps", "-axo", "pid=,args=").Output()
	if err != nil {
		return
	}

	absTarget := ""
	if strings.TrimSpace(corePath) != "" {
		if abs, err := filepath.Abs(corePath); err == nil {
			absTarget = abs
		} else {
			absTarget = corePath
		}
	}

	selfPID := os.Getpid()
	var killedPIDs []int

	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 1 || pid == selfPID {
			continue
		}
		cmdPath := fields[1]
		fullArgs := strings.Join(fields[1:], " ")

		matchesOwnPath := absTarget != "" && cmdPath == absTarget
		matchesRuntimeCfg := filepath.Base(cmdPath) == "sing-box" &&
			strings.Contains(fullArgs, "runtime-sing-box.json") &&
			strings.Contains(fullArgs, ".elevenbox")
		if !matchesOwnPath && !matchesRuntimeCfg {
			continue
		}

		if err := syscall.Kill(pid, syscall.SIGTERM); err == nil {
			killedPIDs = append(killedPIDs, pid)
		}
	}

	if len(killedPIDs) == 0 {
		return
	}

	time.Sleep(250 * time.Millisecond)
	for _, pid := range killedPIDs {
		if err := syscall.Kill(pid, 0); err == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	time.Sleep(100 * time.Millisecond)
}
