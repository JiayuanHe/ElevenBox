//go:build windows && amd64

package core

import (
	"os/exec"
	"strings"
	"testing"
)

func TestEmbeddedCoreExtraction(t *testing.T) {
	tmpDir := t.TempDir()
	r := NewRunner(tmpDir)

	p, ok := ensureEmbeddedCore(tmpDir)
	if !ok {
		t.Fatalf("expected embedded core extraction to succeed")
	}
	out, err := exec.Command(p, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("extracted sing-box failed to run: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "sing-box version") {
		t.Fatalf("unexpected version output: %s", string(out))
	}
	if _, resolved := r.ResolveCorePath(""); !resolved {
		t.Fatalf("ResolveCorePath failed")
	}
}
