package config

import (
	"elevenbox/internal/model"
	"elevenbox/internal/storage"
	"encoding/json"
	"testing"
)

func TestHotSwitchPriorities(t *testing.T) {
	for _, mode := range []model.RoutingMode{"rule", "global", "direct"} {
		st := storage.DefaultState()
		st.Routing.Mode = mode
		st.Routing.RuleFinalAction = "direct"
		st.Routing.CustomRules = []model.RoutingRule{{Enabled: true, Action: "direct", MatchType: "domain", Value: "example.org"}, {Enabled: true, Action: "block", MatchType: "domain", Value: "blocked.example.org"}}
		raw, err := CompileSingBox(st, model.Node{ID: "a", Protocol: "trojan", Server: "127.0.0.1", Port: 443, Password: "test"})
		if err != nil {
			t.Fatal(err)
		}
		type rules struct {
			Final string
			Rules []struct {
				ClashMode string `json:"clash_mode"`
				Domain    []string
				Action    string
			}
		}
		var c struct{ Route, DNS rules }
		if err = json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		if c.Route.Final != "direct" || c.DNS.Final != "dns-direct" {
			t.Fatal(mode, c.Route.Final, c.DNS.Final)
		}
		for _, r := range []rules{c.Route, c.DNS} {
			sequence := ""
			for _, rule := range r.Rules {
				if rule.ClashMode != "" {
					sequence += rule.ClashMode
				}
				if len(rule.Domain) > 0 && rule.Domain[0] == "example.org" {
					sequence += "custom"
				}
				if rule.Action == "reject" && len(rule.Domain) > 0 {
					sequence += "reject"
				}
			}
			want := "directcustomglobal"
			if r.Final == "direct" {
				want = "directcustomrejectglobalrule"
			}
			if sequence != want {
				t.Errorf("%s: got %s want %s", mode, sequence, want)
			}
		}
	}
}
