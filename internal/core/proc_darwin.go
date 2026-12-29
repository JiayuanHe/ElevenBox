//go:build darwin

package core

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func configureCommandWindow(_ *exec.Cmd) {}

func normalizeProcPath(path string) string {
	cleaned := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return filepath.Clean(resolved)
	}
	return cleaned
}

func terminateStaleProcess(pid int) {
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		if err != syscall.ESRCH {
			log.Printf("elevenbox: SIGTERM stale core pid %d failed: %v", pid, err)
		}
		return
	}
	deadline := time.Now().Add(2500 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return
		}
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
		log.Printf("elevenbox: SIGKILL stale core pid %d failed: %v", pid, err)
	}
}

// A shared executable alone does not identify an ElevenBox child.
func cleanupStaleOwnCore(corePath, configPath string) {
	if !filepath.IsAbs(corePath) || !filepath.IsAbs(configPath) {
		return
	}
	expectedCore := normalizeProcPath(corePath)
	expectedConfig := normalizeProcPath(configPath)
	out, err := exec.Command("/bin/ps", "-axww", "-o", "pid=,args=").Output()
	if err != nil {
		log.Printf("elevenbox: list processes for stale core cleanup failed: %v", err)
		return
	}
	for _, row := range strings.Split(string(out), "\n") {
		id, args, found := strings.Cut(strings.TrimSpace(row), " ")
		if !found {
			continue
		}
		args = strings.TrimSpace(args)
		matched := matchHelperTunStdin(args) || matchOwnRuntimeCore(args, expectedCore, expectedConfig, normalizeProcPath)
		if !matched {
			continue
		}
		pid, err := strconv.Atoi(id)
		if err != nil || pid <= 1 || pid == os.Getpid() {
			continue
		}
		terminateStaleProcess(pid)
	}
}
