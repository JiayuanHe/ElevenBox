package helper

import (
	"elevenbox/internal/config"
	"elevenbox/internal/model"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOnlyManagedTUNConfig(t *testing.T) {
	req := StartRequest{Selected: "a", Nodes: []model.Node{{ID: "a", Protocol: "trojan", Server: "example.org", Port: 443, Password: "example"}}, Settings: model.AppSettings{TunEnabled: true, MixedPort: 7890, ClashAPIPort: 9090}, Secret: strings.Repeat("a", 48)}
	if _, err := req.compile(config.RuleSetPaths{}); err != nil {
		t.Fatal(err)
	}
	req.Settings.CorePath = "custom"
	if _, err := req.compile(config.RuleSetPaths{}); err == nil {
		t.Fatal("accepted custom path")
	}
	req.Settings.CorePath = ""
	req.Secret = ""
	if _, err := req.compile(config.RuleSetPaths{}); err == nil {
		t.Fatal("accepted blank secret")
	}
	ts := httptest.NewServer(NewServer("test").Handler())
	defer ts.Close()
	c := NewClientWithEndpoint(ts.URL, "test")
	if err := c.doJSON("POST", "/v1/start", map[string]string{"corePath": "ignored"}, nil, 0); err == nil {
		t.Fatal("legacy paths accepted")
	}
}

func TestServerAuthAndEndpoints(t *testing.T) {
	srv := NewServer("secret-token-xyz")
	srv.mu.Lock()
	srv.appendLogLocked("info", "helper started")
	srv.mu.Unlock()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Missing token must return 401
	res, err := http.Get(ts.URL + "/v1/ping")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", res.StatusCode)
	}

	// 2. Origin header (browser CORS/CSRF attempt) must return 403 even with token
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/ping", nil)
	req.Header.Set(TokenHeader, "secret-token-xyz")
	req.Header.Set("Origin", "http://evil.example.com")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when Origin header present, got %d", res.StatusCode)
	}

	// 3. Valid Client round-trip
	client := NewClientWithEndpoint(ts.URL, "secret-token-xyz")
	ping, err := client.Ping()
	if err != nil {
		t.Fatalf("expected Ping success, got %v", err)
	}
	if !ping.OK || ping.Version != ProtocolVersion {
		t.Fatalf("unexpected ping response: %+v", ping)
	}

	logs, err := client.Logs(0)
	if err != nil {
		t.Fatalf("expected Logs success, got %v", err)
	}
	if len(logs.Items) != 1 || logs.Items[0].Message != "helper started" {
		t.Fatalf("unexpected logs response: %+v", logs)
	}
}
