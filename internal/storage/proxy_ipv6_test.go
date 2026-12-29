package storage

import (
	"os"
	"path/filepath"
	"testing"

	"elevenbox/internal/model"
)

func TestMissingIPv6ModeDefaultsBlock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	raw := []byte(`{
  "selectedNodeId": "",
  "nodes": [],
  "subscriptions": [],
  "routing": {"mode":"rule","bypassLan":true,"bypassCn":true,"blockAds":true,"customRules":[]},
  "settings": {"mixedPort":7890,"clashApiPort":9090,"systemProxy":true,"tunEnabled":false,"tunStack":"gvisor","tunStrictRoute":false,"proxyIPv6":true,"autoHealthCheck":true,"autoRollback":true,"autoFailover":true,"autoSelectBest":true,"minimizeToTray":true,"autoStart":false,"autoConnectOnStart":false,"autoCheckUpdate":true,"autoRefreshSubs":true,"allowLan":false,"corePath":"","theme":"light","logLevel":"info"},
  "trafficHistory": []
}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := parseState(raw)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.IPv6Mode != model.IPv6ModeBlock {
		t.Fatalf("missing ipv6Mode must default block, got %q", loaded.Settings.IPv6Mode)
	}
	if loaded.Settings.ResolvedIPv6Mode() != model.IPv6ModeBlock {
		t.Fatal("legacy proxyIPv6=true must not keep dual-stack proxy as default")
	}
	if loaded.Settings.ProxyIPv6 == nil || !*loaded.Settings.ProxyIPv6 {
		t.Fatalf("legacy proxyIPv6 must still deserialize, got %#v", loaded.Settings.ProxyIPv6)
	}

	off := []byte(`{"settings":{"ipv6Mode":"off","proxyIPv6":false,"mixedPort":7890,"clashApiPort":9090}}`)
	loadedOff, err := parseState(off)
	if err != nil {
		t.Fatal(err)
	}
	if loadedOff.Settings.IPv6Mode != model.IPv6ModeOff {
		t.Fatalf("explicit ipv6Mode=off must be preserved, got %q", loadedOff.Settings.IPv6Mode)
	}
	if loadedOff.Settings.ProxyIPv6 == nil || *loadedOff.Settings.ProxyIPv6 {
		t.Fatalf("explicit proxyIPv6=false must still deserialize, got %#v", loadedOff.Settings.ProxyIPv6)
	}
}
