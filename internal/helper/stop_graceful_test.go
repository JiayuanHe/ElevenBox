package helper

import (
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func TestStopManagedProcessWindowsKeepsKillPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows kill path")
	}
	cmd := exec.Command("ping", "-n", "20", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	start := time.Now()
	stopManagedProcess(cmd, done)
	if time.Since(start) > 4*time.Second {
		t.Fatal("windows stop took too long")
	}
	select {
	case <-done:
	default:
		t.Fatal("windows stop must wait for process exit")
	}
}
