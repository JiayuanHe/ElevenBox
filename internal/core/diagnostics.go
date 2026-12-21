package core

import (
	"elevenbox/internal/model"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"
)

var (
	linkText  = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://[^\s<>"']+`)
	sensitive = regexp.MustCompile(`(?i)(password|passwd|uuid|token|private[_-]?key|secret|api[_-]?key|authorization|bearer\s+|cookie|headers?|x-[a-z0-9-]+\s*:|[?&][^ ]+=|\b[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}\b)`)
	domain    = regexp.MustCompile(`(?i)^[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?(?:\.[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?)*$`)
	dnsAnswer = regexp.MustCompile(`(?i)\b(?:exchanged|cached)\s+(\S+)\s+(?:\d+\s+)?(?:IN\s+)?(A|AAAA|HTTPS|CNAME|SRV|MX|NS)\s+(.+)$`)
	dnsFailed = regexp.MustCompile(`(?i)\b(?:exchange|lookup) failed for (\S+?)(?:\s+(?:IN\s+)?(AAAA|A|HTTPS|SRV|MX|NS|CNAME))?[: ]`)
	target    = regexp.MustCompile(`(?i)(?:connection to|connect to|dial (?:tcp|udp)|reject connection to|open connection to)\s+(\[[0-9a-f:]+\]|[a-z0-9_.-]+)(?::([0-9]+))?(?:\s|:|$)`)
)

func Redact(s string) string {
	s = linkText.ReplaceAllString(s, "[链接已隐藏]")
	if sensitive.MatchString(s) {
		return "[敏感信息已隐藏]"
	}
	return s
}
func validHost(s string) string {
	s = strings.TrimSuffix(strings.Trim(s, "[]"), ".")
	if ip := net.ParseIP(s); ip != nil {
		return ip.String()
	}
	if len(s) > 253 || !domain.MatchString(s) || Redact(s) != s {
		return ""
	}
	return s
}

type DnsRecord struct {
	ID      string   `json:"id"`
	Time    string   `json:"time"`
	Domain  string   `json:"domain"`
	Qtype   string   `json:"qtype"`
	Answers []string `json:"answers"`
	Status  string   `json:"status"`
	Source  string   `json:"source"`
	Error   string   `json:"error,omitempty"`
}
type DiagnosticList[T any] struct {
	Items           []T    `json:"items"`
	Available       bool   `json:"available"`
	LimitedCoverage bool   `json:"limitedCoverage"`
	Source          string `json:"source"`
	LastUpdatedAt   string `json:"lastUpdatedAt,omitempty"`
	Error           string `json:"error,omitempty"`
}
type diagnostics struct {
	failed   []model.ConnectionInfo
	dns      []DnsRecord
	logError string
	seq      uint64
}

func push[T any](items []T, item T) []T {
	if len(items) < 200 {
		items = append(items, item)
	}
	copy(items[1:], items)
	items[0] = item
	return items
}

func failureReason(msg string) string {
	lower := strings.ToLower(msg)
	for _, pair := range [][2]string{{"timeout", "连接超时"}, {"deadline exceeded", "请求超时"}, {"refused", "连接被拒绝"}, {"unreachable", "目标不可达"}, {"no such host", "域名不存在"}, {"handshake", "握手失败"}, {"reject", "规则拒绝"}, {"reset by peer", "连接被重置"}, {"failed", "请求失败"}, {"error", "连接异常"}} {
		if strings.Contains(lower, pair[0]) {
			return pair[1]
		}
	}
	return ""
}
func (d *diagnostics) parse(msg string) {
	now := time.Now().Format(time.RFC3339)
	d.seq++
	id := fmt.Sprintf("log-%d", d.seq)
	reason := ""
	if m := dnsAnswer.FindStringSubmatch(msg); m != nil {
		if host := validHost(m[1]); host != "" {
			d.dns = push(d.dns, DnsRecord{id, now, host, strings.ToUpper(m[2]), []string{Redact(m[3])}, "ok", "log", ""})
		}
		return
	}
	host, port := "", ""
	if m := dnsFailed.FindStringSubmatch(msg); m != nil {
		host = validHost(m[1])
		if host == "" {
			return
		}
		reason = "DNS " + failureReason(msg)
		d.dns = push(d.dns, DnsRecord{id, now, host, strings.ToUpper(m[2]), []string{}, "error", "log", reason})
	} else if m := target.FindStringSubmatch(msg); m != nil {
		host, port = validHost(m[1]), m[2]
		reason = failureReason(strings.ReplaceAll(msg, m[1], ""))
	} else {
		return
	}
	if reason == "" {
		return
	}
	dest := host
	if port != "" {
		dest = net.JoinHostPort(host, port)
	}
	d.failed = push(d.failed, model.ConnectionInfo{ID: id, Start: now, Host: host, Destination: dest, Status: "failed", Source: "log", FailReason: reason})
}

func diagnosticList[T any](r *Runner, items []T, last string) DiagnosticList[T] {
	return DiagnosticList[T]{append([]T{}, items...), r.running && r.diag.logError == "", true, "log", last, r.diag.logError}
}
func (r *Runner) Failed() DiagnosticList[model.ConnectionInfo] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	last := ""
	if len(r.diag.failed) > 0 {
		last = r.diag.failed[0].Start
	}
	return diagnosticList(r, r.diag.failed, last)
}
func (r *Runner) DNS() DiagnosticList[DnsRecord] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	last := ""
	if len(r.diag.dns) > 0 {
		last = r.diag.dns[0].Time
	}
	return diagnosticList(r, r.diag.dns, last)
}
func (r *Runner) ClearDiagnostics(dns bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if dns {
		r.diag.dns = nil
	} else {
		r.diag.failed = nil
	}
}
