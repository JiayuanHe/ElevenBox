package helper

import (
	"encoding/json"
	"strings"
	"testing"

	"elevenbox/internal/config"
	"elevenbox/internal/model"
)

func TestProtocolSevenRejectsUnknownFields(t *testing.T) {
	if ProtocolVersion != 7 {
		t.Fatalf("ProtocolVersion = %d, want 7", ProtocolVersion)
	}
	valid := []byte(`{"nodes":[{"id":"n1","protocol":"trojan","server":"example.org","port":443,"password":"x"}],"selected":"n1","routing":{"mode":"rule","customRules":[]},"settings":{"mixedPort":7890,"clashApiPort":9090,"tunEnabled":true,"proxyIPv6":false},"secret":"` + strings.Repeat("s", 48) + `"}`)
	var decoded StartRequest
	if err := json.Unmarshal(valid, &decoded); err != nil {
		t.Fatalf("protocol 7 payload must decode: %v", err)
	}
	if decoded.Settings.ProxyIPv6 == nil || *decoded.Settings.ProxyIPv6 {
		t.Fatalf("proxyIPv6=false must survive helper decode, got %#v", decoded.Settings.ProxyIPv6)
	}
	unknown := []byte(`{"nodes":[{"id":"n1","protocol":"trojan","server":"example.org","port":443,"password":"x"}],"selected":"n1","routing":{"mode":"rule","customRules":[]},"settings":{"mixedPort":7890,"clashApiPort":9090,"tunEnabled":true,"proxyIPv6":true,"futureTunFlag":true},"secret":"` + strings.Repeat("s", 48) + `"}`)
	if err := json.Unmarshal(unknown, &decoded); err == nil {
		t.Fatal("unknown helper settings fields must still be rejected")
	}
}

func TestMissingProxyIPv6DefaultsTrueOnHelperCompile(t *testing.T) {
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
	var decoded StartRequest
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Settings.ProxyIPv6Enabled() {
		t.Fatal("missing proxyIPv6 on helper request must default true")
	}
	compiled, err := decoded.compile(config.RuleSetPaths{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(compiled), "fdfe:dcba:9876:") {
		t.Fatalf("helper compile must keep dual-stack TUN: %s", compiled)
	}
	if strings.Contains(string(compiled), `"strategy": "ipv4_only"`) {
		t.Fatal("default proxy IPv6 must not force ipv4_only")
	}
}
