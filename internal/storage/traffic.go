package storage

import (
	"elevenbox/internal/model"
	"errors"
	"sort"
	"time"
)

const other = "__other__"

type TrafficRankItem struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	model.TrafficBytes
	Total int64 `json:"total"`
}
type TrafficBreakdown struct {
	ProxyTopApps         []TrafficRankItem `json:"proxyTopApps"`
	ProxyTopDomains      []TrafficRankItem `json:"proxyTopDomains"`
	ProxyRanksIncomplete bool              `json:"proxyRanksIncomplete"`
	RangeKey             string            `json:"rangeKey"`
	GroupID              string            `json:"groupId"`
	HasBreakdown         bool              `json:"hasBreakdown"`
	IsApproximate        bool              `json:"isApproximate"`
	ProxyUpload          int64             `json:"proxyUpload"`
	ProxyDownload        int64             `json:"proxyDownload"`
	DirectUpload         int64             `json:"directUpload"`
	DirectDownload       int64             `json:"directDownload"`
	UnattributedUpload   int64             `json:"unattributedUpload"`
	UnattributedDownload int64             `json:"unattributedDownload"`
	TopApps              []TrafficRankItem `json:"topApps"`
	TopDomains           []TrafficRankItem `json:"topDomains"`
	TopNodes             []TrafficRankItem `json:"topNodes"`
}

func add(a, b model.TrafficBytes) model.TrafficBytes {
	return model.TrafficBytes{Upload: a.Upload + b.Upload, Download: a.Download + b.Download}
}

// Active connections may disappear or be observed slightly before the core's
// counters. Bound each direction independently and leave the remainder unknown.
func recordDetail(bucket *model.GroupTrafficBucket, flows []model.FlowDelta, up, down int64) {
	if bucket.Detail == nil {
		bucket.Detail = &model.TrafficDetail{}
	}
	d := bucket.Detail
	for _, f := range flows {
		b := model.TrafficBytes{Upload: min(up, max(0, f.Upload)), Download: min(down, max(0, f.Download))}
		if b.Upload+b.Download == 0 {
			continue
		}
		up -= b.Upload
		down -= b.Download
		switch f.Route {
		case "direct":
			d.Direct = add(d.Direct, b)
		case "proxy":
			d.Proxy = add(d.Proxy, b)
			d.ProxyRankBytes += b.Upload + b.Download
		default:
			d.Unknown = add(d.Unknown, b)
		}
		for i, k := range []string{f.App, f.Domain, f.Node} {
			if k == "" || len(k) > 255 || (i == 2 && f.Route != "proxy") {
				continue
			}
			if d.Ranks[i] == nil {
				d.Ranks[i] = make(map[string]model.TrafficBytes)
			}
			d.Ranks[i][k] = add(d.Ranks[i][k], b)
			if i < 2 && f.Route == "proxy" {
				if d.ProxyRanks[i] == nil {
					d.ProxyRanks[i] = make(map[string]model.TrafficBytes)
				}
				d.ProxyRanks[i][k] = add(d.ProxyRanks[i][k], b)
			}
		}
	}
	d.Unknown = add(d.Unknown, model.TrafficBytes{Upload: up, Download: down})
}

// Keep independent daily caps so direct traffic cannot evict a proxy leader.
func rankMaps(d *model.TrafficDetail) [5]map[string]model.TrafficBytes {
	return [5]map[string]model.TrafficBytes{d.Ranks[0], d.Ranks[1], d.Ranks[2], d.ProxyRanks[0], d.ProxyRanks[1]}
}

func detailBytes(d *model.TrafficDetail) int64 {
	return d.Proxy.Upload + d.Proxy.Download + d.Direct.Upload + d.Direct.Download + d.Unknown.Upload + d.Unknown.Download
}

type ranks [5]map[string]model.TrafficBytes

func (r *ranks) merge(d *model.TrafficDetail) {
	for i, m := range rankMaps(d) {
		if r[i] == nil {
			r[i] = make(map[string]model.TrafficBytes)
		}
		for k, b := range m {
			r[i][k] = add(r[i][k], b)
		}
	}
}

func sortedRanks(m map[string]model.TrafficBytes) []TrafficRankItem {
	items := make([]TrafficRankItem, 0, len(m))
	for k, b := range m {
		if k != other {
			items = append(items, TrafficRankItem{k, k, b, b.Upload + b.Download})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Total == items[j].Total {
			return items[i].Key < items[j].Key
		}
		return items[i].Total > items[j].Total
	})
	return items
}

// Apply the cap to the union of groups while keeping each group's own tail.
func limitDay(day *model.DailyTrafficRecord) {
	var totals ranks
	for _, b := range day.ByGroup {
		if b.Detail != nil {
			totals.merge(b.Detail)
		}
	}
	for i, m := range totals {
		if len(m) <= 50 {
			continue
		}
		items := sortedRanks(m)
		if len(items) <= 50 {
			continue
		}
		for _, b := range day.ByGroup {
			if b.Detail == nil {
				continue
			}
			group := rankMaps(b.Detail)[i]
			for _, it := range items[50:] {
				if v, ok := group[it.Key]; ok {
					group[other] = add(group[other], v)
					delete(group, it.Key)
				}
			}
		}
	}
}
func top(m map[string]model.TrafficBytes) []TrafficRankItem {
	items := sortedRanks(m)
	tail := m[other]
	if len(items) > 10 || (len(items) == 10 && tail.Upload+tail.Download > 0) {
		for _, item := range items[9:] {
			tail = add(tail, item.TrafficBytes)
		}
		items = items[:9]
	}
	if tail.Upload+tail.Download > 0 {
		items = append(items, TrafficRankItem{other, "其他", tail, tail.Upload + tail.Download})
	}
	return items
}
func trafficRange(key string, now time.Time) (string, string, error) {
	y, m, d := now.Date()
	start := time.Date(y, m, 1, 0, 0, 0, 0, now.Location())
	end := now
	switch key {
	case "7d":
		start = start.AddDate(0, 0, d-7)
	case "this_month":
	case "last_month":
		end = start.AddDate(0, 0, -1)
		start = start.AddDate(0, -1, 0)
	case "this_quarter", "last_quarter":
		start = start.AddDate(0, -int(m-1)%3, 0)
		if key == "last_quarter" {
			end = start.AddDate(0, 0, -1)
			start = start.AddDate(0, -3, 0)
		}
	case "this_year":
		start = start.AddDate(0, 1-int(m), 0)
	default:
		return "", "", errors.New("不支持的统计周期")
	}
	return start.Format(time.DateOnly), end.Format(time.DateOnly), nil
}
func (s *Store) Breakdown(key, group string, now time.Time) (TrafficBreakdown, error) {
	if group == "" {
		group = "all"
	}
	result := TrafficBreakdown{RangeKey: key, GroupID: group, IsApproximate: true}
	start, end, err := trafficRange(key, now)
	if err != nil {
		return result, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	var totals ranks
	for _, day := range s.state.TrafficHistory {
		if day.Date < start || day.Date > end {
			continue
		}
		var covered int64
		for id, b := range day.ByGroup {
			if group != "all" && group != id || b.Detail == nil {
				continue
			}
			d := b.Detail
			covered += detailBytes(d)
			if d.ProxyRankBytes < d.Proxy.Upload+d.Proxy.Download {
				result.ProxyRanksIncomplete = true
			}
			result.HasBreakdown = true
			result.ProxyUpload += d.Proxy.Upload
			result.ProxyDownload += d.Proxy.Download
			result.DirectUpload += d.Direct.Upload
			result.DirectDownload += d.Direct.Download
			result.UnattributedUpload += d.Unknown.Upload
			result.UnattributedDownload += d.Unknown.Download
			totals.merge(d)
		}
		total := day.Upload + day.Download
		if group != "all" {
			b := day.ByGroup[group]
			total = b.Upload + b.Download
		}
		if covered < total {
			result.ProxyRanksIncomplete = true
		}
	}
	result.ProxyTopApps, result.ProxyTopDomains = top(totals[3]), top(totals[4])
	result.TopApps, result.TopDomains, result.TopNodes = top(totals[0]), top(totals[1]), top(totals[2])
	for i, item := range result.TopNodes {
		for _, n := range s.state.Nodes {
			if item.Key == n.ID && n.Name != "" {
				result.TopNodes[i].Label = n.Name
				break
			}
		}
	}
	return result, nil
}
