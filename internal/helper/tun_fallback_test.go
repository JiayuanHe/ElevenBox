package helper

import (
	"errors"
	"strings"
	"testing"

	"elevenbox/internal/config"
	"elevenbox/internal/model"
)

func TestHelperTUNIPv6FallbackRetriesIPv4(t *testing.T) {
	req := StartRequest{
		Selected: "n1",
		Nodes:    []model.Node{{ID: "n1", Protocol: "trojan", Server: "example.org", Port: 443, Password: "x"}},
		Routing:  model.RoutingConfig{Mode: model.RoutingModeRule, CustomRules: []model.RoutingRule{}},
		Settings: model.AppSettings{MixedPort: 7890, ClashAPIPort: 9090, TunEnabled: true},
		Secret:   strings.Repeat("s", 48),
	}
	var attempts []bool
	err := config.RetryTUNStart(func(forceIPv4Only bool) error {
		attempts = append(attempts, forceIPv4Only)
		raw, compileErr := req.compileMode(config.RuleSetPaths{}, forceIPv4Only)
		if compileErr != nil {
			return compileErr
		}
		if forceIPv4Only {
			if strings.Contains(string(raw), "fdfe:dcba:9876:") {
				t.Fatal("IPv4 fallback compile still contains TUN ULA")
			}
			return nil
		}
		if !strings.Contains(string(raw), "fdfe:dcba:9876:") {
			t.Fatal("first helper compile must keep dual-stack TUN")
		}
		return errors.New("start inbound/tun[tun-in]: configure tun interface: add route inet6 ::/0: operation not supported")
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(attempts) != 2 || attempts[0] || !attempts[1] {
		t.Fatalf("helper fallback attempts = %v", attempts)
	}
}
