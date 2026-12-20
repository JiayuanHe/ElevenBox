package network

import (
	"context"
	"errors"
	"os"
	"testing"
)

func TestProxyCandidates(t *testing.T) {
	self := "/Applications/ElevenBox.app/Contents/Resources/sing-box"
	other := proxyProcess{pid: os.Getpid() + 1, name: "sing-box", path: "/Applications/Other Proxy.app/sing-box", started: 1}
	if !candidate(other, 1, self) || !proxyCore("MIHOMO.EXE") {
		t.Fatal("expected a possible conflict even if the file no longer exists")
	}
	if candidate(other, os.Getpid(), self) {
		t.Fatal("own child should be ignored")
	}
	for _, change := range []func(*proxyProcess){
		func(p *proxyProcess) { p.pid = 1 },
		func(p *proxyProcess) { p.pid = os.Getpid() },
		func(p *proxyProcess) { p.started = 0 },
		func(p *proxyProcess) { p.path = self },
		func(p *proxyProcess) { p.name = "clash-verge-service" },
		func(p *proxyProcess) { p.name = "sing-box-helper.exe" },
		func(p *proxyProcess) { p.name = "utun0" },
	} {
		p := other
		change(&p)
		if candidate(p, 1, self) {
			t.Errorf("unexpected target %+v", p)
		}
	}
}

func TestTUNConsent(t *testing.T) {
	if err := CheckTUNConflicts(context.Background(), "", false); err != nil {
		t.Fatal(err)
	}
	procs := []proxyProcess{{pid: 12, name: "mihomo"}, {pid: 13, name: "sing-box"}}
	for _, tc := range []struct {
		choice  conflictChoice
		wantErr error
		calls   int
	}{{cancelTUN, ErrTUNCancelled, 0}, {99, ErrTUNCancelled, 0}, {keepProxies, nil, 0}, {stopProxies, nil, 2}} {
		calls := 0
		err := resolveConflicts(tc.choice, procs, func(p proxyProcess) error {
			if p != procs[calls] {
				t.Fatal("unexpected target")
			}
			calls++
			return nil
		})
		if !errors.Is(err, tc.wantErr) || calls != tc.calls {
			t.Fatalf("choice %d: err %v, calls %d", tc.choice, err, calls)
		}
	}
	calls := 0
	err := resolveConflicts(stopProxies, procs, func(proxyProcess) error { calls++; return os.ErrPermission })
	if !errors.Is(err, os.ErrPermission) || calls != 1 {
		t.Fatal("continue after failed stop", err, calls)
	}
}
