package config

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"elevenbox/internal/model"
	"elevenbox/internal/storage"
)

func compileIPv6State(t *testing.T, mode string, forceIPv4Only bool) map[string]any {
	t.Helper()
	st := storage.DefaultState()
	st.Settings.TunEnabled = true
	st.Settings.IPv6Mode = mode
	st.Routing.ServiceRoutes = []model.ServiceRouteRule{{
		ServiceID: "chatgpt", NodeID: "n-ai", NodeName: "AI 专线", Enabled: true,
	}}
	st.Routing.CustomRules = append(st.Routing.CustomRules, model.RoutingRule{
		ID: "rule-custom-proxy", Enabled: true, MatchType: model.RuleMatchDomainSuffix, Value: "example.net", Action: model.RuleActionProxy,
	})
	st.Nodes = []model.Node{
		{ID: "n-default", Name: "默认", Protocol: "trojan", Server: "default.example", Port: 443, Password: "x"},
		{ID: "n-ai", Name: "AI 专线", Protocol: "trojan", Server: "ai.example", Port: 443, Password: "x"},
	}
	raw, err := CompileSingBoxWithOptions(st, st.Nodes[0], CompileOptions{ForceTunIPv4Only: forceIPv4Only})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"action": "predefined"`) || strings.Contains(string(raw), `"predefined"`) {
		t.Fatalf("compiled config must not contain predefined DNS action: %s", raw)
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

func routeRules(parsed map[string]any) []map[string]any {
	route, _ := parsed["route"].(map[string]any)
	raw, _ := route["rules"].([]any)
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

func hasDNSEmpty(parsed map[string]any) bool {
	for _, server := range dnsServers(parsed) {
		if server["tag"] == "dns-empty" && server["address"] == "rcode://success" {
			return true
		}
	}
	return false
}

func TestMissingIPv6ModeDefaultsBlockCompile(t *testing.T) {
	parsed := compileIPv6State(t, "", false)
	in := tunInbound(t, parsed)
	addrs := asStrings(in["address"])
	if len(addrs) != 2 || !hasULA(addrs) {
		t.Fatalf("default block TUN address = %v, want IPv4 + ULA", addrs)
	}
	if !hasDNSEmpty(parsed) {
		t.Fatal("default block mode must install dns-empty rcode://success")
	}
}

func TestCompileIPv6ModeBlockKeepsDualStackAndEmptyAAAA(t *testing.T) {
	parsed := compileIPv6State(t, model.IPv6ModeBlock, false)
	in := tunInbound(t, parsed)
	addrs := asStrings(in["address"])
	if len(addrs) != 2 || !hasULA(addrs) {
		t.Fatalf("block TUN address = %v", addrs)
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
	if !hasDNSEmpty(parsed) {
		t.Fatal("block mode must install dns-empty")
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
			if server["strategy"] != "ipv4_only" {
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

	foundSceneAAAA, foundCatchAllAAAA, foundTUNA, foundCNDirect := false, false, false, false
	for _, rule := range dnsRules(parsed) {
		qtypes := asStrings(rule["query_type"])
		if containsStr(qtypes, "AAAA") && rule["server"] == "dns-empty" {
			if rule["disable_cache"] != true {
				t.Fatalf("AAAA empty rule must disable cache: %+v", rule)
			}
			if containsStr(asStrings(rule["domain_suffix"]), "chatgpt.com") {
				foundSceneAAAA = true
			}
			if containsStr(asStrings(rule["inbound"]), "tun-in") {
				foundTUNA = true
			}
			if rule["domain_suffix"] == nil && rule["domain"] == nil && rule["rule_set"] == nil && rule["inbound"] == nil {
				foundCatchAllAAAA = true
			}
		}
		if containsStr(asStrings(rule["domain_suffix"]), "baidu.com") && rule["server"] == "dns-direct" {
			foundCNDirect = true
		}
	}
	if !foundSceneAAAA {
		t.Fatal("block mode must send chatgpt AAAA to dns-empty")
	}
	if !foundTUNA {
		t.Fatal("block mode must send TUN AAAA queries to dns-empty")
	}
	if !foundCatchAllAAAA {
		t.Fatal("block mode must send remaining AAAA queries to dns-empty")
	}
	if !foundCNDirect {
		t.Fatal("domestic direct DNS must stay on dns-direct")
	}

	rules := routeRules(parsed)
	if len(rules) == 0 || rules[0]["action"] != "sniff" {
		t.Fatalf("first route rule must stay sniff: %+v", rules)
	}
	lanIdx, directIdx, rejectIdx := -1, -1, -1
	for i, rule := range rules {
		if rule["ip_is_private"] == true && rule["outbound"] == "direct" {
			lanIdx = i
		}
		if rule["clash_mode"] == "direct" && rule["outbound"] == "direct" {
			directIdx = i
		}
		if rule["ip_version"] == float64(6) && rule["action"] == "reject" {
			rejectIdx = i
		}
	}
	if lanIdx < 0 || directIdx < 0 || rejectIdx < 0 {
		t.Fatalf("missing LAN/direct/IPv6 reject rules lan=%d direct=%d reject=%d", lanIdx, directIdx, rejectIdx)
	}
	if rejectIdx < lanIdx || rejectIdx < directIdx {
		t.Fatalf("IPv6 reject must sit after bypassLan/direct, lan=%d direct=%d reject=%d", lanIdx, directIdx, rejectIdx)
	}
}

func TestCompileIPv6ModeProxyKeepsPreferIPv4WithoutAAAAKill(t *testing.T) {
	parsed := compileIPv6State(t, model.IPv6ModeProxy, false)
	in := tunInbound(t, parsed)
	if !hasULA(asStrings(in["address"])) {
		t.Fatalf("proxy mode must keep TUN IPv6 ULA: %v", in["address"])
	}
	if hasDNSEmpty(parsed) {
		t.Fatal("proxy mode must not install dns-empty")
	}
	dns, _ := parsed["dns"].(map[string]any)
	if dns["strategy"] != "prefer_ipv4" {
		t.Fatalf("dns.strategy = %v", dns["strategy"])
	}
	for _, server := range dnsServers(parsed) {
		tag, _ := server["tag"].(string)
		if tag == "dns-remote" || tag == "dns-direct" || strings.HasPrefix(tag, "dns-scene-") {
			if server["strategy"] != "prefer_ipv4" {
				t.Fatalf("%s strategy = %v, want prefer_ipv4", tag, server["strategy"])
			}
		}
	}
	for _, rule := range dnsRules(parsed) {
		if rule["server"] == "dns-empty" {
			t.Fatalf("proxy mode must not kill AAAA: %+v", rule)
		}
	}
	rules := routeRules(parsed)
	if len(rules) == 0 || rules[0]["action"] != "sniff" {
		t.Fatalf("first route rule must stay sniff: %+v", rules)
	}
	for _, rule := range rules {
		if rule["ip_version"] == float64(6) && rule["action"] == "reject" {
			t.Fatal("proxy mode must not reject IPv6 literals")
		}
	}
}

func TestCompileIPv6ModeOffUsesIPv4OnlyTUN(t *testing.T) {
	parsed := compileIPv6State(t, model.IPv6ModeOff, false)
	addrs := asStrings(tunInbound(t, parsed)["address"])
	if len(addrs) != 1 || hasULA(addrs) {
		t.Fatalf("off mode TUN address = %v, want IPv4 only", addrs)
	}
	if !strings.HasPrefix(addrs[0], "172.23.") || !strings.HasSuffix(addrs[0], ".1/30") {
		t.Fatalf("off mode TUN IPv4 address = %v", addrs)
	}
	if hasDNSEmpty(parsed) {
		t.Fatal("off mode must not install dns-empty")
	}
}

func TestCompileForceTunIPv4OnlyDropsULA(t *testing.T) {
	parsed := compileIPv6State(t, model.IPv6ModeBlock, true)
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
