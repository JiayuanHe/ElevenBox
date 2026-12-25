package network

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestEnableSystemProxyCancelDoesNotRestore(t *testing.T) {
	p := filepath.Join(t.TempDir(), "proxy-restore.json")
	g := &Guard{path: p}
	applyProxyHook = func(proxySnapshot, string) error {
		return errors.New("已取消管理员授权，系统代理未启用")
	}
	restoreCalls := 0
	restoreProxyHook = func() (bool, error) {
		restoreCalls++
		return false, nil
	}
	t.Cleanup(func() {
		applyProxyHook = nil
		restoreProxyHook = nil
	})

	err := g.EnableSystemProxy(7890)
	if err == nil {
		t.Fatal("expected cancel error")
	}
	if restoreCalls != 0 {
		t.Fatalf("cancel must not trigger restore, calls=%d", restoreCalls)
	}
	if _, statErr := os.Stat(p); !os.IsNotExist(statErr) {
		t.Fatal("unapplied journal should be removed after cancel")
	}
}

func TestEnableSystemProxyPermissionDoesNotRestore(t *testing.T) {
	p := filepath.Join(t.TempDir(), "proxy-restore.json")
	g := &Guard{path: p}
	applyProxyHook = func(proxySnapshot, string) error {
		return errNetworkSetupPermission
	}
	restoreCalls := 0
	restoreProxyHook = func() (bool, error) {
		restoreCalls++
		return false, nil
	}
	t.Cleanup(func() {
		applyProxyHook = nil
		restoreProxyHook = nil
	})

	err := g.EnableSystemProxy(7890)
	if err == nil {
		t.Fatal("expected permission error")
	}
	if restoreCalls != 0 {
		t.Fatalf("permission abort must not trigger restore, calls=%d", restoreCalls)
	}
	if _, statErr := os.Stat(p); !os.IsNotExist(statErr) {
		t.Fatal("unapplied journal should be removed after permission abort")
	}
}
