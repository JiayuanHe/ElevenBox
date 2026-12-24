package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"elevenbox/internal/helper"
	"elevenbox/internal/model"
)

func TestDesktopContract(t *testing.T) {
	a := isolatedApp(t)
	st := a.GetState().Settings
	if st.AccentColor != "swiss" || st.ReducedMotion != "system" {
		t.Fatal("missing defaults")
	}
	st.Hotkeys = &model.HotkeySettings{CycleRoutingMode: "Ctrl+Shift+R"}
	st.AssociateClashScheme = true
	raw, err := json.Marshal(helper.StartRequest{Settings: st})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"hotkeys", "accentColor", "reducedMotion", "autoProbeExitInfo", "associateClashScheme"} {
		if bytes.Contains(raw, []byte(key)) {
			t.Fatal("UI setting crossed helper boundary", key)
		}
	}
	raw, _ = json.Marshal(a.GetSpeedTestState())
	var fields map[string]any
	json.Unmarshal(raw, &fields)
	if len(fields) != 6 {
		t.Fatal(string(raw))
	}
	for _, key := range []string{"taskId", "kind", "completed", "total", "running", "cancelled"} {
		if _, ok := fields[key]; !ok {
			t.Fatal(key)
		}
	}
}

func TestAccentColorNormalizationAndCompat(t *testing.T) {
	a := isolatedApp(t)
	cases := map[string]string{
		"swiss":   "swiss",
		"glacier": "glacier",
		"emerald": "emerald",
		"sky":     "glacier",
		"indigo":  "glacier",
		"amber":   "swiss",
		"rose":    "swiss",
		"unknown": "swiss",
	}
	for input, want := range cases {
		st := a.GetState().Settings
		st.AccentColor = input
		if err := a.UpdateSettings(st); err != nil {
			t.Fatalf("UpdateSettings(%q) failed: %v", input, err)
		}
		if got := a.GetState().Settings.AccentColor; got != want {
			t.Fatalf("UpdateSettings(%q): expected %q, got %q", input, want, got)
		}
	}
	// Verify legacy backup with "sky" restores cleanly as "glacier".
	b := backupFixture(t)
	if err := b.store.Update(func(s *model.AppState) {
		s.Settings.AccentColor = "sky"
	}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "legacy-sky"+backupSuffix)
	if !b.exportTo(path, BackupExportOptions{"full", false}).Success {
		t.Fatal("export legacy backup failed")
	}
	if !a.previewFile(path).Valid {
		t.Fatal("legacy sky backup should pass preview validation")
	}
	if res := a.RestoreBackup(path, "full"); !res.Success {
		t.Fatalf("restore legacy backup failed: %+v", res)
	}
	if got := a.GetState().Settings.AccentColor; got != "glacier" {
		t.Fatalf("expected restored sky -> glacier, got %q", got)
	}
}
func backupFixture(t *testing.T) *App {
	t.Helper()
	a := isolatedApp(t)
	err := a.store.Update(func(s *model.AppState) {
		s.Nodes = []model.Node{{ID: "n", Name: "PRIVATE", Protocol: "trojan", Server: "test.local", Port: 123, Password: "PRIVATE", UUID: "PRIVATE", Extra: map[string]string{"private_key": "PRIVATE"}}}
		s.SelectedNodeID = "n"
		s.Subscriptions = []model.Subscription{{ID: "s", URL: "https://sub.test?token=PRIVATE"}}
		s.Settings.CorePath = "C:/Users/PRIVATE/core.exe"
		s.Routing.CustomRules[0].ID = "PRIVATE"
		s.Routing.CustomRules[0].Note = "Authorization: PRIVATE"
		s.Routing.CustomRules[1].Value = "https://host.test/?token=PRIVATE"
	})
	if err != nil {
		t.Fatal(err)
	}
	a.store.RecordTrafficDelta(time.Now().Format(time.DateOnly), "s", "PRIVATE", 30, 50, []model.FlowDelta{{TrafficBytes: model.TrafficBytes{Upload: 10}, App: "PRIVATE", Route: "direct"}})
	return a
}
func TestExportBackupAndTemplate(t *testing.T) {
	a := backupFixture(t)
	for _, opt := range []BackupExportOptions{{"full", true}, {"full", false}, {"sanitized_template", true}} {
		path := filepath.Join(t.TempDir(), "test"+backupSuffix)
		result := a.exportTo(path, opt)
		if !result.Success {
			t.Fatal(result)
		}
		preview := a.previewFile(path)
		if !preview.Valid {
			t.Fatal(preview)
		}
		raw, _ := os.ReadFile(path)
		if opt.Mode == "full" {
			if !bytes.Contains(raw, []byte("PRIVATE")) || preview.NodeCount != 1 || preview.SubscriptionCount != 1 || (preview.TrafficDayCount == 1) != opt.IncludeTrafficHistory {
				t.Fatal(preview)
			}
		} else {
			for _, key := range []string{"PRIVATE", "uuid", "password", "token", "private_key", "Authorization", "nodes", "subscriptions", "corePath", "trafficHistory"} {
				if bytes.Contains(raw, []byte(key)) {
					t.Fatal(key)
				}
			}
			if !bytes.Contains(raw, []byte("openai.com")) || a.RestoreBackup(path, "full").Success {
				t.Fatal("template")
			}
			if !a.previewFile(path).Valid || !a.RestoreBackup(path, "rules_only").Success || len(a.GetState().Nodes) != 1 {
				t.Fatal("rules-only")
			}
		}
	}
}
func TestIndependentRestore(t *testing.T) {
	a := backupFixture(t)
	path := filepath.Join(t.TempDir(), "full"+backupSuffix)
	if !a.exportTo(path, BackupExportOptions{"full", true}).Success {
		t.Fatal("export")
	}
	if err := a.store.Update(func(s *model.AppState) {
		s.Settings.CorePath = "local"
		s.Settings.Theme = "dark"
		s.Nodes = nil
		s.SelectedNodeID = ""
	}); err != nil {
		t.Fatal(err)
	}
	original, _ := os.ReadFile(a.GetDataDirInfo().StateFilePath)
	if a.RestoreBackup(path, "full").Success {
		t.Fatal("missing preview accepted")
	}
	if !a.previewFile(path).Valid {
		t.Fatal("preview")
	}
	result := a.RestoreBackup(path, "full")
	prior, err := os.ReadFile(result.RollbackBackupPath)
	details, _ := a.GetTrafficBreakdown("7d", "all")
	if !result.Success || err != nil || !bytes.Equal(original, prior) || len(a.GetState().Nodes) != 1 || a.GetState().Settings.CorePath != "local" || details.DirectUpload != 10 || a.RestoreBackup(path, "full").Success {
		t.Fatal(result, err)
	}
}
func TestCorruptBackupAndPreviewSwap(t *testing.T) {
	a := backupFixture(t)
	path := filepath.Join(t.TempDir(), "bad"+backupSuffix)
	a.exportTo(path, BackupExportOptions{"full", true})
	original, _ := os.ReadFile(path)
	state, _ := a.store.Snapshot(true)
	for _, data := range []string{"{", string(original) + "{}", strings.Replace(string(original), `"schemaVersion":1`, `"schemaVersion":2`, 1), strings.Replace(string(original), `"mixedPort":7890`, `"mixedPort":0`, 1)} {
		os.WriteFile(path, []byte(data), 0600)
		if a.previewFile(path).Valid {
			t.Fatal("accepted corrupt file")
		}
	}
	os.WriteFile(path, original, 0600)
	if !a.previewFile(path).Valid {
		t.Fatal("preview")
	}
	os.WriteFile(path, append(original, ' '), 0600)
	if a.RestoreBackup(path, "full").Success {
		t.Fatal("file changed")
	}
	after, _ := a.store.Snapshot(true)
	if !bytes.Equal(state, after) {
		t.Fatal("mutated on invalid input")
	}
}

func TestProxyRanksBackupRoundTrip(t *testing.T) {
	a := backupFixture(t)
	today := time.Now().Format(time.DateOnly)
	a.store.RecordTrafficDelta(today, "s", "PRIVATE", 3, 0, []model.FlowDelta{{Route: "proxy", App: "proxy.exe", Domain: "proxy.test", TrafficBytes: model.TrafficBytes{Upload: 3}}})
	path := filepath.Join(t.TempDir(), "proxy"+backupSuffix)
	if !a.exportTo(path, BackupExportOptions{"full", true}).Success {
		t.Fatal("export")
	}
	b, _, err := readBackup(path)
	if err != nil {
		t.Fatal(err)
	}
	d := b.State.TrafficHistory[0].ByGroup["s"].Detail
	if d.ProxyRanks[0]["proxy.exe"].Upload != 3 || d.ProxyRanks[1]["proxy.test"].Upload != 3 || d.ProxyRankBytes != 3 {
		t.Fatal(d)
	}
	d.ProxyRankBytes = 4
	if validState(b.State) {
		t.Fatal("invalid coverage accepted")
	}
	d.ProxyRankBytes = 3
	d.ProxyRanks[1]["negative"] = model.TrafficBytes{Upload: -1}
	if validState(b.State) {
		t.Fatal("invalid proxy rank accepted")
	}
}
