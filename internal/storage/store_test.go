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
