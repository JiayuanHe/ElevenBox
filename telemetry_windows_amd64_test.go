package main

import (
	"elevenbox/internal/config"
	"elevenbox/internal/core"
	"elevenbox/internal/model"
	"net"
	"testing"
	"time"
)

// Exercise the actual bundled binary with an isolated profile and loopback-only
// ports. Do not call App.Connect, startup, cleanup or any OS takeover code.
func TestBundledReadOnlySnapshot(t *testing.T) {
	a := isolatedApp(t)
	state := a.GetState()
	state.Settings.SystemProxy = false
	state.Settings.TunEnabled = false
	state.Settings.AllowLAN = false
	node := model.Node{ID: "fixture", Name: "Test", Protocol: "trojan", Server: "127.0.0.1", Port: 1, Password: "fixture"}
	state.Nodes = []model.Node{node}
	var listeners []net.Listener
	for _, port := range []*int{&state.Settings.MixedPort, &state.Settings.ClashAPIPort} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners = append(listeners, ln)
		*port = ln.Addr().(*net.TCPAddr).Port
	}
	for _, ln := range listeners {
		ln.Close()
	}
	secret, err := generateSessionSecret()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.CompileSingBoxWithOptions(state, node, config.CompileOptions{ClashAPISecret: secret})
	if err != nil {
		t.Fatal(err)
	}
	err = a.runner.StartWithOptions(core.StartOptions{ConfigJSON: cfg, ClashAPIPort: state.Settings.ClashAPIPort, ClashAPISecret: secret})
	if err != nil {
		t.Fatal(err)
	}
	defer a.runner.Stop()
	a.activeMixedPort = state.Settings.MixedPort
	a.activeNode = node.ID
	a.exit = exitCache{result: ExitInfo{Status: "ok", ViaProxy: true, NodeID: node.ID, IP: "192.0.2.10"}, until: time.Now().Add(5 * time.Minute)}
	if a.GetExitInfo(false).IP != "192.0.2.10" {
		t.Fatal("cache missed")
	}
	status := a.GetRuntimeStatus()
	if !status.Connected || status.TelemetryError != "" || status.TelemetryLastOkAt == "" || status.ActiveMixedPort != state.Settings.MixedPort || status.ActiveCorePath == "" || status.ViaHelper {
		t.Fatal("invalid runtime", status)
	}
	if len(a.GetConnections()) != 0 || !a.GetFailedConnections().Available || !a.GetDnsRecords().Available {
		t.Fatal("inactive diagnostics")
	}
	if err := a.runner.Stop(); err != nil {
		t.Fatal(err)
	}
	if a.GetExitInfo(true).Status != "idle" || a.GetRuntimeStatus().ActiveMixedPort != 0 {
		t.Fatal("stale status")
	}
}
