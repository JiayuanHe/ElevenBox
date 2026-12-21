package storage

import (
	"elevenbox/internal/model"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestDailyTopAndMixedHistory(t *testing.T) {
	s := &Store{filePath: filepath.Join(t.TempDir(), "state.json"), state: DefaultState(), lastTrafficFlush: time.Now()}
	now := time.Date(2026, 1, 3, 12, 0, 0, 0, time.Local)
	s.RecordTrafficDelta("2025-12-31", "old", "legacy", 100, 0)
	legacy, err := s.Breakdown("last_month", "", now)
	if err != nil || legacy.HasBreakdown || !legacy.IsApproximate || legacy.TopApps == nil {
		t.Fatal(legacy, err)
	}
	var flows []model.FlowDelta
	for i := 1; i <= 65; i++ {
		key := fmt.Sprint(i)
		flows = append(flows, model.FlowDelta{TrafficBytes: model.TrafficBytes{Upload: int64(i)}, App: key, Domain: key + ".test", Node: key, Route: "proxy"})
	}
	s.RecordTrafficDelta("2026-01-01", "a", "first", 2200, 17, flows)
	s.RecordTrafficDelta("2026-01-01", "b", "second", 10, 5, []model.FlowDelta{{TrafficBytes: model.TrafficBytes{Download: 7}, Route: "direct"}})
	s.Flush()
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	d := s.state.TrafficHistory[1].ByGroup["a"].Detail
	for _, m := range d.Ranks {
		if len(m) != 51 || m[other].Upload != 120 {
			t.Fatal(len(m), m[other])
		}
	}
	b, err := s.Breakdown("7d", "all", now)
	if err != nil || !b.HasBreakdown || !b.IsApproximate || b.ProxyUpload != 2145 || b.UnattributedUpload != 65 || b.UnattributedDownload != 17 || b.DirectDownload != 5 {
		t.Fatal(b, err)
	}
	for _, items := range [][]TrafficRankItem{b.TopApps, b.TopDomains, b.TopNodes} {
		if len(items) != 10 || items[9].Key != other || items[0].Total != 65 {
			t.Fatal(items)
		}
		var total int64
		for _, i := range items {
			total += i.Total
		}
		if total != 2145 {
			t.Fatal(total)
		}
	}
	one, _ := s.Breakdown("this_year", "b", now)
	if one.ProxyUpload != 0 || one.DirectDownload != 5 || one.UnattributedUpload != 10 {
		t.Fatal(one)
	}
	if _, err := s.Breakdown("all", "", now); err == nil {
		t.Fatal("invalid range")
	}
}
func TestTrafficRangeBoundaries(t *testing.T) {
	now := time.Date(2026, 1, 3, 12, 0, 0, 0, time.Local)
	for key, want := range map[string]string{"7d": "2025-12-28", "this_year": "2026-01-01", "this_month": "2026-01-01", "last_month": "2025-12-01", "this_quarter": "2026-01-01", "last_quarter": "2025-10-01"} {
		start, _, err := trafficRange(key, now)
		if err != nil || start != want {
			t.Fatal(key, start)
		}
	}
}
