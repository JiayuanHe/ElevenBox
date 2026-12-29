package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingProxyIPv6DefaultsTrue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	raw := []byte(`{
  "selectedNodeId": "",
  "nodes": [],
  "subscriptions": [],
  "routing": {"mode":"rule","bypassLan":true,"bypassCn":true,"blockAds":true,"customRules":[]},
  "settings": {"mixedPort":7890,"clashApiPort":9090,"systemProxy":true,"tunEnabled":false,"tunStack":"gvisor","tunStrictRoute":false,"autoHealthCheck":true,"autoRollback":true,"autoFailover":true,"autoSelectBest":true,"minimizeToTray":true,"autoStart":false,"autoConnectOnStart":false,"autoCheckUpdate":true,"autoRefreshSubs":true,"allowLan":false,"corePath":"","theme":"light","logLevel":"info"},
  "trafficHistory": []
}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := parseState(raw)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.ProxyIPv6 == nil || !*loaded.Settings.ProxyIPv6 {
		t.Fatalf("missing proxyIPv6 must default true, got %#v", loaded.Settings.ProxyIPv6)
	}
	if !loaded.Settings.ProxyIPv6Enabled() {
		t.Fatal("ProxyIPv6Enabled must be true when the field is absent")
	}

	off := []byte(`{"settings":{"proxyIPv6":false,"mixedPort":7890,"clashApiPort":9090}}`)
	loadedOff, err := parseState(off)
	if err != nil {
		t.Fatal(err)
	}
	if loadedOff.Settings.ProxyIPv6 == nil || *loadedOff.Settings.ProxyIPv6 {
		t.Fatalf("explicit proxyIPv6=false must be preserved, got %#v", loadedOff.Settings.ProxyIPv6)
	}
}
