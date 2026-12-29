package helper

import (
	"encoding/json"
	"strings"
	"testing"

	"elevenbox/internal/config"
	"elevenbox/internal/model"
)

func TestProtocolEightRejectsUnknownFields(t *testing.T) {
	if ProtocolVersion != 8 {
		t.Fatalf("ProtocolVersion = %d, want 8", ProtocolVersion)
	}
	valid := []byte(`{"nodes":[{"id":"n1","protocol":"trojan","server":"example.org","port":443,"password":"x"}],"selected":"n1","routing":{"mode":"rule","customRules":[]},"settings":{"mixedPort":7890,"clashApiPort":9090,"tunEnabled":true,"proxyIPv6":false,"ipv6Mode":"proxy"},"secret":"` + strings.Repeat("s", 48) + `"}`)
	var decoded StartRequest
	if err := json.Unmarshal(valid, &decoded); err != nil {
		t.Fatalf("protocol 8 payload must decode: %v", err)
	}
	if decoded.Settings.IPv6Mode != model.IPv6ModeProxy {
		t.Fatalf("ipv6Mode=proxy must survive helper decode, got %q", decoded.Settings.IPv6Mode)
	}
	if decoded.Settings.ProxyIPv6 == nil || *decoded.Settings.ProxyIPv6 {
		t.Fatalf("legacy proxyIPv6=false must still decode, got %#v", decoded.Settings.ProxyIPv6)
	}
	unknown := []byte(`{"nodes":[{"id":"n1","protocol":"trojan","server":"example.org","port":443,"password":"x"}],"selected":"n1","routing":{"mode":"rule","customRules":[]},"settings":{"mixedPort":7890,"clashApiPort":9090,"tunEnabled":true,"ipv6Mode":"block","futureTunFlag":true},"secret":"` + strings.Repeat("s", 48) + `"}`)
	if err := json.Unmarshal(unknown, &decoded); err == nil {
		t.Fatal("unknown helper settings fields must still be rejected")
	}
}

func TestMissingIPv6ModeDefaultsBlockOnHelperCompile(t *testing.T) {
	req := StartRequest{
		Selected: "n1",
		Nodes:    []model.Node{{ID: "n1", Protocol: "trojan", Server: "example.org", Port: 443, Password: "x"}},
		Routing:  model.RoutingConfig{Mode: model.RoutingModeRule, CustomRules: []model.RoutingRule{}},
		Settings: model.AppSettings{MixedPort: 7890, ClashAPIPort: 9090, TunEnabled: true, ProxyIPv6: boolPtr(true)},
		Secret:   strings.Repeat("s", 48),
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var decoded StartRequest
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Settings.ResolvedIPv6Mode() != model.IPv6ModeBlock {
		t.Fatalf("missing ipv6Mode on helper request must default block, got %q", decoded.Settings.ResolvedIPv6Mode())
	}
	compiled, err := decoded.compile(config.RuleSetPaths{})
	if err != nil {
		t.Fatal(err)
	}
	text := string(compiled)
	if !strings.Contains(text, "fdfe:dcba:9876:") {
		t.Fatalf("helper compile must keep dual-stack TUN: %s", compiled)
	}
	if !strings.Contains(text, "rcode://success") {
		t.Fatal("default block helper compile must include rcode://success")
	}
	if strings.Contains(text, "predefined") {
		t.Fatal("helper compile must not emit predefined DNS action")
	}
	if !strings.Contains(text, `"strategy": "ipv4_only"`) {
		t.Fatal("default block helper compile must force ipv4_only")
	}
}

func boolPtr(v bool) *bool { return &v }
