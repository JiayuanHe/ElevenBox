package main

import (
	"context"
	"elevenbox/internal/core"
	"elevenbox/internal/model"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type ExitInfo struct {
	Status      string `json:"status"`
	ViaProxy    bool   `json:"viaProxy"`
	Provider    string `json:"provider,omitempty"`
	IP          string `json:"ip,omitempty"`
	CountryCode string `json:"countryCode,omitempty"`
	CountryName string `json:"countryName,omitempty"`
	Region      string `json:"region,omitempty"`
	LatencyMs   int64  `json:"latencyMs,omitempty"`
	CheckedAt   string `json:"checkedAt,omitempty"`
	NodeID      string `json:"nodeId,omitempty"`
	Error       string `json:"error,omitempty"`
}

type exitCache struct {
	result ExitInfo
	until  time.Time
	done   chan struct{}
	cancel context.CancelFunc
}

func (e *exitCache) invalidate() {
	if e.cancel != nil {
		e.cancel()
	}
	*e = exitCache{}
}
func (a *App) clearActiveLocked() {
	a.tunRoute = nil
	a.activeMixedPort = 0
	a.activeNode = ""
	a.exit.invalidate()
}
func (a *App) recordProxy(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.proxyError = ""
	if err != nil {
		a.proxyError = core.Redact(err.Error())
	}
}
func (a *App) recordTun(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tunError = ""
	if err != nil {
		a.tunError = core.Redact(err.Error())
	}
}
func runtimeWarnings(installed bool, port, configured int, proxy, tun, telemetry string) []model.ConfigWarning {
	var warnings []model.ConfigWarning
	add := func(code, title, detail, level, action string) {
		if detail != "" {
			warnings = append(warnings, model.ConfigWarning{Code: code, Title: title, Detail: detail, Level: level, Action: action})
		}
	}
	if !installed {
		add("CORE_MISSING", "未找到内核", "请检查内核路径", "error", "open_logs")
	}
	if port > 0 && port != configured {
		add("PORT_CONFLICT", "端口已自动避让", fmt.Sprintf("原端口 %d 暂被占用，已临时切换至 %d（不影响正常使用）", configured, port), "warn", "open_logs")
	}
	add("SYSPROXY_FAILED", "系统代理异常", proxy, "error", "retry_takeover")
	add("TUN_AUTH_FAILED", "TUN 接管异常", tun, "error", "switch_system_proxy")
	add("TELEMETRY_FAILED", "遥测不可用", telemetry, "warn", "open_logs")
	return warnings
}

func (a *App) GetExitInfo(force bool) ExitInfo {
	idle := ExitInfo{Status: "idle"}
	enabled := a.store.GetState().Settings.AutoProbeExitInfo
	if !force && enabled != nil && !*enabled {
		return idle
	}
	a.mu.Lock()
	port, node := a.activeMixedPort, a.activeNode
	if port <= 0 || node == "" || a.connecting || !a.runner.IsRunning() {
		a.mu.Unlock()
		return idle
	}
	if done := a.exit.done; done != nil {
		a.mu.Unlock()
		<-done
		a.mu.RLock()
		defer a.mu.RUnlock()
		if a.exit.result.NodeID != node {
			return idle
		}
		return a.exit.result
	}
	if !force && a.exit.result.NodeID == node && time.Now().Before(a.exit.until) {
		out := a.exit.result
		a.mu.Unlock()
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan struct{})
	a.exit = exitCache{done: done, cancel: cancel}
	a.mu.Unlock()
	result := probeExit(ctx, port)
	a.mu.Lock()
	defer a.mu.Unlock()
	defer close(done)
	if a.exit.done != done || !a.runner.IsRunning() {
		return idle
	}
	result.NodeID = node
	a.exit = exitCache{result: result}
	if result.Status == "ok" {
		a.exit.until = time.Now().Add(5 * time.Minute)
	}
	return result
}

func probeExit(ctx context.Context, port int) ExitInfo {
	start := time.Now()
	proxy := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)}
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, Timeout: 2400 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, endpoint := range []string{"https://ipwho.is/", "https://ipapi.co/json/"} {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		req.Header.Set("User-Agent", "")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		var geo struct {
			IP, Country, Region string
			CountryCode         string `json:"country_code"`
			CountryName         string `json:"country_name"`
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&geo)
		resp.Body.Close()
		if geo.CountryName == "" {
			geo.CountryName = geo.Country
		}
		if err == nil && resp.StatusCode == 200 && net.ParseIP(geo.IP) != nil && len(geo.CountryCode) == 2 && geo.CountryName != "" {
			return ExitInfo{Status: "ok", ViaProxy: true, IP: geo.IP, Provider: req.URL.Hostname(), CountryCode: strings.ToUpper(geo.CountryCode), CountryName: geo.CountryName, Region: geo.Region, LatencyMs: time.Since(start).Milliseconds(), CheckedAt: time.Now().Format(time.RFC3339)}
		}
	}
	return ExitInfo{Status: "error", Error: "经当前代理探测失败，请稍后重试"}
}
