package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"elevenbox/internal/model"
)

func TestNodeOverrideProjectionIsolationAndPersistence(t *testing.T) {
	dir := t.TempDir()
	s := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filepath.Join(dir, "state.json"),
		state:         DefaultState(),
	}
	srv := "origin.example.com"
	port := 443
	name := "origin"
	if err := s.Update(func(st *model.AppState) {
		st.Nodes = []model.Node{{ID: "n1", Name: name, Protocol: "trojan", Server: srv, Port: port, SubscriptionID: "sub-1", TLS: true, SNI: "sni.origin.example.com", Host: "ws.origin.example.com"}}
		st.NodeOverrides = map[string]map[string]model.NodeOverride{
			"sub-1": {"n1": {Name: ptr("custom"), Server: ptr("preferred.example.com"), Port: ptrInt(8443), SNI: ptr("cdn.example.com"), Host: ptr("edge.example.com")}},
		}
	}); err != nil {
		t.Fatal(err)
	}

	effective := s.GetState()
	if effective.Nodes[0].Name != "custom" || effective.Nodes[0].Server != "preferred.example.com" || effective.Nodes[0].Port != 8443 || effective.Nodes[0].SNI != "cdn.example.com" || effective.Nodes[0].Host != "edge.example.com" {
		t.Fatalf("unexpected effective node: %+v", effective.Nodes[0])
	}
	if effective.BaseValues != nil {
		t.Fatal("Store.GetState must not populate transient BaseValues")
	}
	base := s.BaseValues()["n1"]
	if base.Name != "origin" || base.Server != "origin.example.com" || base.Port != 443 || base.SNI != "sni.origin.example.com" || base.Host != "ws.origin.example.com" {
		t.Fatalf("unexpected base values: %+v", base)
	}

	// Mutating the returned overrides/effective copy must not affect persisted raw state.
	*effective.NodeOverrides["sub-1"]["n1"].Server = "mutated.example.com"
	effective.Nodes[0].Server = "mutated.example.com"
	effective = s.GetState()
	if effective.Nodes[0].Server != "preferred.example.com" || *effective.NodeOverrides["sub-1"]["n1"].Server != "preferred.example.com" {
		t.Fatalf("GetState did not isolate overrides: %+v", effective)
	}

	raw, err := s.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	var persisted model.AppState
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Nodes[0].Name != "origin" || persisted.Nodes[0].Server != "origin.example.com" || persisted.Nodes[0].Port != 443 || persisted.Nodes[0].SNI != "sni.origin.example.com" || persisted.Nodes[0].Host != "ws.origin.example.com" {
		t.Fatalf("persisted raw node polluted: %+v", persisted.Nodes[0])
	}
	if persisted.BaseValues != nil {
		t.Fatal("BaseValues leaked into snapshot")
	}
	if persisted.NodeOverrides["sub-1"]["n1"].Server == nil || *persisted.NodeOverrides["sub-1"]["n1"].Server != "preferred.example.com" {
		t.Fatalf("override not persisted: %+v", persisted.NodeOverrides)
	}

	reloaded := &Store{defaultDir: dir, bootstrapPath: filepath.Join(dir, "bootstrap.json"), baseDir: dir, filePath: filepath.Join(dir, "state.json"), state: DefaultState()}
	if err := reloaded.load(); err != nil {
		t.Fatal(err)
	}
	if got := reloaded.GetState(); got.Nodes[0].Server != "preferred.example.com" || got.Nodes[0].Name != "custom" {
		t.Fatalf("override lost on reload: %+v", got.Nodes[0])
	}
}

func TestLegacyStateWithoutOverridesLoads(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "state.json")
	legacy := `{"selectedNodeId":"n1","nodes":[{"id":"n1","name":"legacy","protocol":"ss","server":"legacy.example.com","port":443,"tls":false,"latencyMs":0,"speedBps":0}],"subscriptions":[],"routing":{"mode":"rule","bypassLan":true,"bypassCn":true,"blockAds":true,"customRules":[]},"settings":{"mixedPort":7890,"clashApiPort":9090,"theme":"light"},"trafficHistory":[]}`
	if err := os.WriteFile(file, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Store{defaultDir: dir, bootstrapPath: filepath.Join(dir, "bootstrap.json"), baseDir: dir, filePath: file, state: DefaultState()}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	st := s.GetState()
	if st.Nodes[0].Server != "legacy.example.com" || st.NodeOverrides != nil {
		t.Fatalf("legacy load failed: %+v", st)
	}
}

func ptr(v string) *string { return &v }
func ptrInt(v int) *int    { return &v }
