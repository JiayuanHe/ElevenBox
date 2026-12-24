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

func normalizeProcPath(path string) string {
	cleaned := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return filepath.Clean(resolved)
	}
	return cleaned
}

func terminateStaleProcess(pid int) {
	if syscall.Kill(pid, syscall.SIGTERM) != nil {
		return
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return
		}
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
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
		return
	}
	for _, row := range strings.Split(string(out), "\n") {
		id, args, found := strings.Cut(strings.TrimSpace(row), " ")
		if !found {
			continue
		}
		args = strings.TrimSpace(args)
		sep := " run -c "
		if len(args) <= len(sep) {
			continue
		}
		// Normalize both sides so symlinked paths still match the live process.
		coreEnd := strings.LastIndex(args, sep)
		if coreEnd <= 0 {
			continue
		}
		coreArg := normalizeProcPath(args[:coreEnd])
		configArg := normalizeProcPath(args[coreEnd+len(sep):])
		if coreArg != expectedCore || configArg != expectedConfig {
			continue
		}
		pid, err := strconv.Atoi(id)
		if err != nil || pid <= 1 || pid == os.Getpid() {
			continue
		}
		terminateStaleProcess(pid)
	}
}
