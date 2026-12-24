package config

import (
	"encoding/json"
	"strings"
	"testing"

	"elevenbox/internal/model"
)

func TestCompileAppliesNodeOverridesEvenWithRawState(t *testing.T) {
	name := "preferred"
	server := "203.0.113.9"
	port := 8443
	sni := "preferred.example.com"
	state := model.AppState{
		Nodes: []model.Node{{
			ID: "n1", Name: "origin", Protocol: "trojan", Server: "198.51.100.7", Port: 443,
			Password: "secret", TLS: true, SNI: "origin.example.com", SubscriptionID: "sub-1",
		}},
		NodeOverrides: map[string]map[string]model.NodeOverride{
			"sub-1": {"n1": {Name: &name, Server: &server, Port: &port, SNI: &sni}},
		},
		Routing: model.RoutingConfig{Mode: model.RoutingModeRule, CustomRules: []model.RoutingRule{}},
		Settings: model.AppSettings{
			MixedPort: 7890, ClashAPIPort: 9090, TunEnabled: true, TunStack: "gvisor",
			Theme: "light", LogLevel: "info",
		},
	}
	raw, err := CompileSingBoxWithOptions(state, state.Nodes[0], CompileOptions{ClashAPISecret: strings.Repeat("x", 40)})
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"server": "203.0.113.9"`) || !strings.Contains(string(raw), `"server_port": 8443`) || !strings.Contains(string(raw), `"server_name": "preferred.example.com"`) {
		t.Fatalf("outbound not projected: %s", raw)
	}
	route, _ := json.Marshal(cfg["route"])
	if !strings.Contains(string(route), "203.0.113.9/32") || strings.Contains(string(route), "198.51.100.7/32") {
		t.Fatalf("TUN bypass not projected: %s", route)
	}
	if state.Nodes[0].Server != "198.51.100.7" || state.Nodes[0].Name != "origin" {
		t.Fatalf("compiler mutated source state: %+v", state.Nodes[0])
	}
}
