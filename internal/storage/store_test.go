package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"elevenbox/internal/model"
)

func TestTrafficStatsAndSwitchDataDir(t *testing.T) {
	defaultDir := filepath.Join(t.TempDir(), "default")
	customDir := filepath.Join(t.TempDir(), "custom")
	_ = os.MkdirAll(defaultDir, 0o755)

	s := &Store{
		defaultDir:    defaultDir,
		bootstrapPath: filepath.Join(defaultDir, "bootstrap.json"),
		baseDir:       defaultDir,
		filePath:      filepath.Join(defaultDir, "state.json"),
		state:         DefaultState(),
	}

	s.RecordTrafficDelta("2026-12-05", "sub-1", "新加坡", 1024, 4096)
	s.RecordTrafficDelta("2026-12-05", "sub-2", "宝可梦", 2048, 8192)
	s.Flush()

	st := s.GetState()
	if len(st.TrafficHistory) != 1 {
		t.Fatalf("expected 1 daily record, got %d", len(st.TrafficHistory))
	}
	rec := st.TrafficHistory[0]
	if rec.Upload != 3072 || rec.Download != 12288 {
		t.Fatalf("unexpected totals: up=%d down=%d", rec.Upload, rec.Download)
	}
	if rec.ByGroup["sub-1"].Download != 4096 || rec.ByGroup["sub-2"].GroupName != "宝可梦" {
		t.Fatalf("unexpected group buckets: %+v", rec.ByGroup)
	}

	// Switch to customDir with migration
	res, err := s.SwitchDataDir(customDir, true)
	if err != nil {
		t.Fatalf("SwitchDataDir failed: %v", err)
	}
	if !res.Success || !res.Migrated {
		t.Fatalf("unexpected switch result: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(customDir, "state.json")); err != nil {
		t.Fatalf("migrated state.json missing: %v", err)
	}
	if info := s.GetDataDirInfo(); !info.IsCustom || info.CurrentDir != customDir {
		t.Fatalf("unexpected DataDirInfo: %+v", info)
	}
}

func TestTrafficLongRetentionAndGroupNameSync(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	_ = os.MkdirAll(dir, 0o755)

	s := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filepath.Join(dir, "state.json"),
		state:         DefaultState(),
	}

	// Simulate 400 days of traffic (> 1 full year, previously truncated at 30 days)
	start := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 400; i++ {
		d := start.AddDate(0, 0, i).Format("2006-01-02")
		s.RecordTrafficDelta(d, "sub-alpha", "旧名字", 100, 500)
	}
	s.Flush()

	if got := len(s.GetState().TrafficHistory); got != 400 {
		t.Fatalf("expected 400 daily records retained locally, got %d", got)
	}

	// Save subscription with renamed group name and verify reload syncs traffic history buckets
	if err := s.Update(func(st *model.AppState) {
		st.Subscriptions = []model.Subscription{{ID: "sub-alpha", Name: "新分组名"}}
		st.Nodes = []model.Node{{ID: "n1", Name: "Node 1", SubscriptionID: "sub-alpha", GroupName: "旧名字"}}
	}); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	reloaded := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filepath.Join(dir, "state.json"),
		state:         DefaultState(),
	}
	if err := reloaded.load(); err != nil {
		t.Fatalf("reload failed: %v", err)
	}

	st := reloaded.GetState()
	if st.Nodes[0].GroupName != "新分组名" {
		t.Fatalf("expected node GroupName synced to 新分组名, got %q", st.Nodes[0].GroupName)
	}
	for i, rec := range st.TrafficHistory {
		if b := rec.ByGroup["sub-alpha"]; b.GroupName != "新分组名" {
			t.Fatalf("record %d (%s) expected GroupName 新分组名, got %q", i, fmt.Sprint(rec.Date), b.GroupName)
		}
	}
}

func TestResetGroupTraffic(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reset-group")
	_ = os.MkdirAll(dir, 0o755)

	s := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filepath.Join(dir, "state.json"),
		state:         DefaultState(),
	}

	// Day 1 has only sub-1; Day 2 has both sub-1 and sub-2
	s.RecordTrafficDelta("2026-12-06", "sub-1", "日本", 100, 500)
	s.RecordTrafficDelta("2026-12-07", "sub-1", "日本", 200, 800)
	s.RecordTrafficDelta("2026-12-07", "sub-2", "新加坡", 300, 900)
	s.Flush()

	if err := s.ResetGroupTraffic("sub-1"); err != nil {
		t.Fatalf("ResetGroupTraffic failed: %v", err)
	}

	st := s.GetState()
	if len(st.TrafficHistory) != 1 {
		t.Fatalf("expected Day 1 pruned and 1 day remaining, got %d", len(st.TrafficHistory))
	}
	rec := st.TrafficHistory[0]
	if rec.Date != "2026-12-07" || rec.Upload != 300 || rec.Download != 900 {
		t.Fatalf("unexpected remaining record after group reset: %+v", rec)
	}
	if _, exists := rec.ByGroup["sub-1"]; exists {
		t.Fatalf("expected sub-1 to be removed from ByGroup")
	}
	if rec.ByGroup["sub-2"].Download != 900 {
		t.Fatalf("expected sub-2 traffic preserved, got %+v", rec.ByGroup["sub-2"])
	}
}

func TestAccentColorLegacyMigration(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"", "swiss"},
		{"swiss", "swiss"},
		{"glacier", "glacier"},
		{"emerald", "emerald"},
		{"sky", "glacier"},
		{"indigo", "glacier"},
		{"amber", "swiss"},
		{"rose", "swiss"},
		{"neon-purple", "swiss"},
	}
	for _, tc := range cases {
		dir := filepath.Join(t.TempDir(), "accent-"+tc.raw)
		_ = os.MkdirAll(dir, 0o755)
		filePath := filepath.Join(dir, "state.json")
		rawJSON := fmt.Sprintf(`{"settings":{"accentColor":%q,"theme":"light","mixedPort":7890,"clashApiPort":9090}}`, tc.raw)
		if err := os.WriteFile(filePath, []byte(rawJSON), 0o644); err != nil {
			t.Fatal(err)
		}
		s := &Store{
			defaultDir:    dir,
			bootstrapPath: filepath.Join(dir, "bootstrap.json"),
			baseDir:       dir,
			filePath:      filePath,
			state:         DefaultState(),
		}
		if err := s.load(); err != nil {
			t.Fatalf("load(%q) failed: %v", tc.raw, err)
		}
		if got := s.GetState().Settings.AccentColor; got != tc.want {
			t.Fatalf("accent %q: expected %q, got %q", tc.raw, tc.want, got)
		}
	}
}

func TestSaveMaintainsBackupAndDoesNotOverwriteWithCorrupt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "backup")
	_ = os.MkdirAll(dir, 0o755)
	filePath := filepath.Join(dir, "state.json")

	s := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}

	if err := s.Update(func(st *model.AppState) {
		st.Nodes = []model.Node{{ID: "n1", Name: "Node V1", Protocol: "trojan", Server: "v1.example.com", Port: 443}}
	}); err != nil {
		t.Fatalf("first update failed: %v", err)
	}
	if err := s.Update(func(st *model.AppState) {
		st.Nodes = []model.Node{{ID: "n2", Name: "Node V2", Protocol: "trojan", Server: "v2.example.com", Port: 443}}
	}); err != nil {
		t.Fatalf("second update failed: %v", err)
	}

	bakRaw, err := os.ReadFile(filePath + ".bak")
	if err != nil {
		t.Fatalf("expected state.json.bak to exist after second save: %v", err)
	}
	bakState, err := parseState(bakRaw)
	if err != nil {
		t.Fatalf("expected valid backup json: %v", err)
	}
	if len(bakState.Nodes) != 1 || bakState.Nodes[0].ID != "n1" {
		t.Fatalf("expected backup to hold previous state n1, got %+v", bakState.Nodes)
	}

	// Simulate primary file becoming zero-filled before another save; backup must stay intact.
	if err := os.WriteFile(filePath, make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(st *model.AppState) {
		st.Nodes = []model.Node{{ID: "n3", Name: "Node V3", Protocol: "trojan", Server: "v3.example.com", Port: 443}}
	}); err != nil {
		t.Fatalf("third update failed: %v", err)
	}
	bakRawAfter, err := os.ReadFile(filePath + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	bakStateAfter, err := parseState(bakRawAfter)
	if err != nil || len(bakStateAfter.Nodes) != 1 || bakStateAfter.Nodes[0].ID != "n1" {
		t.Fatalf("corrupt primary must not overwrite good backup; err=%v nodes=%+v", err, bakStateAfter.Nodes)
	}
}

func TestLoadRecoversFromNullFilledStateUsingBackup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "recover-bak")
	_ = os.MkdirAll(dir, 0o755)
	filePath := filepath.Join(dir, "state.json")

	s := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := s.Update(func(st *model.AppState) {
		st.SelectedNodeID = "n-good"
		st.Nodes = []model.Node{{ID: "n-good", Name: "Saved Node", Protocol: "vless", Server: "good.example.com", Port: 443}}
	}); err != nil {
		t.Fatal(err)
	}
	// Second save rotates state into state.json.bak
	if err := s.Update(func(st *model.AppState) {
		st.Settings.MixedPort = 7891
	}); err != nil {
		t.Fatal(err)
	}

	// Overwrite primary state.json with 114KB of null bytes (exact power-loss symptom)
	if err := os.WriteFile(filePath, make([]byte, 114468), 0o644); err != nil {
		t.Fatal(err)
	}

	reloaded := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := reloaded.load(); err != nil {
		t.Fatalf("load should recover automatically instead of failing: %v", err)
	}
	if got := reloaded.GetState(); len(got.Nodes) != 1 || got.Nodes[0].ID != "n-good" {
		t.Fatalf("expected recovered node n-good, got %+v", got.Nodes)
	}
	if reloaded.RecoveryNotice() == "" {
		t.Fatal("expected RecoveryNotice to be populated")
	}
	// Primary state.json should now be valid JSON again, and a corrupt-* quarantine file should exist.
	if raw, err := os.ReadFile(filePath); err != nil {
		t.Fatal(err)
	} else if _, err := parseState(raw); err != nil {
		t.Fatalf("expected rewritten state.json to be valid: %v", err)
	}
	matches, _ := filepath.Glob(filePath + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("expected 1 quarantined corrupt file, got %v", matches)
	}
}

func TestLoadQuarantinesCorruptStateAndFallsBackToDefaultWithoutBackup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "recover-default")
	_ = os.MkdirAll(dir, 0o755)
	filePath := filepath.Join(dir, "state.json")

	if err := os.WriteFile(filePath, make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}

	reloaded := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := reloaded.load(); err != nil {
		t.Fatalf("load should fall back to defaults instead of failing: %v", err)
	}
	if reloaded.GetState().Settings.MixedPort != 7890 {
		t.Fatalf("expected default MixedPort 7890, got %d", reloaded.GetState().Settings.MixedPort)
	}
	if reloaded.RecoveryNotice() == "" {
		t.Fatal("expected RecoveryNotice when resetting corrupt state")
	}
	matches, _ := filepath.Glob(filePath + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("expected 1 quarantined corrupt file, got %v", matches)
	}
}

func TestLoadRecoversFromPreRestoreBackupWhenPrimaryAndBakCorrupt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "recover-prerestore")
	_ = os.MkdirAll(dir, 0o755)
	filePath := filepath.Join(dir, "state.json")

	validPre := `{"selectedNodeId":"n-pre","nodes":[{"id":"n-pre","name":"PreRestore","protocol":"trojan","server":"pre.example.com","port":443,"tls":true}],"subscriptions":[],"routing":{"mode":"rule","bypassLan":true,"bypassCn":true,"blockAds":true,"customRules":[]},"settings":{"mixedPort":7890,"clashApiPort":9090,"theme":"light"},"trafficHistory":[]}`
	if err := os.WriteFile(filePath, []byte("{truncated"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath+".bak", make([]byte, 64), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath+".pre-restore.bak", []byte(validPre), 0o644); err != nil {
		t.Fatal(err)
	}

	reloaded := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := reloaded.load(); err != nil {
		t.Fatalf("expected recovery from pre-restore.bak: %v", err)
	}
	if got := reloaded.GetState(); len(got.Nodes) != 1 || got.Nodes[0].ID != "n-pre" {
		t.Fatalf("expected n-pre from pre-restore.bak, got %+v", got.Nodes)
	}
}

func TestLoadRecoversFromBackupWhenPrimaryMissing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "recover-missing")
	_ = os.MkdirAll(dir, 0o755)
	filePath := filepath.Join(dir, "state.json")

	validBak := `{"selectedNodeId":"n-bak","nodes":[{"id":"n-bak","name":"FromBak","protocol":"vless","server":"bak.example.com","port":443,"tls":true}],"subscriptions":[],"routing":{"mode":"rule","bypassLan":true,"bypassCn":true,"blockAds":true,"customRules":[]},"settings":{"mixedPort":7890,"clashApiPort":9090,"theme":"light"},"trafficHistory":[]}`
	if err := os.WriteFile(filePath+".bak", []byte(validBak), 0o644); err != nil {
		t.Fatal(err)
	}

	reloaded := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := reloaded.load(); err != nil {
		t.Fatalf("expected recovery from state.json.bak when primary missing: %v", err)
	}
	if got := reloaded.GetState(); len(got.Nodes) != 1 || got.Nodes[0].ID != "n-bak" {
		t.Fatalf("expected n-bak from backup, got %+v", got.Nodes)
	}
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("expected primary state.json to be restored on disk: %v", err)
	}
}

func TestLegacySingleFileMigrationToHotColdSplit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "legacy-migrate")
	_ = os.MkdirAll(dir, 0o755)
	filePath := filepath.Join(dir, "state.json")
	trafficPath := filepath.Join(dir, "traffic.json")

	// Simulate an existing v0.5.10 user with subscriptions, nodes, custom rules, AND embedded trafficHistory in state.json
	legacy := `{
  "selectedNodeId": "n1",
  "nodes": [
    {"id": "n1", "name": "HK-01", "protocol": "trojan", "server": "hk.example.com", "port": 443, "tls": true, "subscriptionId": "sub-1", "groupName": "OldName"}
  ],
  "subscriptions": [
    {"id": "sub-1", "name": "宝可梦", "url": "https://sub.example.com/1", "nodeCount": 1}
  ],
  "routing": {
    "mode": "rule",
    "bypassLan": true,
    "bypassCn": true,
    "blockAds": true,
    "customRules": [{"id": "r1", "enabled": true, "matchType": "domain_suffix", "value": "xlczg.com", "action": "direct"}]
  },
  "settings": {"mixedPort": 7890, "clashApiPort": 9090, "theme": "light"},
  "trafficHistory": [
    {
      "date": "2026-12-25",
      "upload": 1000,
      "download": 5000,
      "byGroup": {
        "sub-1": {
          "groupName": "OldName",
          "upload": 1000,
          "download": 5000,
          "detail": {
            "proxy": {"upload": 800, "download": 4200},
            "direct": {"upload": 200, "download": 800}
          }
        }
      }
    }
  ]
}`
	if err := os.WriteFile(filePath, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	s := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := s.load(); err != nil {
		t.Fatalf("legacy load & migration failed: %v", err)
	}
	if s.RecoveryNotice() != "" {
		t.Fatalf("normal upgrade migration should not emit corruption notice, got: %q", s.RecoveryNotice())
	}

	st := s.GetState()
	if len(st.Subscriptions) != 1 || st.Subscriptions[0].Name != "宝可梦" {
		t.Fatalf("subscriptions lost during migration: %+v", st.Subscriptions)
	}
	if len(st.Nodes) != 1 || st.Nodes[0].GroupName != "宝可梦" {
		t.Fatalf("nodes lost or groupName not backfilled: %+v", st.Nodes)
	}
	if len(st.TrafficHistory) != 1 || st.TrafficHistory[0].Download != 5000 || st.TrafficHistory[0].ByGroup["sub-1"].GroupName != "宝可梦" {
		t.Fatalf("traffic history not preserved during migration: %+v", st.TrafficHistory)
	}

	// Verify traffic.json and traffic.json.bak were created with full migrated history
	if _, err := os.Stat(trafficPath); err != nil {
		t.Fatalf("expected traffic.json to be created during migration: %v", err)
	}
	if _, err := os.Stat(trafficPath + ".bak"); err != nil {
		t.Fatalf("expected traffic.json.bak to be created during migration: %v", err)
	}

	// Verify state.json on disk is now slimmed (trafficHistory empty) while keeping config intact
	slimRaw, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	var diskState model.AppState
	if err := json.Unmarshal(slimRaw, &diskState); err != nil {
		t.Fatal(err)
	}
	if len(diskState.TrafficHistory) != 0 {
		t.Fatalf("expected state.json trafficHistory to be stripped after migration, got %d days", len(diskState.TrafficHistory))
	}
	if len(diskState.Subscriptions) != 1 || len(diskState.Nodes) != 1 {
		t.Fatalf("config damaged in slimmed state.json: %+v", diskState)
	}

	// Reload a second time to verify steady-state split loading preserves everything including Detail breakdown
	reloaded := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := reloaded.load(); err != nil {
		t.Fatalf("second reload failed: %v", err)
	}
	bd, err := reloaded.Breakdown("this_month", "all", time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
	if err != nil || bd.ProxyDownload != 4200 || bd.DirectDownload != 800 {
		t.Fatalf("expected Detail breakdown preserved after migration reload, got err=%v bd=%+v", err, bd)
	}
}

func TestTrafficFlushDoesNotTouchStateJson(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "hot-cold-isolation")
	_ = os.MkdirAll(dir, 0o755)
	filePath := filepath.Join(dir, "state.json")

	s := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := s.Update(func(st *model.AppState) {
		st.Subscriptions = []model.Subscription{{ID: "sub-1", Name: "Airport", URL: "https://a.example/sub"}}
		st.Nodes = []model.Node{{ID: "n1", Name: "Node1", Protocol: "vless", Server: "a.example", Port: 443, SubscriptionID: "sub-1"}}
	}); err != nil {
		t.Fatal(err)
	}

	beforeBytes, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-5 * time.Minute)
	if err := os.Chtimes(filePath, past, past); err != nil {
		t.Fatal(err)
	}
	beforeInfo, err := os.Stat(filePath)
	if err != nil {
		t.Fatal(err)
	}

	// Perform traffic writes, flushes, group reset, and full traffic reset
	s.RecordTrafficDelta("2026-12-28", "sub-1", "Airport", 2048, 8192)
	s.Flush()
	s.RecordTrafficDelta("2026-12-28", "sub-2", "Backup", 512, 1024)
	s.Flush()
	if err := s.ResetGroupTraffic("sub-2"); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetTrafficHistory(); err != nil {
		t.Fatal(err)
	}

	afterInfo, err := os.Stat(filePath)
	if err != nil {
		t.Fatal(err)
	}
	afterBytes, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if !afterInfo.ModTime().Equal(beforeInfo.ModTime()) || !bytes.Equal(beforeBytes, afterBytes) {
		t.Fatalf("traffic operations must never touch state.json (before mtime=%v, after mtime=%v)", beforeInfo.ModTime(), afterInfo.ModTime())
	}
	if _, err := os.Stat(filepath.Join(dir, "traffic.json")); err != nil {
		t.Fatalf("expected traffic.json to exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "traffic.json.bak")); err != nil {
		t.Fatalf("expected traffic.json.bak to exist after multiple traffic flushes: %v", err)
	}
}

func TestCorruptTrafficFileDoesNotAffectCoreConfig(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "corrupt-traffic")
	_ = os.MkdirAll(dir, 0o755)
	filePath := filepath.Join(dir, "state.json")
	trafficPath := filepath.Join(dir, "traffic.json")

	s := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := s.Update(func(st *model.AppState) {
		st.Subscriptions = []model.Subscription{{ID: "sub-1", Name: "CoreSub", URL: "https://core.example/sub"}}
		st.Nodes = []model.Node{{ID: "n1", Name: "CoreNode", Protocol: "trojan", Server: "core.example", Port: 443, SubscriptionID: "sub-1"}}
	}); err != nil {
		t.Fatal(err)
	}
	s.RecordTrafficDelta("2026-12-27", "sub-1", "CoreSub", 111, 222)
	s.Flush()
	s.RecordTrafficDelta("2026-12-28", "sub-1", "CoreSub", 333, 444)
	s.Flush()

	// Zero-fill traffic.json (simulate sudden power loss during a 15-second traffic flush)
	if err := os.WriteFile(trafficPath, make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}

	reloaded := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := reloaded.load(); err != nil {
		t.Fatalf("load should recover corrupt traffic.json cleanly: %v", err)
	}
	st := reloaded.GetState()
	if len(st.Subscriptions) != 1 || st.Subscriptions[0].Name != "CoreSub" || len(st.Nodes) != 1 {
		t.Fatalf("core config must remain 100%% intact when traffic.json corrupts: %+v", st)
	}
	if len(st.TrafficHistory) != 1 || st.TrafficHistory[0].Date != "2026-12-27" {
		t.Fatalf("expected traffic.json to recover from traffic.json.bak (2026-12-27), got %+v", st.TrafficHistory)
	}
	if reloaded.RecoveryNotice() == "" {
		t.Fatal("expected RecoveryNotice for corrupt traffic.json")
	}
	if stateCorrupt, _ := filepath.Glob(filePath + ".corrupt-*"); len(stateCorrupt) != 0 {
		t.Fatalf("state.json must not be quarantined when only traffic.json is corrupt: %v", stateCorrupt)
	}
	if trafficCorrupt, _ := filepath.Glob(trafficPath + ".corrupt-*"); len(trafficCorrupt) != 1 {
		t.Fatalf("expected 1 quarantined traffic.json.corrupt-*, got %v", trafficCorrupt)
	}
}

func TestStaggeredConfigBackupRecoveryPreservesTraffic(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "staggered-config-bak")
	_ = os.MkdirAll(dir, 0o755)
	filePath := filepath.Join(dir, "state.json")

	s := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := s.Update(func(st *model.AppState) {
		st.Nodes = []model.Node{{ID: "n-staggered", Name: "StaggeredNode", Protocol: "vless", Server: "s.example", Port: 443}}
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(st *model.AppState) {
		st.Settings.MixedPort = 7895
	}); err != nil {
		t.Fatal(err)
	}
	s.RecordTrafficDelta("2026-12-28", "ungrouped", "未分组节点", 500, 1500)
	s.Flush()

	// Corrupt BOTH state.json AND state.json.bak; staggered state.json.config.bak and traffic.json remain valid.
	if err := os.WriteFile(filePath, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath+".bak", make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}

	reloaded := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := reloaded.load(); err != nil {
		t.Fatalf("expected recovery from staggered state.json.config.bak: %v", err)
	}
	st := reloaded.GetState()
	if len(st.Nodes) != 1 || st.Nodes[0].ID != "n-staggered" {
		t.Fatalf("expected n-staggered recovered from state.json.config.bak, got %+v", st.Nodes)
	}
	if len(st.TrafficHistory) != 1 || st.TrafficHistory[0].Download != 1500 {
		t.Fatalf("expected independent traffic.json preserved during config recovery, got %+v", st.TrafficHistory)
	}
}

func TestLegacyStateWithoutServiceRoutesLoadsEmpty(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "state.json")
	legacy := `{
  "selectedNodeId": "n1",
  "nodes": [{"id":"n1","name":"旧节点","protocol":"trojan","server":"old.example","port":443,"password":"x","tls":true,"latencyMs":0,"speedBps":0}],
  "subscriptions": [],
  "routing": {"mode":"rule","bypassLan":true,"bypassCn":true,"blockAds":true,"customRules":[]},
  "settings": {"mixedPort":7890,"clashApiPort":9090,"systemProxy":true,"tunEnabled":false,"tunStack":"gvisor","tunStrictRoute":false,"autoHealthCheck":true,"autoRollback":true,"autoFailover":true,"autoSelectBest":true,"minimizeToTray":true,"autoStart":false,"autoConnectOnStart":false,"autoCheckUpdate":true,"autoRefreshSubs":true,"allowLan":false,"corePath":"","theme":"light","logLevel":"info"},
  "trafficHistory": []
}`
	if err := os.WriteFile(filePath, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Store{
		defaultDir:    dir,
		bootstrapPath: filepath.Join(dir, "bootstrap.json"),
		baseDir:       dir,
		filePath:      filePath,
		state:         DefaultState(),
	}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	st := s.GetState()
	if st.Routing.ServiceRoutes == nil {
		t.Fatal("GetState must return a non-nil serviceRoutes slice")
	}
	if len(st.Routing.ServiceRoutes) != 0 {
		t.Fatalf("legacy state should load empty serviceRoutes, got %+v", st.Routing.ServiceRoutes)
	}
	st.Routing.ServiceRoutes = append(st.Routing.ServiceRoutes, model.ServiceRouteRule{ServiceID: "chatgpt", Enabled: true})
	again := s.GetState()
	if len(again.Routing.ServiceRoutes) != 0 {
		t.Fatal("GetState must deep-copy serviceRoutes")
	}
}
