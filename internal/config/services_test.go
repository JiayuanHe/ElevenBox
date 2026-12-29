package config

import (
	"encoding/json"
	"strings"
	"testing"

	"elevenbox/internal/model"
	"elevenbox/internal/storage"
)

func TestBuiltinServicePresetsAreComplete(t *testing.T) {
	if len(BuiltinServicePresets) != 11 {
		t.Fatalf("want 11 presets, got %d", len(BuiltinServicePresets))
	}
	want := map[string][]string{
		"chatgpt":  {"openai.com", "chatgpt.com", "oaistatic.com", "oaiusercontent.com", "oai.com", "sora.com", "chatgpt.livekit.cloud", "turn.livekit.cloud", "featuregates.org", "statsigapi.net"},
		"claude":   {"claude.ai", "anthropic.com", "claudeusercontent.com"},
		"gemini":   {"gemini.google.com", "aistudio.google.com", "generativelanguage.googleapis.com", "notebooklm.google.com"},
		"grok":     {"grok.com", "x.ai"},
		"google":   {"google.com", "googleapis.com", "gstatic.com", "googleusercontent.com", "g.co", "goo.gl", "google.com.hk"},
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
		for _, domain := range preset.Domains {
			if domain != strings.ToLower(domain) || strings.HasPrefix(domain, ".") {
				t.Fatalf("%s domain %q must be lowercase and without a leading dot", preset.ID, domain)
			}
		}
	}
	chatgpt, _ := LookupServicePreset("chatgpt")
	if len(chatgpt.Domains) != 10 {
		t.Fatalf("chatgpt domains = %d, want 10", len(chatgpt.Domains))
	}
	for _, domain := range chatgpt.Domains {
		if domain == "auth0.openai.com" {
			t.Fatal("auth0.openai.com is already covered by openai.com")
		}
	}
}

func TestCompileAllElevenServicePresets(t *testing.T) {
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
			if ob["interrupt_exist_connections"] != true {
				t.Fatalf("scene-chatgpt interrupt_exist_connections = %v, want true", ob["interrupt_exist_connections"])
			}
		}
		if ob["tag"] == "proxy" && ob["interrupt_exist_connections"] != false {
			t.Fatalf("proxy interrupt_exist_connections = %v, want false", ob["interrupt_exist_connections"])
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
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "chatgpt.com") && rule["server"] == "dns-scene-chatgpt" {
			dnsService = true
		}
	}
	if !dnsService {
		t.Fatal("bound service route domains must use dns-scene-chatgpt")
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
		if domains, ok := rule["domain_suffix"].([]any); ok && containsAny(domains, "chatgpt.com") && rule["server"] == "dns-scene-chatgpt" {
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

func TestGeminiAndYouTubeBeatGoogleRegardlessOfAddOrder(t *testing.T) {
	st := storage.DefaultState()
	st.Nodes = []model.Node{
		{ID: "n-default", Name: "默认", Protocol: "trojan", Server: "default.example", Port: 443, Password: "x"},
		{ID: "n-google", Name: "Google 节点", Protocol: "trojan", Server: "google.example", Port: 443, Password: "x"},
		{ID: "n-gemini", Name: "Gemini 节点", Protocol: "trojan", Server: "gemini.example", Port: 443, Password: "x"},
		{ID: "n-yt", Name: "YouTube 节点", Protocol: "trojan", Server: "yt.example", Port: 443, Password: "x"},
	}
	st.SelectedNodeID = "n-default"
	st.Routing.ServiceRoutes = []model.ServiceRouteRule{
		{ServiceID: "google", NodeID: "n-google", NodeName: "Google 节点", Enabled: true},
		{ServiceID: "gemini", NodeID: "n-gemini", NodeName: "Gemini 节点", Enabled: true},
		{ServiceID: "youtube", NodeID: "n-yt", NodeName: "YouTube 节点", Enabled: true},
	}
	raw, err := CompileSingBox(st, st.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		DNS struct {
			Servers []map[string]any `json:"servers"`
			Rules   []map[string]any `json:"rules"`
		} `json:"dns"`
		Outbounds []map[string]any `json:"outbounds"`
		Route     struct {
			Rules []map[string]any `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}

	geminiIdx, youtubeIdx, googleIdx := -1, -1, -1
	for i, rule := range cfg.Route.Rules {
		domains, ok := rule["domain_suffix"].([]any)
		if !ok {
			continue
		}
		if containsAny(domains, "gemini.google.com") {
			geminiIdx = i
			if rule["outbound"] != "scene-gemini" {
				t.Fatalf("gemini outbound = %v", rule["outbound"])
			}
		}
		if containsAny(domains, "youtube.com") {
			youtubeIdx = i
			if rule["outbound"] != "scene-youtube" {
				t.Fatalf("youtube outbound = %v", rule["outbound"])
			}
		}
		if containsAny(domains, "google.com") && !containsAny(domains, "gemini.google.com") {
			googleIdx = i
			if rule["outbound"] != "scene-google" {
				t.Fatalf("google outbound = %v", rule["outbound"])
			}
		}
	}
	if geminiIdx < 0 || youtubeIdx < 0 || googleIdx < 0 {
		t.Fatalf("missing compiled rules gemini=%d youtube=%d google=%d", geminiIdx, youtubeIdx, googleIdx)
	}
	if !(geminiIdx < googleIdx && youtubeIdx < googleIdx) {
		t.Fatalf("specific services must precede google gemini=%d youtube=%d google=%d", geminiIdx, youtubeIdx, googleIdx)
	}

	dnsGemini, dnsGoogle := -1, -1
	for i, rule := range cfg.DNS.Rules {
		domains, ok := rule["domain_suffix"].([]any)
		if !ok {
			continue
		}
		if containsAny(domains, "gemini.google.com") && rule["server"] == "dns-scene-gemini" {
			dnsGemini = i
		}
		if containsAny(domains, "google.com") && !containsAny(domains, "gemini.google.com") && rule["server"] == "dns-scene-google" {
			dnsGoogle = i
		}
	}
	if dnsGemini < 0 || dnsGoogle < 0 || dnsGemini >= dnsGoogle {
		t.Fatalf("DNS priority broken gemini=%d google=%d", dnsGemini, dnsGoogle)
	}

	foundGeminiDNS, foundGoogleDNS := false, false
	for _, server := range cfg.DNS.Servers {
		if server["tag"] == "dns-scene-gemini" {
			foundGeminiDNS = true
			if server["address"] != "https://1.1.1.1/dns-query" || server["detour"] != "scene-gemini" {
				t.Fatalf("dns-scene-gemini = %+v", server)
			}
		}
		if server["tag"] == "dns-scene-google" {
			foundGoogleDNS = true
			if server["detour"] != "scene-google" {
				t.Fatalf("dns-scene-google detour = %v", server["detour"])
			}
		}
		if server["tag"] == "dns-remote" && server["detour"] != "proxy" {
			t.Fatalf("dns-remote detour changed: %v", server["detour"])
		}
	}
	if !foundGeminiDNS || !foundGoogleDNS {
		t.Fatal("bound scenes must compile dedicated dns-scene servers")
	}

	nodes := st.Nodes
	geminiHit := SimulateDomainRouteWithNodes(st.Routing, nodes, "n-default", "gemini.google.com")
	if geminiHit.ServiceID != "gemini" || geminiHit.NodeName != "Gemini 节点" {
		t.Fatalf("gemini.google.com stolen: %+v", geminiHit)
	}
	googleHit := SimulateDomainRouteWithNodes(st.Routing, nodes, "n-default", "google.com")
	if googleHit.ServiceID != "google" || googleHit.NodeName != "Google 节点" {
		t.Fatalf("google.com = %+v", googleHit)
	}
	aiStudio := SimulateDomainRouteWithNodes(st.Routing, nodes, "n-default", "generativelanguage.googleapis.com")
	if aiStudio.ServiceID != "gemini" {
		t.Fatalf("generativelanguage.googleapis.com = %+v", aiStudio)
	}
}

func TestGrokIndependentFromXAndChatGPTNewDomains(t *testing.T) {
	cfg := model.RoutingConfig{
		Mode: model.RoutingModeRule,
		ServiceRoutes: []model.ServiceRouteRule{
			{ServiceID: "x", NodeID: "n-x", NodeName: "X 节点", Enabled: true},
			{ServiceID: "grok", NodeID: "n-grok", NodeName: "Grok 节点", Enabled: true},
			{ServiceID: "chatgpt", NodeID: "n-ai", NodeName: "AI 专线", Enabled: true},
			{ServiceID: "google", NodeID: "n-google", NodeName: "Google 节点", Enabled: true},
			{ServiceID: "gemini", NodeID: "n-gemini", NodeName: "Gemini 节点", Enabled: true},
		},
	}
	nodes := []model.Node{
		{ID: "n-x", Name: "X 节点"},
		{ID: "n-grok", Name: "Grok 节点"},
		{ID: "n-ai", Name: "AI 专线"},
		{ID: "n-google", Name: "Google 节点"},
		{ID: "n-gemini", Name: "Gemini 节点"},
		{ID: "n-default", Name: "默认节点"},
	}
	grok := SimulateDomainRouteWithNodes(cfg, nodes, "n-default", "grok.com")
	if grok.ServiceID != "grok" || grok.ServiceName != "Grok / xAI" || grok.NodeName != "Grok 节点" {
		t.Fatalf("grok.com = %+v", grok)
	}
	xai := SimulateDomainRouteWithNodes(cfg, nodes, "n-default", "x.ai")
	if xai.ServiceID != "grok" {
		t.Fatalf("x.ai = %+v", xai)
	}
	twitter := SimulateDomainRouteWithNodes(cfg, nodes, "n-default", "x.com")
	if twitter.ServiceID != "x" || twitter.NodeName != "X 节点" {
		t.Fatalf("x.com must stay on X / Twitter, got %+v", twitter)
	}
	for _, domain := range []string{"sora.com", "oai.com", "chatgpt.livekit.cloud", "turn.livekit.cloud", "featuregates.org", "statsigapi.net"} {
		hit := SimulateDomainRouteWithNodes(cfg, nodes, "n-default", domain)
		if hit.ServiceID != "chatgpt" {
			t.Fatalf("%s = %+v", domain, hit)
		}
	}
	gemini := SimulateDomainRouteWithNodes(cfg, nodes, "n-default", "gemini.google.com")
	if gemini.ServiceID != "gemini" {
		t.Fatalf("gemini.google.com = %+v", gemini)
	}
	google := SimulateDomainRouteWithNodes(cfg, nodes, "n-default", "google.com")
	if google.ServiceID != "google" {
		t.Fatalf("google.com = %+v", google)
	}
}

func TestSceneSelectorsInterruptConnectionsAndProxyDoesNot(t *testing.T) {
	st := storage.DefaultState()
	st.Nodes = []model.Node{
		{ID: "n-default", Name: "默认", Protocol: "trojan", Server: "default.example", Port: 443, Password: "x"},
		{ID: "n-ai", Name: "AI 专线", Protocol: "trojan", Server: "ai.example", Port: 443, Password: "x"},
	}
	st.SelectedNodeID = "n-default"
	st.Routing.ServiceRoutes = []model.ServiceRouteRule{
		{ServiceID: "chatgpt", NodeID: "n-ai", NodeName: "AI 专线", Enabled: true},
	}
	raw, err := CompileSingBox(st, st.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	sceneOK, proxyOK := false, false
	for _, ob := range cfg.Outbounds {
		if ob["tag"] == "scene-chatgpt" {
			sceneOK = ob["interrupt_exist_connections"] == true
		}
		if ob["tag"] == "proxy" {
			proxyOK = ob["interrupt_exist_connections"] == false
		}
	}
	if !sceneOK {
		t.Fatal("scene-chatgpt must interrupt existing connections")
	}
	if !proxyOK {
		t.Fatal("proxy selector must keep interrupt_exist_connections false")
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
