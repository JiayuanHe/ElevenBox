package config

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"elevenbox/internal/model"
	"elevenbox/internal/storage"
)

func compileIPv6State(t *testing.T, proxyIPv6 *bool, forceIPv4Only bool) map[string]any {
	t.Helper()
	st := storage.DefaultState()
	st.Settings.TunEnabled = true
	st.Settings.ProxyIPv6 = proxyIPv6
	st.Routing.ServiceRoutes = []model.ServiceRouteRule{{
		ServiceID: "chatgpt", NodeID: "n-ai", NodeName: "AI 专线", Enabled: true,
	}}
	st.Nodes = []model.Node{
		{ID: "n-default", Name: "默认", Protocol: "trojan", Server: "default.example", Port: 443, Password: "x"},
		{ID: "n-ai", Name: "AI 专线", Protocol: "trojan", Server: "ai.example", Port: 443, Password: "x"},
	}
	raw, err := CompileSingBoxWithOptions(st, st.Nodes[0], CompileOptions{ForceTunIPv4Only: forceIPv4Only})
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	return parsed
}

func tunInbound(t *testing.T, parsed map[string]any) map[string]any {
	t.Helper()
	inbounds, _ := parsed["inbounds"].([]any)
	for _, item := range inbounds {
		in, _ := item.(map[string]any)
		if in["tag"] == "tun-in" {
			return in
		}
	}
	t.Fatal("missing tun-in")
	return nil
}

func dnsServers(parsed map[string]any) []map[string]any {
	dns, _ := parsed["dns"].(map[string]any)
	raw, _ := dns["servers"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if server, ok := item.(map[string]any); ok {
			out = append(out, server)
		}
	}
	return out
}

func dnsRules(parsed map[string]any) []map[string]any {
	dns, _ := parsed["dns"].(map[string]any)
	raw, _ := dns["rules"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if rule, ok := item.(map[string]any); ok {
			out = append(out, rule)
		}
	}
	return out
}

func asStrings(v any) []string {
	raw, _ := v.([]any)
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func containsStr(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func hasULA(addrs []string) bool {
	for _, addr := range addrs {
		if strings.HasPrefix(addr, "fdfe:dcba:9876:") && strings.HasSuffix(addr, "::1/126") {
			return true
		}
	}
	return false
}

func TestCompileTUNDualStackRegardlessOfProxyIPv6(t *testing.T) {
	on := true
	off := false
	for _, flag := range []*bool{nil, &on, &off} {
		parsed := compileIPv6State(t, flag, false)
		in := tunInbound(t, parsed)
		addrs := asStrings(in["address"])
		if len(addrs) != 2 || !hasULA(addrs) {
			t.Fatalf("proxyIPv6=%v TUN address = %v, want IPv4 + ULA", flag, addrs)
		}
		if in["auto_route"] != true {
			t.Fatalf("auto_route = %v", in["auto_route"])
		}
		excludes := asStrings(in["route_exclude_address"])
		for _, want := range []string{"10.0.0.0/8", "192.168.0.0/16", "169.254.0.0/16", "fe80::/10", "ff00::/8"} {
			if !containsStr(excludes, want) {
				t.Fatalf("missing route_exclude_address %s in %v", want, excludes)
			}
		}
		if in["stack"] != "gvisor" {
			t.Fatalf("default TUN stack changed: %v", in["stack"])
		}
	}
}

func TestCompileProxyIPv6OnKeepsPreferIPv4WithoutAAAAKill(t *testing.T) {
	on := true
	parsed := compileIPv6State(t, &on, false)
	dns, _ := parsed["dns"].(map[string]any)
	if dns["strategy"] != "prefer_ipv4" {
		t.Fatalf("dns.strategy = %v", dns["strategy"])
	}
	for _, server := range dnsServers(parsed) {
		tag, _ := server["tag"].(string)
		if tag == "dns-remote" || tag == "dns-direct" || strings.HasPrefix(tag, "dns-scene-") {
			if strategy, ok := server["strategy"]; ok && strategy == "ipv4_only" {
				t.Fatalf("%s must not force ipv4_only when proxy IPv6 is on: %+v", tag, server)
			}
		}
		if tag == "dns-direct" && server["strategy"] != "prefer_ipv4" {
			t.Fatalf("dns-direct strategy = %v", server["strategy"])
		}
	}
	for _, rule := range dnsRules(parsed) {
		if rule["action"] == "predefined" && rule["rcode"] == "NOERROR" {
			t.Fatalf("proxy IPv6 on must not install AAAA empty answers: %+v", rule)
		}
	}
}

func TestCompileProxyIPv6OffKeepsTUNULAAndBlocksProxyAAAA(t *testing.T) {
	off := false
	parsed := compileIPv6State(t, &off, false)
	in := tunInbound(t, parsed)
	if !hasULA(asStrings(in["address"])) {
		t.Fatalf("closing proxy IPv6 must keep TUN IPv6 ULA: %v", in["address"])
	}

	foundRemote, foundDirect, foundScene := false, false, false
	for _, server := range dnsServers(parsed) {
		switch server["tag"] {
		case "dns-remote":
			foundRemote = true
			if server["strategy"] != "ipv4_only" {
				t.Fatalf("dns-remote strategy = %v", server["strategy"])
			}
		case "dns-direct":
			foundDirect = true
			if server["strategy"] != "prefer_ipv4" {
				t.Fatalf("dns-direct strategy = %v", server["strategy"])
			}
		case "dns-scene-chatgpt":
			foundScene = true
			if server["strategy"] != "ipv4_only" {
				t.Fatalf("dns-scene-chatgpt strategy = %v", server["strategy"])
			}
		}
	}
	if !foundRemote || !foundDirect || !foundScene {
		t.Fatalf("missing DNS servers remote=%v direct=%v scene=%v", foundRemote, foundDirect, foundScene)
	}

	foundSceneAAAA, foundCatchAllAAAA, foundCNDirect := false, false, false
	for _, rule := range dnsRules(parsed) {
		qtypes := asStrings(rule["query_type"])
		if containsStr(qtypes, "AAAA") && rule["action"] == "predefined" && rule["rcode"] == "NOERROR" {
			if containsStr(asStrings(rule["domain_suffix"]), "chatgpt.com") {
				foundSceneAAAA = true
			}
			if rule["domain_suffix"] == nil && rule["domain"] == nil && rule["rule_set"] == nil {
				foundCatchAllAAAA = true
			}
			if rule["rcode"] == "REFUSED" {
				t.Fatal("AAAA empty answer must not use REFUSED")
			}
		}
		if containsStr(asStrings(rule["domain_suffix"]), "baidu.com") && rule["server"] == "dns-direct" {
			foundCNDirect = true
		}
	}
	if !foundSceneAAAA {
		t.Fatal("proxy IPv6 off must return predefined NOERROR for chatgpt AAAA")
	}
	if !foundCatchAllAAAA {
		t.Fatal("proxy IPv6 off must return predefined NOERROR for remaining proxy AAAA")
	}
	if !foundCNDirect {
		t.Fatal("domestic direct DNS must stay on dns-direct")
	}
}

func TestCompileForceTunIPv4OnlyDropsULA(t *testing.T) {
	parsed := compileIPv6State(t, nil, true)
	addrs := asStrings(tunInbound(t, parsed)["address"])
	if len(addrs) != 1 || hasULA(addrs) {
		t.Fatalf("IPv4 fallback TUN address = %v", addrs)
	}
}

func TestRetryTUNStartFallsBackToIPv4(t *testing.T) {
	var attempts []bool
	var logs []string
	err := RetryTUNStart(func(forceIPv4Only bool) error {
		attempts = append(attempts, forceIPv4Only)
		if !forceIPv4Only {
			return errors.New("configure tun interface: set ipv6 address: protocol not supported")
		}
		return nil
	}, func(msg string) {
		logs = append(logs, msg)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(attempts) != 2 || attempts[0] || !attempts[1] {
		t.Fatalf("attempts = %v, want dual-stack then IPv4-only", attempts)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "仅 IPv4") {
		t.Fatalf("fallback log = %v", logs)
	}
}

func TestRetryTUNStartDoesNotRetryUnrelatedFailure(t *testing.T) {
	calls := 0
	err := RetryTUNStart(func(forceIPv4Only bool) error {
		calls++
		return errors.New("bind mixed port: address already in use")
	}, nil)
	if err == nil || calls != 1 {
		t.Fatalf("unrelated failure retried: calls=%d err=%v", calls, err)
	}
}
