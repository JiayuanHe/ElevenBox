package core

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestProcessIconLocalOnly(t *testing.T) {
	if processIcon(`\\remote\share\app.exe`) != "" || processIcon("relative.exe") != "" {
		t.Fatal("non-local path accepted")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The test executable may not have an icon. Either result must be cached.
	processIcon(exe)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		iconMu.Lock()
		ready := !extracting && icons.Len() > 0
		iconMu.Unlock()
		if ready {
			if data := processIcon(exe); data != "" && !strings.HasPrefix(data, "data:image/png;base64,") {
				t.Fatal("unexpected icon format")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("icon extraction did not finish")
}
