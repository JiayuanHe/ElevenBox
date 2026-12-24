package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"elevenbox/internal/model"
)

func overridePatch(t *testing.T, raw string) NodeOverridePatch {
	t.Helper()
	var patch NodeOverridePatch
	if err := json.Unmarshal([]byte(raw), &patch); err != nil {
		t.Fatalf("invalid test patch %s: %v", raw, err)
	}
	return patch
}

func rawPersistedState(t *testing.T, a *App) model.AppState {
	t.Helper()
	raw, err := a.store.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	var st model.AppState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func seedOverrideApp(t *testing.T) *App {
	t.Helper()
	a := isolatedApp(t)
	if err := a.store.Update(func(s *model.AppState) {
		s.Nodes = []model.Node{{
			ID: "n1", Name: "Origin Node", Protocol: "trojan", Server: "origin.example.com",
			Port: 443, TLS: true, SNI: "sni.origin.example.com", Host: "ws.origin.example.com",
			SubscriptionID: "sub-1", GroupName: "group-1", LatencyMs: 12, SpeedBps: 1000,
		}}
		s.Subscriptions = []model.Subscription{{ID: "sub-1", Name: "group-1", URL: "https://sub.test/1"}}
		s.SelectedNodeID = "n1"
	}); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestUpdateNodeOverrideCRUDAndProjectionIsolation(t *testing.T) {
	a := seedOverrideApp(t)
	beforeRaw := rawPersistedState(t, a)

	res, err := a.UpdateNodeOverride("n1", overridePatch(t, `{
		"name": "  Custom Node  ",
		"server": " preferred.example.com ",
		"port": 8443,
		"sni": "cdn.example.com",
		"host": "edge.example.com"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || !res.HasOverride || res.Reconnected || res.Node.ID != "n1" || res.Node.Name != "Custom Node" ||
		res.Node.Server != "preferred.example.com" || res.Node.Port != 8443 ||
		res.Node.SNI != "cdn.example.com" || res.Node.Host != "edge.example.com" {
		t.Fatalf("unexpected result: %+v", res)
	}

	state := a.GetState()
	got := state.Nodes[0]
	if got.ID != "n1" || got.Name != "Custom Node" || got.Server != "preferred.example.com" || got.Port != 8443 || got.SNI != "cdn.example.com" || got.Host != "edge.example.com" {
		t.Fatalf("effective state wrong: %+v", got)
	}
	if base := state.BaseValues["n1"]; base.Name != "Origin Node" || base.Server != "origin.example.com" || base.Port != 443 || base.SNI != "sni.origin.example.com" || base.Host != "ws.origin.example.com" {
		t.Fatalf("base values wrong: %+v", base)
	}
	if state.NodeOverrides["sub-1"]["n1"].Server == nil || *state.NodeOverrides["sub-1"]["n1"].Server != "preferred.example.com" {
		t.Fatalf("override map wrong: %+v", state.NodeOverrides)
	}
	raw := rawPersistedState(t, a)
	if raw.Nodes[0].Name != beforeRaw.Nodes[0].Name || raw.Nodes[0].Server != beforeRaw.Nodes[0].Server ||
		raw.Nodes[0].Port != beforeRaw.Nodes[0].Port || raw.Nodes[0].SNI != beforeRaw.Nodes[0].SNI ||
		raw.Nodes[0].Host != beforeRaw.Nodes[0].Host {
		t.Fatalf("persisted raw node polluted: %+v", raw.Nodes[0])
	}
	if raw.BaseValues != nil {
		t.Fatal("transient BaseValues persisted")
	}

	// Partial clear: null clears one field, omitted fields stay; explicit empty SNI stays overridden.
	res, err = a.UpdateNodeOverride("n1", overridePatch(t, `{"name": null, "sni": "", "host": null}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Node.Name != "Origin Node" || res.Node.SNI != "" || res.Node.Host != "ws.origin.example.com" || res.Node.Server != "preferred.example.com" || res.Node.Port != 8443 {
		t.Fatalf("partial clear wrong: %+v", res.Node)
	}
	ov := a.GetState().NodeOverrides["sub-1"]["n1"]
	if ov.Name != nil || ov.SNI == nil || *ov.SNI != "" || ov.Host != nil || ov.Server == nil || ov.Port == nil {
		t.Fatalf("partial override map wrong: %+v", ov)
	}

	// Clearing the remaining fields removes the now-empty override entry and outer scope.
	res, err = a.UpdateNodeOverride("n1", overridePatch(t, `{"server": null, "port": null, "sni": null}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Node.Server != "origin.example.com" || res.Node.Port != 443 || res.Node.SNI != "sni.origin.example.com" || res.Node.Name != "Origin Node" || res.Node.Host != "ws.origin.example.com" {
		t.Fatalf("full clear wrong: %+v", res.Node)
	}
	if res.HasOverride {
		t.Fatal("full clear should report hasOverride=false")
	}
	if a.GetState().NodeOverrides != nil {
		t.Fatalf("empty override entry not cleaned: %+v", a.GetState().NodeOverrides)
	}
	if rawPersistedState(t, a).Nodes[0].Server != "origin.example.com" {
		t.Fatal("raw node altered by override lifecycle")
	}

	// Validation errors must not mutate state.
	rawBeforeInvalid, _ := a.store.Snapshot(false)
	for _, bad := range []string{
		`{"server": ""}`, `{"server": "http://example.com"}`, `{"server": "bad host"}`,
		`{"port": 0}`, `{"port": 70000}`,
		`{"name": "   "}`, `{"sni": "bad host"}`, `{"host": "bad host"}`,
	} {
		if _, err := a.UpdateNodeOverride("n1", overridePatch(t, bad)); err == nil {
			t.Fatalf("invalid patch accepted: %s", bad)
		}
	}
	for _, badJSON := range []string{`{"port":"443"}`, `{"unknown":"x"}`} {
		var patch NodeOverridePatch
		if err := json.Unmarshal([]byte(badJSON), &patch); err == nil {
			t.Fatalf("malformed patch accepted: %s", badJSON)
		}
	}
	rawAfterInvalid, _ := a.store.Snapshot(false)
	if string(rawBeforeInvalid) != string(rawAfterInvalid) {
		t.Fatal("invalid patch mutated persisted state")
	}
	if _, err := a.UpdateNodeOverride("missing", overridePatch(t, `{"name":"x"}`)); err == nil {
		t.Fatal("missing node accepted")
	}

	// Direct Go patch literals work for non-null fields too.
	srv := "direct.example.com"
	if res, err := a.UpdateNodeOverride("n1", NodeOverridePatch{Server: &srv}); err != nil || res.Node.Server != "direct.example.com" {
		t.Fatal(res, err)
	}

	if nodeConnectionChanged(model.Node{Name: "a", Server: "s1", Port: 1, SNI: "x", Host: "h"}, model.Node{Name: "b", Server: "s1", Port: 1, SNI: "x", Host: "h"}) {
		t.Fatal("name-only change treated as connection change")
	}
	if !nodeConnectionChanged(model.Node{Server: "s1", Port: 1, SNI: "x", Host: "h"}, model.Node{Server: "s2", Port: 1, SNI: "x", Host: "h"}) {
		t.Fatal("server change not detected")
	}
}

func TestResetNodeOverrideRestoresSource(t *testing.T) {
	a := seedOverrideApp(t)
	if _, err := a.UpdateNodeOverride("n1", overridePatch(t, `{"name":"edited","server":"preferred.example.com","port":8443,"sni":"","host":"edge.example.com"}`)); err != nil {
		t.Fatal(err)
	}
	res, err := a.ResetNodeOverride("n1")
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.HasOverride || res.Reconnected || res.Node.Name != "Origin Node" || res.Node.Server != "origin.example.com" || res.Node.Port != 443 || res.Node.SNI != "sni.origin.example.com" || res.Node.Host != "ws.origin.example.com" {
		t.Fatalf("reset result wrong: %+v", res)
	}
	if a.GetState().NodeOverrides != nil {
		t.Fatalf("override map not cleared: %+v", a.GetState().NodeOverrides)
	}
	if raw := rawPersistedState(t, a); raw.Nodes[0].Server != "origin.example.com" || raw.Nodes[0].Name != "Origin Node" || raw.Nodes[0].Port != 443 {
		t.Fatalf("raw node changed after reset: %+v", raw.Nodes[0])
	}
	// Idempotent reset.
	if res, err := a.ResetNodeOverride("n1"); err != nil || !res.OK || res.Node.Server != "origin.example.com" {
		t.Fatal(res, err)
	}
	if _, err := a.ResetNodeOverride("missing"); err == nil {
		t.Fatal("missing reset accepted")
	}
}

func TestSpeedAndAutoSelectWritebackDoNotPolluteRawNodes(t *testing.T) {
	a := seedOverrideApp(t)
	if _, err := a.UpdateNodeOverride("n1", overridePatch(t, `{"server":"preferred.example.com","port":8443}`)); err != nil {
		t.Fatal(err)
	}

	// Auto-select writeback helper merges metrics only.
	raw := rawPersistedState(t, a)
	effective := raw.EffectiveNodes()
	effective[0].LatencyMs = 33
	effective[0].SpeedBps = 9999
	applySelectedBestNode(&raw, effective, "n1")
	if raw.Nodes[0].Server != "origin.example.com" || raw.Nodes[0].Port != 443 || raw.Nodes[0].LatencyMs != 33 || raw.Nodes[0].SpeedBps != 9999 || raw.SelectedNodeID != "n1" {
		t.Fatalf("auto-select helper polluted raw nodes: %+v", raw.Nodes[0])
	}
	// Single-node test writeback helper merges metrics only.
	applyTestedNodeMetrics(&raw, "n1", model.Node{ID: "n1", Server: "preferred.example.com", Port: 8443, LatencyMs: 44, SpeedBps: 7777})
	if raw.Nodes[0].Server != "origin.example.com" || raw.Nodes[0].Port != 443 || raw.Nodes[0].LatencyMs != 44 || raw.Nodes[0].SpeedBps != 7777 {
		t.Fatalf("single test helper polluted raw nodes: %+v", raw.Nodes[0])
	}

	// Batch speedtest writeback uses effective server/port for matching but only writes metrics back.
	exe, _ := os.Executable()
	if err := a.store.Update(func(s *model.AppState) { s.Settings.CorePath = exe }); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := a.runBatchWith("all", "latency", false, func(ctx context.Context, _, _ string, nodes []model.Node, _ bool, emit func(model.Node)) error {
			if len(nodes) != 1 || nodes[0].Server != "preferred.example.com" || nodes[0].Port != 8443 {
				t.Errorf("speedtest did not receive effective node: %+v", nodes)
			}
			nodes[0].LatencyMs = 55
			emit(nodes[0])
			return nil
		})
		done <- err
	}()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	rawAfter := rawPersistedState(t, a)
	if rawAfter.Nodes[0].Server != "origin.example.com" || rawAfter.Nodes[0].Port != 443 {
		t.Fatalf("speedtest writeback polluted raw node: %+v", rawAfter.Nodes[0])
	}
	if rawAfter.Nodes[0].LatencyMs != 55 {
		t.Fatalf("speedtest metrics not written back: %+v", rawAfter.Nodes[0])
	}
}

func TestExportPreviewUsesEffectiveServerForTunBypass(t *testing.T) {
	a := isolatedApp(t)
	if err := a.store.Update(func(s *model.AppState) {
		s.Nodes = []model.Node{{
			ID: "tun-node", Name: "Tun Node", Protocol: "trojan", Server: "198.51.100.7",
			Port: 443, Password: "secret", TLS: true, SNI: "old.example.com",
			SubscriptionID: "sub-1", GroupName: "g1",
		}}
		s.Subscriptions = []model.Subscription{{ID: "sub-1", Name: "g1"}}
		s.SelectedNodeID = "tun-node"
		s.Settings.TunEnabled = true
		s.Settings.TunStack = "gvisor"
		s.Routing.Mode = model.RoutingModeRule
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.UpdateNodeOverride("tun-node", overridePatch(t, `{"server":"203.0.113.9","port":8443,"sni":"preferred.example.com"}`)); err != nil {
		t.Fatal(err)
	}
	preview, err := a.ExportSingBoxPreview()
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(preview), &cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview, `"server": "203.0.113.9"`) || !strings.Contains(preview, `"server_port": 8443`) ||
		!strings.Contains(preview, `"server_name": "preferred.example.com"`) {
		t.Fatalf("outbound did not use effective fields: %s", preview)
	}
	routeJSON, _ := json.Marshal(cfg["route"])
	if !strings.Contains(string(routeJSON), "203.0.113.9/32") {
		t.Fatalf("TUN bypass route missing effective server: %s", routeJSON)
	}
	if strings.Contains(string(routeJSON), "198.51.100.7/32") {
		t.Fatalf("TUN bypass route still references raw server: %s", routeJSON)
	}
	// Raw persisted node must still hold source values.
	if raw := rawPersistedState(t, a); raw.Nodes[0].Server != "198.51.100.7" || raw.Nodes[0].Port != 443 || raw.Nodes[0].SNI != "old.example.com" {
		t.Fatalf("preview polluted raw node: %+v", raw.Nodes[0])
	}
}

func TestRefreshSubscriptionPreservesOverridesAndCountsOrphans(t *testing.T) {
	body := "vless://11111111-1111-1111-1111-111111111111@192.0.2.10:443?security=tls&sni=sni.example.com&type=ws&host=host.example.com&path=%2Fws#NodeA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, body)
	}))
	defer srv.Close()

	a := isolatedApp(t)
	if count, err := a.ImportContent("remote", srv.URL); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	st := a.GetState()
	if len(st.Nodes) != 1 || len(st.Subscriptions) != 1 {
		t.Fatalf("import state wrong: %+v", st)
	}
	nodeID := st.Nodes[0].ID
	subID := st.Subscriptions[0].ID
	if _, err := a.UpdateNodeOverride(nodeID, overridePatch(t, `{"name":"My Custom","server":"preferred.example.com","port":8443}`)); err != nil {
		t.Fatal(err)
	}
	rawBefore := rawPersistedState(t, a).Nodes[0]

	res, err := a.RefreshSubscriptionDetailed(subID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 1 || res.UnmatchedOverrideCount != 0 {
		t.Fatalf("refresh result wrong: %+v", res)
	}
	eff := a.GetState().Nodes[0]
	if eff.ID != nodeID || eff.Name != "My Custom" || eff.Server != "preferred.example.com" || eff.Port != 8443 {
		t.Fatalf("override not replayed on refresh: %+v", eff)
	}
	if raw := rawPersistedState(t, a).Nodes[0]; raw.Name != rawBefore.Name || raw.Server != rawBefore.Server || raw.Port != rawBefore.Port {
		t.Fatalf("refresh polluted raw node: %+v", raw)
	}
	if count, err := a.RefreshSubscription(subID); err != nil || count != 1 {
		t.Fatal(count, err)
	}

	// Upstream renames the node => new base ID; override retained as orphan and reported.
	body = "vless://11111111-1111-1111-1111-111111111111@192.0.2.10:443?security=tls&sni=sni.example.com&type=ws&host=host.example.com&path=%2Fws#NodeB"
	res, err = a.RefreshSubscriptionDetailed(subID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 1 || res.UnmatchedOverrideCount != 1 {
		t.Fatalf("expected one orphan override: %+v", res)
	}
	st = a.GetState()
	if len(st.Nodes) != 1 || st.Nodes[0].ID == nodeID || st.Nodes[0].Name != "NodeB" || st.Nodes[0].Server != "192.0.2.10" || st.Nodes[0].Port != 443 {
		t.Fatalf("new upstream node wrong: %+v", st.Nodes)
	}
	if st.NodeOverrides == nil || st.NodeOverrides[subID][nodeID].Name == nil {
		t.Fatalf("orphan override was silently dropped: %+v", st.NodeOverrides)
	}

	// DeleteSubscription cleans up the whole override scope.
	if err := a.DeleteSubscription(subID); err != nil {
		t.Fatal(err)
	}
	if a.GetState().NodeOverrides != nil {
		t.Fatalf("subscription override not cleaned: %+v", a.GetState().NodeOverrides)
	}
}

func TestDeleteNodeCleansOverride(t *testing.T) {
	a := seedOverrideApp(t)
	if _, err := a.UpdateNodeOverride("n1", overridePatch(t, `{"name":"edited"}`)); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteNode("n1"); err != nil {
		t.Fatal(err)
	}
	st := a.GetState()
	if len(st.Nodes) != 0 || st.NodeOverrides != nil {
		t.Fatalf("delete did not clean node override: %+v", st)
	}
}

func TestBackupRestoreCompatibilityWithNodeOverrides(t *testing.T) {
	a := seedOverrideApp(t)
	if _, err := a.UpdateNodeOverride("n1", overridePatch(t, `{"name":"custom","server":"preferred.example.com","port":8443,"sni":"","host":"edge.example.com"}`)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "override"+backupSuffix)
	if res := a.exportTo(path, BackupExportOptions{"full", true}); !res.Success {
		t.Fatal(res)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"nodeOverrides"`) || strings.Contains(string(raw), `"baseValues"`) {
		t.Fatalf("backup serialization unexpected: %s", raw)
	}
	if preview := a.previewFile(path); !preview.Valid {
		t.Fatal(preview)
	}
	// Mutate live state, then restore full backup and verify override + raw source both restored.
	if err := a.store.Update(func(s *model.AppState) {
		s.NodeOverrides = nil
		s.Nodes[0].Name = "changed"
	}); err != nil {
		t.Fatal(err)
	}
	if res := a.RestoreBackup(path, "full"); !res.Success {
		t.Fatal(res)
	}
	st := a.GetState()
	if st.Nodes[0].Name != "custom" || st.Nodes[0].Server != "preferred.example.com" || st.Nodes[0].Port != 8443 || st.Nodes[0].SNI != "" || st.Nodes[0].Host != "edge.example.com" {
		t.Fatalf("restore effective node wrong: %+v", st.Nodes[0])
	}
	if base := st.BaseValues["n1"]; base.Name != "Origin Node" || base.Server != "origin.example.com" {
		t.Fatalf("restore raw source wrong: %+v", base)
	}
	persisted := rawPersistedState(t, a)
	if persisted.BaseValues != nil || persisted.Nodes[0].Name != "Origin Node" || persisted.Nodes[0].Server != "origin.example.com" {
		t.Fatalf("restore polluted raw state: %+v", persisted)
	}

	// Legacy backup without nodeOverrides restores cleanly.
	legacy := backupFixture(t)
	legacyPath := filepath.Join(t.TempDir(), "legacy"+backupSuffix)
	if res := legacy.exportTo(legacyPath, BackupExportOptions{"full", false}); !res.Success {
		t.Fatal(res)
	}
	if preview := a.previewFile(legacyPath); !preview.Valid {
		t.Fatal(preview)
	}
	if res := a.RestoreBackup(legacyPath, "full"); !res.Success {
		t.Fatal(res)
	}
	if a.GetState().NodeOverrides != nil {
		t.Fatal("legacy backup should restore empty overrides")
	}

	// Sanitized template never carries override data.
	tpl := filepath.Join(t.TempDir(), "template"+backupSuffix)
	seed := seedOverrideApp(t)
	if _, err := seed.UpdateNodeOverride("n1", overridePatch(t, `{"name":"custom","server":"preferred.example.com"}`)); err != nil {
		t.Fatal(err)
	}
	if res := seed.exportTo(tpl, BackupExportOptions{"sanitized_template", true}); !res.Success {
		t.Fatal(res)
	}
	tplRaw, _ := os.ReadFile(tpl)
	for _, forbidden := range []string{"nodeOverrides", "baseValues", "preferred.example.com", "PRIVATE"} {
		if strings.Contains(string(tplRaw), forbidden) {
			t.Fatalf("sanitized template leaked %q: %s", forbidden, tplRaw)
		}
	}

	// Backup validation rejects invalid override values.
	st = seedOverrideApp(t).GetState()
	st.BaseValues = nil
	port := 0
	st.NodeOverrides = map[string]map[string]model.NodeOverride{"sub-1": {"n1": {Port: &port}}}
	if validState(st) {
		t.Fatal("invalid override port accepted by validState")
	}
}
