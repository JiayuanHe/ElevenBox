package config

import (
	"encoding/json"
	"strings"
	"testing"

	"elevenbox/internal/model"
	"elevenbox/internal/storage"
)

func TestBuiltinServicePresetsAreComplete(t *testing.T) {
	if len(BuiltinServicePresets) != 9 {
		t.Fatalf("want 9 presets, got %d", len(BuiltinServicePresets))
	}
	want := map[string][]string{
		"chatgpt":  {"openai.com", "chatgpt.com", "oaistatic.com", "oaiusercontent.com", "auth0.openai.com"},
		"claude":   {"claude.ai", "anthropic.com", "claudeusercontent.com"},
		"gemini":   {"gemini.google.com", "aistudio.google.com", "generativelanguage.googleapis.com", "notebooklm.google.com"},
		"cursor":   {"cursor.sh", "cursor.com", "githubcopilot.com", "copilot.github.com"},
		"youtube":  {"youtube.com", "youtu.be", "googlevideo.com", "ytimg.com", "ggpht.com"},
		"netflix":  {"netflix.com", "nflxvideo.net", "nflximg.net", "nflxext.com"},
		"telegram": {"telegram.org", "t.me", "telegra.ph", "tdesktop.com"},
		"x":        {"x.com", "twitter.com", "twimg.com", "t.co"},
		"github":   {"github.com", "githubusercontent.com", "githubassets.com"},
	}
	for _, preset := range BuiltinServicePresets {
		domains, ok := want[preset.ID]
		if !ok {
			t.Fatalf("unexpected preset %s", preset.ID)
		}
		if strings.Join(preset.Domains, ",") != strings.Join(domains, ",") {
			t.Fatalf("%s domains = %v", preset.ID, preset.Domains)
		}
	}
}

func TestCompileAllNineServicePresets(t *testing.T) {
	st := storage.DefaultState()
	st.Nodes = []model.Node{
		{ID: "n-default", Name: "默认", Protocol: "trojan", Server: "default.example", Port: 443, Password: "x"},
		{ID: "n-ai", Name: "AI 专线", Protocol: "trojan", Server: "ai.example", Port: 443, Password: "x"},
	}
	st.SelectedNodeID = "n-default"
	for _, preset := range BuiltinServicePresets {
		st.Routing.ServiceRoutes = append(st.Routing.ServiceRoutes, model.ServiceRouteRule{
			ServiceID: preset.ID, NodeID: "n-ai", NodeName: "AI 专线", Enabled: true,
		})
	}
	raw, err := CompileSingBox(st, st.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, preset := range BuiltinServicePresets {
		tag := ServiceSceneTag(preset.ID)
		if !strings.Contains(text, `"tag": "`+tag+`"`) {
			t.Fatalf("missing compiled selector %s", tag)
		}
		if !strings.Contains(text, preset.Domains[0]) {
			t.Fatalf("missing domain %s for %s", preset.Domains[0], preset.ID)
		}
	}
}

func TestCompileServiceRoutesPriorityAndDNS(t *testing.T) {
	st := storage.DefaultState()
	st.Nodes = []model.Node{
		{ID: "n-default", Name: "默认", Protocol: "trojan", Server: "default.example", Port: 443, Password: "x"},
		{ID: "n-ai", Name: "AI 专线", Protocol: "trojan", Server: "ai.example", Port: 443, Password: "x"},
	}
	st.SelectedNodeID = "n-default"
	st.Routing.CustomRules = []model.RoutingRule{
		{ID: "custom-claude", Enabled: true, MatchType: model.RuleMatchDomainSuffix, Value: "claude.ai", Action: model.RuleActionDirect},
	}
	st.Routing.ServiceRoutes = []model.ServiceRouteRule{
		{ServiceID: "chatgpt", NodeID: "n-ai", NodeName: "AI 专线", Enabled: true},
		{ServiceID: "claude", NodeID: "n-ai", Enabled: true},
		{ServiceID: "youtube", NodeID: "missing", NodeName: "旧节点", Enabled: true},
	}
	raw, err := CompileSingBox(st, st.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		DNS struct {
			Rules []map[string]any `json:"rules"`
		} `json:"dns"`
		Outbounds []map[string]any `json:"outbounds"`
		Route     struct {
			Rules []map[string]any `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}

	sceneFound := false
	for _, ob := range cfg.Outbounds {
		if ob["tag"] == "scene-chatgpt" {
			sceneFound = true
			if ob["default"] != "node-n-ai" {
				t.Fatalf("scene-chatgpt default = %v", ob["default"])
			}
		}
		if ob["tag"] == "scene-youtube" {
			t.Fatal("missing node must not compile a scene selector")
		}
	}
	if !sceneFound {
		t.Fatal("expected scene-chatgpt selector")
	}

	customIdx, serviceIdx, globalIdx, cnIdx := -1, -1, -1, -1
	youtubeOutbound := ""
	for i, rule := range cfg.Route.Rules {
		if domains, ok := rule["domain_suffix"].([]any); ok && len(domains) > 0 && domains[0] == "claude.ai" && rule["outbound"] == "direct" {
			customIdx = i
		}
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "chatgpt.com") {
			serviceIdx = i
			if rule["outbound"] != "scene-chatgpt" {
				t.Fatalf("chatgpt outbound = %v", rule["outbound"])
			}
		}
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "youtube.com") {
			youtubeOutbound, _ = rule["outbound"].(string)
		}
		if rule["clash_mode"] == "global" {
			globalIdx = i
		}
		if suffixes, ok := rule["domain_suffix"].([]any); ok && containsAny(suffixes, "baidu.com") {
			cnIdx = i
		}
	}
	if customIdx < 0 || serviceIdx < 0 || globalIdx < 0 || cnIdx < 0 {
		t.Fatalf("missing rules custom=%d service=%d global=%d cn=%d", customIdx, serviceIdx, globalIdx, cnIdx)
	}
	if !(customIdx < serviceIdx && serviceIdx < globalIdx && globalIdx < cnIdx) {
		t.Fatalf("priority broken custom=%d service=%d global=%d cn=%d", customIdx, serviceIdx, globalIdx, cnIdx)
	}
	if youtubeOutbound != "proxy" {
		t.Fatalf("offline node should fall back to proxy, got %q", youtubeOutbound)
	}

	dnsService := false
	for _, rule := range cfg.DNS.Rules {
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "chatgpt.com") && rule["server"] == "dns-remote" {
			dnsService = true
		}
	}
	if !dnsService {
		t.Fatal("enabled service route domains must use remote DNS")
	}
}

func TestSimulateDomainRouteHitsServiceRoute(t *testing.T) {
	cfg := model.RoutingConfig{
		Mode:        model.RoutingModeRule,
		BypassCN:    true,
		CustomRules: []model.RoutingRule{{Enabled: true, MatchType: model.RuleMatchDomainSuffix, Value: "openai.com", Action: model.RuleActionDirect}},
		ServiceRoutes: []model.ServiceRouteRule{
			{ServiceID: "chatgpt", NodeID: "n-ai", NodeName: "AI 专线", Enabled: true},
		},
	}
	nodes := []model.Node{{ID: "n-ai", Name: "AI 专线"}, {ID: "n-default", Name: "默认节点"}}
	sim := SimulateDomainRouteWithNodes(cfg, nodes, "n-default", "api.openai.com")
	if sim.Action != "direct" || sim.ServiceName != "" {
		t.Fatalf("custom rule must win: %+v", sim)
	}
	sim = SimulateDomainRouteWithNodes(cfg, nodes, "n-default", "chatgpt.com")
	if sim.Action != "proxy" || sim.ServiceName != "ChatGPT / OpenAI" || sim.NodeName != "AI 专线" {
		t.Fatalf("service hit = %+v", sim)
	}
}

func TestCustomProxyDoesNotHijackBoundServiceRoutes(t *testing.T) {
	st := storage.DefaultState()
	st.Nodes = []model.Node{
		{ID: "n-default", Name: "默认", Protocol: "trojan", Server: "default.example", Port: 443, Password: "x"},
		{ID: "n-ai", Name: "美国硅谷 AI 专线 04", Protocol: "trojan", Server: "ai.example", Port: 443, Password: "x"},
		{ID: "n-gh", Name: "GitHub 专线", Protocol: "trojan", Server: "gh.example", Port: 443, Password: "x"},
	}
	st.SelectedNodeID = "n-default"
	st.Routing.ServiceRoutes = []model.ServiceRouteRule{
		{ServiceID: "chatgpt", NodeID: "n-ai", NodeName: "美国硅谷 AI 专线 04", Enabled: true},
		{ServiceID: "github", NodeID: "n-gh", NodeName: "GitHub 专线", Enabled: true},
	}

	raw, err := CompileSingBox(st, st.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		DNS struct {
			Rules []map[string]any `json:"rules"`
		} `json:"dns"`
		Route struct {
			Rules []map[string]any `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}

	chatgptIdx, githubIdx, openaiProxyIdx, githubProxyIdx := -1, -1, -1, -1
	chatgptOutbound, githubOutbound := "", ""
	for i, rule := range cfg.Route.Rules {
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "chatgpt.com") {
			chatgptIdx = i
			chatgptOutbound, _ = rule["outbound"].(string)
		}
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "githubusercontent.com") {
			githubIdx = i
			githubOutbound, _ = rule["outbound"].(string)
		}
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "openai.com") && rule["outbound"] == "proxy" {
			openaiProxyIdx = i
		}
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "github.com") && rule["outbound"] == "proxy" && !containsAny(domains, "githubusercontent.com") {
			githubProxyIdx = i
		}
	}
	if chatgptIdx < 0 || githubIdx < 0 || openaiProxyIdx < 0 || githubProxyIdx < 0 {
		t.Fatalf("missing compiled rules chatgpt=%d github=%d openaiProxy=%d githubProxy=%d", chatgptIdx, githubIdx, openaiProxyIdx, githubProxyIdx)
	}
	if chatgptOutbound != "scene-chatgpt" {
		t.Fatalf("chatgpt outbound = %q, want scene-chatgpt", chatgptOutbound)
	}
	if githubOutbound != "scene-github" {
		t.Fatalf("github outbound = %q, want scene-github", githubOutbound)
	}
	if !(chatgptIdx < openaiProxyIdx && githubIdx < githubProxyIdx) {
		t.Fatalf("custom proxy still precedes service routes chatgpt=%d openaiProxy=%d github=%d githubProxy=%d", chatgptIdx, openaiProxyIdx, githubIdx, githubProxyIdx)
	}

	dnsChatGPT, dnsOpenAIProxy := -1, -1
	for i, rule := range cfg.DNS.Rules {
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "chatgpt.com") && rule["server"] == "dns-remote" {
			dnsChatGPT = i
		}
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "openai.com") && rule["server"] == "dns-remote" && !containsAny(domains, "chatgpt.com") {
			dnsOpenAIProxy = i
		}
	}
	if dnsChatGPT < 0 || dnsOpenAIProxy < 0 || dnsChatGPT >= dnsOpenAIProxy {
		t.Fatalf("DNS priority broken chatgpt=%d openaiProxy=%d", dnsChatGPT, dnsOpenAIProxy)
	}

	nodes := st.Nodes
	for _, domain := range []string{"openai.com", "api.openai.com"} {
		sim := SimulateDomainRouteWithNodes(st.Routing, nodes, "n-default", domain)
		if sim.Action != "proxy" || sim.ServiceID != "chatgpt" || sim.ServiceName != "ChatGPT / OpenAI" || sim.NodeName != "美国硅谷 AI 专线 04" {
			t.Fatalf("%s must hit bound ChatGPT scene, got %+v", domain, sim)
		}
		if strings.Contains(sim.Reason, "自定义黑名单") {
			t.Fatalf("%s was stolen by custom proxy: %s", domain, sim.Reason)
		}
		wantReason := "专属线路 " + domain + " · 命中「ChatGPT / OpenAI」→ 出口：美国硅谷 AI 专线 04"
		if sim.Reason != wantReason {
			t.Fatalf("%s reason = %q, want %q", domain, sim.Reason, wantReason)
		}
	}

	githubSim := SimulateDomainRouteWithNodes(st.Routing, nodes, "n-default", "github.com")
	if githubSim.ServiceID != "github" || githubSim.NodeName != "GitHub 专线" {
		t.Fatalf("default github.com proxy must not steal bound GitHub scene, got %+v", githubSim)
	}

	directCfg := st.Routing
	directCfg.CustomRules = append([]model.RoutingRule{}, st.Routing.CustomRules...)
	directCfg.CustomRules = append(directCfg.CustomRules, model.RoutingRule{
		ID: "openai-direct", Enabled: true, MatchType: model.RuleMatchDomainSuffix, Value: "openai.com", Action: model.RuleActionDirect,
	})
	directSim := SimulateDomainRouteWithNodes(directCfg, nodes, "n-default", "openai.com")
	if directSim.Action != "direct" || directSim.ServiceName != "" {
		t.Fatalf("openai.com -> direct must beat service route, got %+v", directSim)
	}

	blockCfg := st.Routing
	blockCfg.CustomRules = append([]model.RoutingRule{}, st.Routing.CustomRules...)
	blockCfg.CustomRules = append(blockCfg.CustomRules, model.RoutingRule{
		ID: "openai-block", Enabled: true, MatchType: model.RuleMatchDomainSuffix, Value: "openai.com", Action: model.RuleActionBlock,
	})
	blockSim := SimulateDomainRouteWithNodes(blockCfg, nodes, "n-default", "openai.com")
	if blockSim.Action != "block" || blockSim.ServiceName != "" {
		t.Fatalf("openai.com -> block must beat service route, got %+v", blockSim)
	}

	st.Routing.CustomRules = append(st.Routing.CustomRules, model.RoutingRule{
		ID: "openai-direct-compile", Enabled: true, MatchType: model.RuleMatchDomainSuffix, Value: "openai.com", Action: model.RuleActionDirect,
	})
	raw, err = CompileSingBox(st, st.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	directIdx, serviceIdx := -1, -1
	for i, rule := range cfg.Route.Rules {
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "openai.com") && rule["outbound"] == "direct" {
			directIdx = i
		}
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "chatgpt.com") {
			serviceIdx = i
		}
	}
	if directIdx < 0 || serviceIdx < 0 || directIdx >= serviceIdx {
		t.Fatalf("direct custom rule must stay above service route direct=%d service=%d", directIdx, serviceIdx)
	}

	st.Routing.CustomRules[len(st.Routing.CustomRules)-1].Action = model.RuleActionBlock
	raw, err = CompileSingBox(st, st.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	blockIdx, serviceIdx := -1, -1
	for i, rule := range cfg.Route.Rules {
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "openai.com") && rule["action"] == "reject" {
			blockIdx = i
		}
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "chatgpt.com") {
			serviceIdx = i
		}
	}
	if blockIdx < 0 || serviceIdx < 0 || blockIdx >= serviceIdx {
		t.Fatalf("block custom rule must stay above service route block=%d service=%d", blockIdx, serviceIdx)
	}
}

func TestServiceRouteEnabledDefaultsTrue(t *testing.T) {
	var route model.ServiceRouteRule
	if err := json.Unmarshal([]byte(`{"serviceId":"chatgpt","nodeId":"n-ai"}`), &route); err != nil {
		t.Fatal(err)
	}
	if !route.Enabled {
		t.Fatal("missing enabled must default to true")
	}
	if err := json.Unmarshal([]byte(`{"serviceId":"chatgpt","nodeId":"n-ai","enabled":false}`), &route); err != nil {
		t.Fatal(err)
	}
	if route.Enabled {
		t.Fatal("explicit enabled=false must be preserved")
	}
}

func TestRebindServiceRoutesBySubscriptionAndName(t *testing.T) {
	state := model.AppState{
		Nodes: []model.Node{{ID: "new-id", Name: "日本节点", SubscriptionID: "sub-1"}},
		Routing: model.RoutingConfig{ServiceRoutes: []model.ServiceRouteRule{
			{ServiceID: "youtube", NodeID: "old-id", NodeName: "日本节点", SubscriptionID: "sub-1", Enabled: true},
		}},
	}
	RebindServiceRoutes(&state)
	if state.Routing.ServiceRoutes[0].NodeID != "new-id" {
		t.Fatalf("expected rebound node, got %+v", state.Routing.ServiceRoutes[0])
	}
}

func containsAny(items []any, want string) bool {
	for _, item := range items {
		if s, ok := item.(string); ok && s == want {
			return true
		}
	}
	return false
}
