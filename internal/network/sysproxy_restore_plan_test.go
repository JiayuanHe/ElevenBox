package network

import "testing"

func TestPlanOwnedRestoreSkipsThirdPartyKinds(t *testing.T) {
	before := map[string]proxyKindState{
		"webproxy":           {Enabled: true, Host: "proxy.corp.local", Port: "3128"},
		"securewebproxy":     {Enabled: true, Host: "proxy.corp.local", Port: "3128"},
		"socksfirewallproxy": {Enabled: false},
	}
	current := map[string]proxyKindState{
		"webproxy":           {Enabled: true, Host: "127.0.0.1", Port: "7890"},
		"securewebproxy":     {Enabled: true, Host: "10.0.0.8", Port: "8080"},
		"socksfirewallproxy": {Enabled: true, Host: "127.0.0.1", Port: "7890"},
	}
	plan := planOwnedRestore("Wi-Fi", before, current, []string{"localhost"}, []string{"localhost", "127.0.0.1"}, true, "127.0.0.1", "7890", []string{"localhost", "127.0.0.1"})
	if plan.HTTP == nil || plan.HTTP.Host != "proxy.corp.local" {
		t.Fatal("owned HTTP proxy should be restored")
	}
	if plan.HTTPS != nil {
		t.Fatal("third-party HTTPS proxy must not be restored")
	}
	if plan.SOCKS == nil {
		t.Fatal("owned SOCKS proxy should be restored")
	}
	if !plan.RestoreBypass {
		t.Fatal("unchanged ElevenBox bypass should be restored when any kind is still owned")
	}
}

func TestPlanOwnedRestoreSkipsChangedBypass(t *testing.T) {
	before := map[string]proxyKindState{
		"webproxy": {Enabled: false},
	}
	current := map[string]proxyKindState{
		"webproxy": {Enabled: true, Host: "127.0.0.1", Port: "7890"},
	}
	plan := planOwnedRestore("Wi-Fi", before, current, nil, []string{"corp.local"}, true, "127.0.0.1", "7890", []string{"localhost"})
	if plan.HTTP == nil {
		t.Fatal("owned HTTP proxy should be restored")
	}
	if plan.RestoreBypass {
		t.Fatal("bypass changed by a third party must not be overwritten")
	}
}
