package main

import (
	"testing"

	"elevenbox/internal/network"
)

func TestStaleTUNRepairCannotReopenDisconnectedSession(t *testing.T) {
	old := &network.TUNRoute{Name: "utun4"}
	a := &App{tunRoute: old, tunActive: true}
	a.clearActiveLocked()
	a.tunActive = false
	if a.tunRoute != nil {
		t.Fatal("cleared session retained TUN route")
	}
	for _, current := range []*network.TUNRoute{nil, {Name: "utun4"}} {
		a.tunRoute = current
		if err := a.connectSession(false, old); err != nil || a.connecting || a.tunRoute != current {
			t.Fatalf("stale repair changed current session: %v", err)
		}
	}
}
