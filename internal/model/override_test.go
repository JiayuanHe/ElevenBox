package model

import "testing"

func ptrStr(v string) *string { return &v }
func ptrInt(v int) *int       { return &v }

func TestApplyNodeOverridePreservesIDAndDoesNotMutateSource(t *testing.T) {
	src := []Node{{
		ID: "node-a", Name: "origin", Server: "origin.example.com", Port: 443,
		SNI: "sni.example.com", Host: "ws.example.com", TLS: true, Network: "ws",
	}}
	state := AppState{
		Nodes: src,
		NodeOverrides: map[string]map[string]NodeOverride{
			"sub-1": {
				"node-a": {
					Name: ptrStr(" override "), Server: ptrStr("preferred.example.com"),
					Port: ptrInt(8443), SNI: ptrStr(""), Host: ptrStr("edge.example.com"),
				},
			},
		},
	}
	for i := range src {
		src[i].SubscriptionID = "sub-1"
	}
	state.Nodes = src
	eff := state.EffectiveNodes()
	if len(eff) != 1 {
		t.Fatal(eff)
	}
	got := eff[0]
	if got.ID != "node-a" || got.Name != "override" || got.Server != "preferred.example.com" || got.Port != 8443 || got.SNI != "" || got.Host != "edge.example.com" {
		t.Fatalf("unexpected effective node: %+v", got)
	}
	if state.Nodes[0].Name != "origin" || state.Nodes[0].Server != "origin.example.com" || state.Nodes[0].Port != 443 || state.Nodes[0].SNI != "sni.example.com" || state.Nodes[0].Host != "ws.example.com" {
		t.Fatalf("source nodes mutated: %+v", state.Nodes[0])
	}
	base := state.NodeBaseValues()
	if base["node-a"].Name != "origin" || base["node-a"].Server != "origin.example.com" || base["node-a"].Port != 443 {
		t.Fatalf("unexpected base values: %+v", base)
	}
}

func TestNodeOverrideValidationAndNormalization(t *testing.T) {
	if _, err := ValidateNodeName("   "); err == nil {
		t.Fatal("empty name accepted")
	}
	if _, err := ValidateNodeServer("http://example.com"); err == nil {
		t.Fatal("scheme accepted")
	}
	if _, err := ValidateNodeServer("bad host"); err == nil {
		t.Fatal("space accepted")
	}
	if _, err := ValidateNodeServer("2001:db8::1"); err != nil {
		t.Fatal("ipv6 rejected", err)
	}
	if err := ValidateNodePort(0); err == nil {
		t.Fatal("port 0 accepted")
	}
	if err := ValidateNodePort(65536); err == nil {
		t.Fatal("port 65536 accepted")
	}
	if _, err := ValidateNodeHost("edge.example.com:8443"); err != nil {
		t.Fatal("host:port rejected", err)
	}
	if _, err := ValidateNodeHost("[2001:db8::1]:443"); err != nil {
		t.Fatal("ipv6 host rejected", err)
	}
	if _, err := ValidateNodeHost("bad host"); err == nil {
		t.Fatal("host with space accepted")
	}
	validSNI, err := ValidateNodeSNI("")
	if err != nil || validSNI != "" {
		t.Fatal("empty SNI should be explicit override")
	}
	raw := map[string]map[string]NodeOverride{
		"sub-1": {
			"n1": {Name: ptrStr("ok"), Server: ptrStr("bad host"), Port: ptrInt(0), SNI: ptrStr("sni.example.com")},
			"n2": {Host: ptrStr("")},
			"n3": {},
		},
		"sub-empty": {},
	}
	clean := NormalizeNodeOverrides(raw)
	if clean == nil || len(clean) != 1 || len(clean["sub-1"]) != 2 {
		t.Fatalf("unexpected normalized overrides: %+v", clean)
	}
	if clean["sub-1"]["n1"].Name == nil || *clean["sub-1"]["n1"].Name != "ok" || clean["sub-1"]["n1"].Server != nil || clean["sub-1"]["n1"].Port != nil || clean["sub-1"]["n1"].SNI == nil {
		t.Fatalf("n1 cleanup wrong: %+v", clean["sub-1"]["n1"])
	}
	if clean["sub-1"]["n2"].Host == nil || *clean["sub-1"]["n2"].Host != "" {
		t.Fatalf("explicit empty host should survive: %+v", clean["sub-1"]["n2"])
	}
	if _, ok := clean["sub-1"]["n3"]; ok {
		t.Fatal("empty override should be dropped")
	}
}
