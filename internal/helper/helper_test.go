package helper

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestValidateCoreAndConfig(t *testing.T) {
	dir := t.TempDir()
	coreName := "sing-box"
	if runtime.GOOS == "windows" {
		coreName = "sing-box.exe"
	}
	corePath := filepath.Join(dir, coreName)
	cfgPath := filepath.Join(dir, "runtime.json")
	badCorePath := filepath.Join(dir, "cmd.exe")

	if err := os.WriteFile(corePath, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badCorePath, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := ValidateCoreAndConfig(corePath, cfgPath); err != nil {
		t.Fatalf("expected valid paths to pass, got %v", err)
	}
	if err := ValidateCoreAndConfig(badCorePath, cfgPath); err == nil {
		t.Fatalf("expected non-sing-box binary to be rejected")
	}
	if err := ValidateCoreAndConfig("relative/"+coreName, cfgPath); err == nil {
		t.Fatalf("expected relative path to be rejected")
	}
	if err := ValidateCoreAndConfig(corePath, filepath.Join(dir, "bad.txt")); err == nil {
		t.Fatalf("expected non-json config path to be rejected")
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
