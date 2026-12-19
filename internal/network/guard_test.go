package network

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProxyJournal(t *testing.T) {
	p := filepath.Join(t.TempDir(), "proxy-restore.json")
	g := &Guard{path: p}
	if ok, err := g.DisableSystemProxySafe(); ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := g.save(proxyJournal{}); err != nil {
		t.Fatal(err)
	}
	restart := &Guard{path: p}
	if _, err := restart.DisableSystemProxySafe(); err == nil {
		t.Fatal("accepted invalid snapshot")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("removed snapshot on error", err)
	}
}
