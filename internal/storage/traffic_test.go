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
	for _, m := range rankMaps(d) {
		if len(m) != 51 || m[other].Upload != 120 {
			t.Fatal(len(m), m[other])
		}
	}
	b, err := s.Breakdown("7d", "all", now)
	if err != nil || !b.HasBreakdown || !b.IsApproximate || b.ProxyUpload != 2145 || b.UnattributedUpload != 65 || b.UnattributedDownload != 17 || b.DirectDownload != 5 {
		t.Fatal(b, err)
	}
	for _, items := range [][]TrafficRankItem{b.TopApps, b.TopDomains, b.TopNodes, b.ProxyTopApps, b.ProxyTopDomains} {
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

func TestProxyRanksIndependentAndHistoricalCoverage(t *testing.T) {
	s := &Store{filePath: filepath.Join(t.TempDir(), "state.json"), state: DefaultState(), lastTrafficFlush: time.Now()}
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.Local)
	flow := func(route, key string, n int64) model.FlowDelta {
		return model.FlowDelta{Route: route, App: key, Domain: key + ".test", TrafficBytes: model.TrafficBytes{Upload: n}}
	}
	s.RecordTrafficDelta("2026-01-01", "old", "old", 40, 0)
	s.RecordTrafficDelta("2026-01-01", "a", "a", 7, 0, []model.FlowDelta{flow("proxy", "legacy", 7)})
	// Simulate 0.5.2 with known routes and only all-traffic ranks.
	d := s.state.TrafficHistory[0].ByGroup["a"].Detail
	d.ProxyRankBytes = 0
	d.ProxyRanks = [2]map[string]model.TrafficBytes{}
	s.RecordTrafficDelta("2026-01-01", "a", "a", 2, 0, []model.FlowDelta{flow("proxy", "p", 2)})
	var flows []model.FlowDelta
	for i := 0; i < 51; i++ {
		flows = append(flows, flow("direct", fmt.Sprint(i), 100))
	}
	flows = append(flows, flow("", "unknown", 20), flow("proxy", "p", 1))
	s.RecordTrafficDelta("2026-01-02", "b", "b", 5121, 5, flows)
	s.Flush()
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	days := s.GetState().TrafficHistory
	if days[0].DetailBytes != 9 || days[0].Proxy.Upload != 9 || days[0].ByGroup["old"].Proxy != nil || days[1].ByGroup["b"].Proxy.Upload != 1 || days[1].DetailBytes != 5126 {
		t.Fatal(days)
	}
	all, _ := s.Breakdown("7d", "all", now)
	if !all.ProxyRanksIncomplete || all.ProxyUpload != 10 || all.DirectUpload != 5100 || all.UnattributedUpload != 20 || all.UnattributedDownload != 5 || len(all.ProxyTopApps) != 1 || all.ProxyTopApps[0].Total != 3 || all.ProxyTopDomains[0].Key != "p.test" {
		t.Fatal(all)
	}
	b, _ := s.Breakdown("this_month", "b", now)
	if b.ProxyRanksIncomplete || b.ProxyTopApps[0].Total != 1 || b.ProxyTopDomains[0].Total != 1 || len(b.TopApps) != 10 || b.TopApps[9].Key != other {
		t.Fatal(b)
	}
	old, _ := s.Breakdown("7d", "old", now)
	if !old.ProxyRanksIncomplete || old.ProxyTopApps == nil || len(old.ProxyTopApps) != 0 || old.ProxyTopDomains == nil {
		t.Fatal(old)
	}
}
