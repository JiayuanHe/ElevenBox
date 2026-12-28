package storage

import (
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
