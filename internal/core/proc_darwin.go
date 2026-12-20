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

// A shared executable alone does not identify an ElevenBox child.
func cleanupStaleOwnCore(corePath, configPath string) {
	if !filepath.IsAbs(corePath) || !filepath.IsAbs(configPath) {
		return
	}
	out, err := exec.Command("/bin/ps", "-axww", "-o", "pid=,args=").Output()
	if err != nil {
		return
	}
	expected := corePath + " run -c " + configPath
	for _, row := range strings.Split(string(out), "\n") {
		id, args, found := strings.Cut(strings.TrimSpace(row), " ")
		if !found || strings.TrimSpace(args) != expected {
			continue
		}
		pid, err := strconv.Atoi(id)
		if err != nil || pid <= 1 || pid == os.Getpid() {
			continue
		}
		if syscall.Kill(pid, syscall.SIGTERM) == nil {
			time.Sleep(250 * time.Millisecond)
		}
	}
}
