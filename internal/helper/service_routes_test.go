package helper

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"elevenbox/internal/config"
	"elevenbox/internal/model"
)

func TestProtocolVersionIsEight(t *testing.T) {
	if ProtocolVersion != 8 {
		t.Fatalf("ProtocolVersion = %d, want 8", ProtocolVersion)
	}
}

func TestStartRequestRejectsUnknownFields(t *testing.T) {
	valid := []byte(`{"nodes":[{"id":"n1","protocol":"trojan","server":"example.org","port":443,"password":"x"}],"selected":"n1","routing":{"mode":"rule","customRules":[]},"settings":{"mixedPort":7890,"clashApiPort":9090,"tunEnabled":true},"secret":"` + strings.Repeat("s", 48) + `"}`)
	var decoded StartRequest
	if err := json.Unmarshal(valid, &decoded); err != nil {
		t.Fatalf("valid protocol 8 payload must decode: %v", err)
	}
	raw := []byte(`{"nodes":[{"id":"n1","protocol":"trojan","server":"example.org","port":443,"password":"x"}],"selected":"n1","routing":{"mode":"rule","customRules":[]},"settings":{"mixedPort":7890,"clashApiPort":9090,"tunEnabled":true},"secret":"` + strings.Repeat("s", 48) + `","extra":true}`)
	if err := json.Unmarshal(raw, &decoded); err == nil {
		t.Fatal("unknown fields must still be rejected")
	}
}

func TestStartRequestOmitsEmptyServiceRoutes(t *testing.T) {
	req := StartRequest{
		Selected: "n1",
		Nodes:    []model.Node{{ID: "n1", Protocol: "trojan", Server: "example.org", Port: 443, Password: "x"}},
		Routing:  model.RoutingConfig{Mode: model.RoutingModeRule, CustomRules: []model.RoutingRule{}},
		Settings: model.AppSettings{MixedPort: 7890, ClashAPIPort: 9090, TunEnabled: true},
		Secret:   strings.Repeat("s", 48),
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("serviceRoutes")) {
		t.Fatalf("empty serviceRoutes must be omitted: %s", raw)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var decoded StartRequest
	if err := dec.Decode(&decoded); err != nil {
		t.Fatalf("strict decode of unconfigured routing failed: %v", err)
	}
}

func TestStartRequestDecodesConfiguredServiceRoutes(t *testing.T) {
	req := StartRequest{
		Selected: "n1",
		Nodes:    []model.Node{{ID: "n1", Name: "AI", Protocol: "trojan", Server: "example.org", Port: 443, Password: "x"}},
		Routing: model.RoutingConfig{
			Mode:        model.RoutingModeRule,
			CustomRules: []model.RoutingRule{},
			ServiceRoutes: []model.ServiceRouteRule{{
				ServiceID: "chatgpt", NodeID: "n1", NodeName: "AI", Enabled: true,
			}},
		},
		Settings: model.AppSettings{MixedPort: 7890, ClashAPIPort: 9090, TunEnabled: true},
		Secret:   strings.Repeat("s", 48),
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"serviceRoutes"`)) {
		t.Fatalf("configured serviceRoutes missing: %s", raw)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var decoded StartRequest
	if err := dec.Decode(&decoded); err != nil {
		t.Fatalf("new helper must decode serviceRoutes: %v", err)
	}
	if len(decoded.Routing.ServiceRoutes) != 1 || decoded.Routing.ServiceRoutes[0].ServiceID != "chatgpt" {
		t.Fatalf("decoded routes = %+v", decoded.Routing.ServiceRoutes)
	}
	if _, err := decoded.compile(config.RuleSetPaths{}); err != nil {
		t.Fatalf("helper compile with service routes failed: %v", err)
	}
}
