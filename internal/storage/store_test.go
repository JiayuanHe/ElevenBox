package storage

import (
	"os"
	"path/filepath"
	"testing"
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
