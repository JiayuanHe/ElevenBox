package core

import (
	"elevenbox/internal/model"
	"net"
	"path/filepath"
	"strings"
	"time"
)

type Telemetry struct {
	Deltas                                 []model.FlowDelta
	UpSpeed, DownSpeed, UpTotal, DownTotal int64
	Connections                            []model.ConnectionInfo
	Error, LastOK, CorePath                string
	ViaHelper                              bool
}

// Sample serializes network reads. Only this path consumes counters. Never
// publish a late reply from a stopped or replaced core.
func (r *Runner) Sample() (Telemetry, int64, int64) {
	r.sampleMu.Lock()
	defer r.sampleMu.Unlock()
	r.mu.RLock()
	started, running := r.startedAt, r.running
	r.mu.RUnlock()
	if !running {
		return Telemetry{}, 0, 0
	}
	payload := clashConnectionsResp{UploadTotal: -1, DownloadTotal: -1}
	err := r.readClash("/connections", &payload)
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.running || r.startedAt != started {
		return Telemetry{}, 0, 0
	}
	t := &r.telemetry
	t.Deltas = nil
	t.ViaHelper = r.viaHelper
	if !r.viaHelper && r.cmd != nil {
		t.CorePath = r.cmd.Path
	}
	if err != nil || payload.UploadTotal < 0 || payload.DownloadTotal < 0 {
		t.Error = "无法读取内核连接快照，请检查监控端口与内核状态"
		t.UpSpeed, t.DownSpeed = 0, 0
		return *t, 0, 0
	}
	now := time.Now()
	up, down := max(0, payload.UploadTotal-t.UpTotal), max(0, payload.DownloadTotal-t.DownTotal)
	t.UpTotal, t.DownTotal = payload.UploadTotal, payload.DownloadTotal
	if elapsed := now.Sub(r.lastSampleAt).Seconds(); elapsed >= 0.2 {
		t.UpSpeed = int64(float64(max(0, t.UpTotal-r.lastUpTotal)) / elapsed)
		t.DownSpeed = int64(float64(max(0, t.DownTotal-r.lastDownTotal)) / elapsed)
		r.lastSampleAt, r.lastUpTotal, r.lastDownTotal = now, t.UpTotal, t.DownTotal
	}
	t.Error, t.LastOK = "", now.Format(time.RFC3339)
	prev := make(map[string]model.ConnectionInfo, len(t.Connections))
	for _, c := range t.Connections {
		prev[c.ID] = c
	}
	t.Connections = make([]model.ConnectionInfo, 0, len(payload.Connections))
	for _, c := range payload.Connections {
		m := c.Metadata
		host := validHost(m.Host)
		if host == "" {
			host = validHost(m.DestinationIP)
		}
		dest := validHost(m.DestinationIP)
		if dest == "" {
			dest = host
		}
		if m.DestinationPort != "" {
			dest = net.JoinHostPort(dest, Redact(m.DestinationPort))
		}
		conn := model.ConnectionInfo{
			ID: c.ID, Host: host, Destination: dest,
			Network: strings.ToUpper(Redact(m.Network)),
			Rule:    Redact(c.Rule), RulePayload: Redact(c.RulePayload),
			Chain:  Redact(strings.Join(c.Chains, " → ")),
			Upload: c.Upload, Download: c.Download, Start: Redact(c.Start),
			Status: "active", Source: "snapshot",
		}
		if path := parseProcessPath(m.ProcessPath); path != "" && Redact(path) == path && !strings.ContainsAny(path, "?\r\n") {
			conn.ProcessName = processBaseName(path)
			conn.ProcessPath = "…" + string(filepath.Separator) + conn.ProcessName
			conn.AppIcon = processIcon(path)
		}
		t.Connections = append(t.Connections, conn)
		if c.ID == "" {
			continue
		}
		old := prev[c.ID]
		flow := model.FlowDelta{App: conn.ProcessName}
		flow.Upload = max(0, c.Upload-old.Upload)
		flow.Download = max(0, c.Download-old.Download)
		if flow.Upload == 0 && flow.Download == 0 {
			continue
		}
		if net.ParseIP(host) == nil {
			flow.Domain = strings.ToLower(strings.TrimSuffix(host, "."))
		}
		for _, tag := range c.Chains {
			switch {
			case strings.HasPrefix(tag, "node-"):
				flow.Route, flow.Node = "proxy", strings.TrimPrefix(tag, "node-")
			case tag == "direct" && flow.Node == "":
				flow.Route = "direct"
			case tag == "proxy" && flow.Route == "":
				flow.Route = "proxy"
			}
		}
		t.Deltas = append(t.Deltas, flow)
	}
	return *t, up, down
}

func (r *Runner) Connections() []model.ConnectionInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !r.running {
		return []model.ConnectionInfo{}
	}
	return append([]model.ConnectionInfo{}, r.telemetry.Connections...)
}

func (r *Runner) Snapshot() Telemetry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.telemetry
}

// parseProcessPath strips only a trailing " (username)" suffix after the final
// path separator so directory segments like "Program Files (x86)" stay intact.
func parseProcessPath(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasSuffix(s, ")") {
		if idx := strings.LastIndex(s, " ("); idx > 0 {
			if idx > strings.LastIndexAny(s, `\/`) {
				s = strings.TrimSpace(s[:idx])
			}
		}
	}
	return s
}

func processBaseName(p string) string {
	p = strings.TrimRight(p, `\/`)
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		return p[i+1:]
	}
	return p
}
