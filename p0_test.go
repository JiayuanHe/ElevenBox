package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"elevenbox/internal/core"
	"elevenbox/internal/helper"
	"elevenbox/internal/model"
	"elevenbox/internal/storage"
)

func isolatedApp(t *testing.T) *App {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	store, err := storage.NewStore()
	if err != nil {
		t.Fatal(err)
	}
	return &App{store: store, runner: core.NewRunner(store.BaseDir())}
}
func TestHelperSettingsAndExitIdle(t *testing.T) {
	a := isolatedApp(t)
	st := a.GetState().Settings
	if st.AutoProbeExitInfo == nil || !*st.AutoProbeExitInfo {
		t.Fatal("default off")
	}
	st.AssociateClashScheme = true
	raw, err := json.Marshal(helper.StartRequest{Settings: st})
	if err != nil || strings.Contains(string(raw), "autoProbeExitInfo") || strings.Contains(string(raw), "associateClashScheme") {
		t.Fatal(string(raw))
	}
	if a.GetExitInfo(true).Status != "idle" {
		t.Fatal("disconnected")
	}
	a.recordTun(fmt.Errorf("拒绝授权 https://sub.test/?token=PRIVATE"))
	a.recordProxy(fmt.Errorf("password: PRIVATE"))
	status := a.GetRuntimeStatus()
	raw, _ = json.Marshal(status.ConfigWarnings)
	if status.TunError == "" || status.SystemProxyError == "" || strings.Contains(string(raw), "PRIVATE") {
		t.Fatal("unredacted warning")
	}
	a.recordTun(nil)
	a.recordProxy(nil)
	if a.GetRuntimeStatus().TunError != "" {
		t.Fatal("stale warning")
	}
}
func TestProbeUsesOnlyActiveProxy(t *testing.T) {
	var calls atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || r.Host != "ipwho.is:443" && r.Host != "ipapi.co:443" {
			t.Errorf("unexpected request %v", r.Method)
		}
		calls.Add(1)
		http.Error(w, "PRIVATE", 502)
	}))
	defer proxy.Close()
	result := probeExit(context.Background(), proxy.Listener.Addr().(*net.TCPAddr).Port)
	if calls.Load() != 2 || result.Status != "error" || strings.Contains(result.Error, "PRIVATE") {
		t.Fatal(result, calls.Load())
	}
}
func TestBatchLockCancellationAndPrivacy(t *testing.T) {
	a := isolatedApp(t)
	exe, _ := os.Executable()
	if err := a.store.Update(func(s *model.AppState) {
		s.Settings.CorePath = exe
		s.Nodes = []model.Node{{ID: "a", Password: "PRIVATE", UUID: "PRIVATE", SpeedBps: 42}, {ID: "b", LatencyMs: 77}}
	}); err != nil {
		t.Fatal(err)
	}
	reported, draining, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := a.runBatchWith("all", "latency", false, func(ctx context.Context, _, _ string, n []model.Node, _ bool, emit func(model.Node)) error {
			n[0].LatencyMs = 12
			emit(n[0])
			close(reported)
			<-ctx.Done()
			close(draining)
			<-release
			return ctx.Err()
		})
		done <- err
	}()
	<-reported
	event, _ := json.Marshal(progressEvent(a.GetSpeedTestState(), a.GetState().Nodes[0]))
	if strings.Contains(string(event), "PRIVATE") || strings.Contains(string(event), "speedBps") {
		t.Fatal("unsafe event")
	}
	a.CancelSpeedTest()
	a.CancelSpeedTest()
	<-draining
	_, err := a.TestAllNodes()
	if err == nil || !strings.Contains(err.Error(), "ERR_SPEEDTEST_BUSY") {
		t.Fatal("released lock before worker exit")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	s := a.GetSpeedTestState()
	nodes := a.GetState().Nodes
	if s.Running || !s.Cancelled || s.Completed != 1 || nodes[0].LatencyMs != 12 || nodes[0].SpeedBps != 42 || nodes[1].LatencyMs != 77 {
		t.Fatal(s)
	}
	a.CancelSpeedTest()
}
func TestDeepLinkQueue(t *testing.T) {
	a := isolatedApp(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "trojan://fake@192.0.2.1:443#test")
	}))
	defer srv.Close()
	link := "elevenbox://install-config?url=" + url.QueryEscape(srv.URL+"/PRIVATE?token=PRIVATE") + "&name=group"
	for _, bad := range []string{"elevenbox://other?url=https://sub.test", link + "&url=https://sub.test", "elevenbox://install-config?url=file:///test", strings.Replace(link, "elevenbox", "clash", 1)} {
		if _, ok := parseLink(bad, false); ok {
			t.Fatal("accepted invalid link")
		}
	}
	if _, ok := parseLink(strings.Replace(link, "elevenbox", "clashmeta", 1), true); !ok {
		t.Fatal("opt-in scheme rejected")
	}
	a.enqueueLinks([]string{link})
	summary := a.GetPendingDeepLink()
	raw, _ := json.Marshal(summary)
	if summary == nil || strings.Contains(string(raw), "PRIVATE") || hits.Load() != 0 {
		t.Fatal("unsafe summary")
	}
	if err := a.DismissPendingDeepLink(summary.PendingID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ConfirmPendingDeepLink(summary.PendingID, ""); err == nil || hits.Load() != 0 || len(a.GetState().Nodes) != 0 {
		t.Fatal("replayed dismissal")
	}
	a.enqueueLinks([]string{link})
	a.enqueueLinks([]string{link})
	if n, err := a.ConfirmPendingDeepLink(a.GetPendingDeepLink().PendingID, "custom"); err != nil || n != 1 || a.GetPendingDeepLink() != nil {
		t.Fatal(n, err)
	}
	before := hits.Load()
	a.enqueueLinks([]string{link})
	if _, err := a.ConfirmPendingDeepLink(a.GetPendingDeepLink().PendingID, "duplicate"); err == nil || hits.Load() != before {
		t.Fatal("duplicate fetched")
	}
	a.enqueueLinks([]string{link})
	a.links.prune(time.Now().Add(6 * time.Minute))
	if a.GetPendingDeepLink() != nil {
		t.Fatal("expired item")
	}
}

func TestServiceRouteAPIsRebindAndDomainHit(t *testing.T) {
	a := isolatedApp(t)
	presets := a.GetBuiltinServicePresets()
	if len(presets) != 11 {
		t.Fatalf("want 11 presets, got %d", len(presets))
	}
	if err := a.store.Update(func(s *model.AppState) {
		s.Nodes = []model.Node{
			{ID: "n-default", Name: "默认节点", Protocol: "trojan", Server: "default.example", Port: 443, Password: "x", SubscriptionID: "sub-1"},
			{ID: "n-ai", Name: "AI 专线", Protocol: "trojan", Server: "ai.example", Port: 443, Password: "x", SubscriptionID: "sub-1"},
		}
		s.SelectedNodeID = "n-default"
		s.Subscriptions = []model.Subscription{{ID: "sub-1", Name: "专线", URL: "https://sub.test/x"}}
		s.Routing.ServiceRoutes = []model.ServiceRouteRule{
			{ServiceID: "chatgpt", NodeID: "n-ai", NodeName: "AI 专线", SubscriptionID: "sub-1", Enabled: true},
			{ServiceID: "youtube", NodeID: "gone", NodeName: "旧节点", SubscriptionID: "sub-1", Enabled: true},
		}
	}); err != nil {
		t.Fatal(err)
	}

	hit := a.TestDomainRoute("chatgpt.com")
	if hit.Action != "proxy" || hit.ServiceName != "ChatGPT / OpenAI" || hit.NodeName != "AI 专线" {
		t.Fatalf("service hit = %+v", hit)
	}

	if err := a.SetServiceRouteNode("chatgpt", "n-default"); err != nil {
		t.Fatal(err)
	}
	got := a.GetState().Routing.ServiceRoutes
	if got[0].NodeID != "n-default" || got[0].NodeName != "默认节点" {
		t.Fatalf("set node = %+v", got[0])
	}

	if err := a.DeleteNode("n-default"); err != nil {
		t.Fatal(err)
	}
	afterDelete := a.GetState()
	var chatgpt model.ServiceRouteRule
	for _, route := range afterDelete.Routing.ServiceRoutes {
		if route.ServiceID == "chatgpt" {
			chatgpt = route
		}
	}
	if chatgpt.NodeID != "n-default" {
		t.Fatalf("deleted node should keep stale id for UI fallback, got %+v", chatgpt)
	}
	fallback := a.TestDomainRoute("chatgpt.com")
	if fallback.Action != "proxy" || fallback.NodeName == "" {
		t.Fatalf("offline node must fall back without error: %+v", fallback)
	}

	if err := a.store.Update(func(s *model.AppState) {
		s.Nodes = []model.Node{
			{ID: "n-ai-new", Name: "东京专线", Protocol: "trojan", Server: "ai2.example", Port: 443, Password: "x", SubscriptionID: "sub-1"},
		}
		s.Routing.ServiceRoutes = []model.ServiceRouteRule{
			{ServiceID: "chatgpt", NodeID: "old-ai", NodeName: "东京专线", SubscriptionID: "sub-1", Enabled: true},
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.UpdateRouting(a.GetState().Routing); err != nil {
		t.Fatal(err)
	}
	rebound := a.GetState().Routing.ServiceRoutes[0]
	if rebound.NodeID != "n-ai-new" {
		t.Fatalf("same subscription + name should rebind, got %+v", rebound)
	}
}
