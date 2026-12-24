package helper

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"elevenbox/internal/config"
	"elevenbox/internal/model"
)

func sortedKeys(raw map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestStartRequestJSONKeysUnchangedWithNodeOverrides(t *testing.T) {
	customName, customServer, customSNI, customHost := "preferred", "preferred.example.com", "cdn.example.com", "edge.example.com"
	customPort := 8443
	state := model.AppState{
		Nodes: []model.Node{{
			ID: "n1", Name: "origin", Protocol: "trojan", Server: "origin.example.com",
			Port: 443, TLS: true, LatencyMs: 0, SpeedBps: 0, SubscriptionID: "sub-1",
			SNI: "sni.origin.example.com", Host: "ws.origin.example.com",
		}},
		NodeOverrides: map[string]map[string]model.NodeOverride{
			"sub-1": {"n1": {
				Name: &customName, Server: &customServer, Port: &customPort, SNI: &customSNI, Host: &customHost,
			}},
		},
		BaseValues: map[string]model.NodeBaseValues{
			"n1": {Name: "origin", Server: "origin.example.com", Port: 443},
		},
	}
	effective := state.EffectiveNodes()
	req := StartRequest{
		Nodes:    effective,
		Selected: "n1",
		Routing:  model.RoutingConfig{Mode: model.RoutingModeRule, CustomRules: []model.RoutingRule{}},
		Settings: model.AppSettings{
			MixedPort: 7890, ClashAPIPort: 9090, TunEnabled: true, TunStack: "gvisor",
			Theme: "dark", AccentColor: "glacier", ReducedMotion: "on",
		},
		Secret: strings.Repeat("s", 48),
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, forbidden := range []string{"nodeOverrides", "baseValues", "override", "accentColor", "reducedMotion"} {
		if bytes.Contains(raw, []byte(forbidden)) {
			t.Fatalf("forbidden field %q leaked across helper boundary: %s", forbidden, text)
		}
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	if got, want := sortedKeys(top), []string{"nodes", "routing", "secret", "selected", "settings"}; !equalStrings(got, want) {
		t.Fatalf("StartRequest top-level keys changed: got %v want %v", got, want)
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(top["settings"], &settings); err != nil {
		t.Fatal(err)
	}
	wantSettings := []string{
		"allowLan", "autoCheckUpdate", "autoConnectOnStart", "autoFailover", "autoHealthCheck",
		"autoRefreshSubs", "autoRollback", "autoSelectBest", "autoStart", "clashApiPort",
		"corePath", "logLevel", "minimizeToTray", "mixedPort", "systemProxy", "theme",
		"tunEnabled", "tunStack", "tunStrictRoute",
	}
	if got := sortedKeys(settings); !equalStrings(got, wantSettings) {
		t.Fatalf("StartRequest settings keys changed: got %v want %v", got, wantSettings)
	}
	var nodes []map[string]json.RawMessage
	if err := json.Unmarshal(top["nodes"], &nodes); err != nil || len(nodes) != 1 {
		t.Fatal(err, string(top["nodes"]))
	}
	wantNode := []string{"host", "id", "latencyMs", "name", "port", "protocol", "server", "sni", "speedBps", "subscriptionId", "tls"}
	if got := sortedKeys(nodes[0]); !equalStrings(got, wantNode) {
		t.Fatalf("StartRequest node keys changed: got %v want %v", got, wantNode)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var decoded StartRequest
	if err := dec.Decode(&decoded); err != nil {
		t.Fatalf("strict Helper decode failed: %v", err)
	}
	if len(decoded.Nodes) != 1 || decoded.Nodes[0].Server != "preferred.example.com" || decoded.Nodes[0].Port != 8443 || decoded.Nodes[0].SNI != "cdn.example.com" {
		t.Fatalf("effective node not carried through existing fields: %+v", decoded.Nodes)
	}
	compiled, err := decoded.compile(config.RuleSetPaths{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(compiled), `"server": "preferred.example.com"`) || !strings.Contains(string(compiled), `"server_name": "cdn.example.com"`) {
		t.Fatalf("compiled config missing effective node fields: %s", compiled)
	}
}
