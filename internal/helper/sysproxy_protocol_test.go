package helper

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"elevenbox/internal/updater"
)

func TestSysProxyJSONRejectsUnknownFields(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		dest any
	}{
		{"apply", `{"host":"127.0.0.1","port":7890,"extra":true}`, &SysProxyApplyRequest{}},
		{"restore", `{"services":[],"shell":"id"}`, &SysProxyRestoreRequest{}},
		{"force-clear", `{"cmd":"rm -rf /"}`, &SysProxyForceClearRequest{}},
		{"endpoint", `{"enabled":true,"host":"127.0.0.1","port":7890,"exec":"sh"}`, &SysProxyEndpoint{}},
		{"service", `{"service":"Wi-Fi","http":{"enabled":false,"host":"","port":0},"https":{"enabled":false,"host":"","port":0},"socks":{"enabled":false,"host":"","port":0},"argv":["-c"]}`, &SysProxyServiceState{}},
	}
	for _, tc := range cases {
		if err := json.Unmarshal([]byte(tc.raw), tc.dest); err == nil {
			t.Fatalf("%s accepted unknown fields", tc.name)
		}
	}

	var apply SysProxyApplyRequest
	if err := json.Unmarshal([]byte(`{"host":"127.0.0.1","port":7890,"bypass":["localhost"]}`), &apply); err != nil {
		t.Fatal(err)
	}
	var restore SysProxyRestoreRequest
	if err := json.Unmarshal([]byte(`{"services":[{"service":"Wi-Fi","http":{"enabled":false,"host":"","port":0},"https":{"enabled":false,"host":"","port":0},"socks":{"enabled":false,"host":"","port":0}}]}`), &restore); err != nil {
		t.Fatal(err)
	}
	if restore.Services[0].HTTP == nil || restore.Services[0].HTTPS == nil || restore.Services[0].SOCKS == nil {
		t.Fatal("restore endpoints should decode")
	}
	var clear SysProxyForceClearRequest
	if err := json.Unmarshal([]byte(`{}`), &clear); err != nil {
		t.Fatal(err)
	}
}

func TestSysProxyWhitelistAndInjectionGuards(t *testing.T) {
	if err := validateSysProxyHost("127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := validateSysProxyHost("::1"); err != nil {
		t.Fatal(err)
	}
	if err := validateSysProxyHost(""); err != nil {
		t.Fatal(err)
	}
	if err := validateSysProxyHost("8.8.8.8"); err == nil {
		t.Fatal("accepted remote host")
	}
	if err := validateSysProxyHost("127.0.0.1;id"); err == nil {
		t.Fatal("accepted host injection")
	}

	if err := validateSysProxyPort(0); err != nil {
		t.Fatal(err)
	}
	if err := validateSysProxyPort(7890); err != nil {
		t.Fatal(err)
	}
	if err := validateSysProxyPort(65536); err == nil {
		t.Fatal("accepted oversized port")
	}
	if err := validateSysProxyPort(-1); err == nil {
		t.Fatal("accepted negative port")
	}

	allowed := map[string]struct{}{"Wi-Fi": {}, "USB 10/100/1000 LAN": {}}
	if err := validateSysProxyServiceName("Wi-Fi", allowed); err != nil {
		t.Fatal(err)
	}
	if err := validateSysProxyServiceName("-setwebproxy", allowed); err == nil {
		t.Fatal("accepted flag injection")
	}
	if err := validateSysProxyServiceName("Ethernet", allowed); err == nil {
		t.Fatal("accepted unknown service")
	}
	if err := validateSysProxyServiceName("Wi-Fi\nid", allowed); err == nil {
		t.Fatal("accepted newline injection")
	}

	okBypass := []string{"localhost", "127.0.0.1", "10.0.0.0/8", "*.local", "Empty", "::1"}
	if err := validateSysProxyBypass(okBypass); err != nil {
		t.Fatal(err)
	}
	if err := validateSysProxyBypass([]string{"evil.com;id"}); err == nil {
		t.Fatal("accepted bypass injection")
	}
	if err := validateSysProxyBypass([]string{"bad host"}); err == nil {
		t.Fatal("accepted whitespace bypass")
	}
	if err := validateSysProxyBypass([]string{"foo\nbar"}); err == nil {
		t.Fatal("accepted control character bypass")
	}
	if err := validateSysProxyBypass([]string{"-localhost"}); err == nil {
		t.Fatal("accepted dash-prefixed bypass")
	}
	tooMany := make([]string, maxSysProxyBypass+1)
	for i := range tooMany {
		tooMany[i] = "localhost"
	}
	if err := validateSysProxyBypass(tooMany); err == nil {
		t.Fatal("accepted oversized bypass list")
	}
}

func TestPingDecouplesAppVersionAndChecksCoreHash(t *testing.T) {
	oldVersion := updater.CurrentVersion
	oldHash := CoreSHA256
	t.Cleanup(func() {
		updater.CurrentVersion = oldVersion
		CoreSHA256 = oldHash
	})

	srv := NewServer("tok")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	client := NewClientWithEndpoint(ts.URL, "tok")

	updater.CurrentVersion = "v9.9.9"
	CoreSHA256 = ""
	if _, err := client.Ping(); err != nil {
		t.Fatalf("empty hashes and newer app version should stay compatible: %v", err)
	}

	CoreSHA256 = strings.Repeat("a", 64)
	if helperPingIncompatible(PingResponse{OK: true, Version: ProtocolVersion, CoreSHA256: ""}) {
		t.Fatal("empty server hash must be accepted in test/dev builds")
	}
	if helperPingIncompatible(PingResponse{OK: true, Version: ProtocolVersion, CoreSHA256: CoreSHA256}) {
		t.Fatal("matching hashes should be compatible")
	}
	if !helperPingIncompatible(PingResponse{OK: true, Version: ProtocolVersion, CoreSHA256: strings.Repeat("b", 64)}) {
		t.Fatal("mismatched non-empty hashes must require reinstall")
	}
	if !helperPingIncompatible(PingResponse{OK: true, Version: ProtocolVersion - 1, CoreSHA256: CoreSHA256}) {
		t.Fatal("protocol mismatch must require reinstall")
	}

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/sysproxy/apply", bytes.NewReader([]byte(`{"host":"127.0.0.1","port":7890,"cmd":"id"}`)))
	req.Header.Set(TokenHeader, "tok")
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown apply fields should be 400, got %d", res.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/v1/sysproxy/force-clear", bytes.NewReader([]byte(`{}`)))
	req.Header.Set(TokenHeader, "tok")
	req.Header.Set("Content-Type", "application/json")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotImplemented && res.StatusCode != http.StatusBadRequest && res.StatusCode != http.StatusOK {
		t.Fatalf("unexpected force-clear status %d", res.StatusCode)
	}
}

func TestSysProxyRestoreAllowsHistoricalNonLoopbackHost(t *testing.T) {
	allowed := map[string]struct{}{"Wi-Fi": {}}
	req := SysProxyRestoreRequest{Services: []SysProxyServiceState{{
		Service: "Wi-Fi",
		HTTP:    &SysProxyEndpoint{Enabled: true, Host: "192.168.1.10", Port: 8080},
		HTTPS:   &SysProxyEndpoint{Enabled: true, Host: "proxy.corp.local", Port: 3128},
		SOCKS:   &SysProxyEndpoint{Enabled: false, Host: "", Port: 0},
	}}}
	if err := validateSysProxyRestore(req, allowed); err != nil {
		t.Fatalf("historical non-loopback restore should pass: %v", err)
	}
}

func TestSysProxyRestoreRejectsHostInjection(t *testing.T) {
	allowed := map[string]struct{}{"Wi-Fi": {}}
	badHosts := []string{"-setwebproxy", "proxy.corp.local;id", "bad host", "proxy.corp.local\nid", strings.Repeat("a", 254)}
	for _, host := range badHosts {
		req := SysProxyRestoreRequest{Services: []SysProxyServiceState{{
			Service: "Wi-Fi",
			HTTP:    &SysProxyEndpoint{Enabled: true, Host: host, Port: 8080},
		}}}
		if err := validateSysProxyRestore(req, allowed); err == nil {
			t.Fatalf("accepted illegal restore host %q", host)
		}
	}
}

func TestSysProxyApplyStillRejectsNonLoopbackHost(t *testing.T) {
	if err := validateSysProxyApply(SysProxyApplyRequest{Host: "192.168.1.10", Port: 8080}); err == nil {
		t.Fatal("apply accepted non-loopback host")
	}
	if err := validateSysProxyApply(SysProxyApplyRequest{Host: "proxy.corp.local", Port: 3128}); err == nil {
		t.Fatal("apply accepted corporate hostname")
	}
	if err := validateSysProxyApply(SysProxyApplyRequest{Host: "127.0.0.1", Port: 7890}); err != nil {
		t.Fatal(err)
	}
}

func TestSysProxyPartialOwnedRestoreTargets(t *testing.T) {
	allowed := map[string]struct{}{"Wi-Fi": {}}
	req := SysProxyRestoreRequest{Services: []SysProxyServiceState{{
		Service: "Wi-Fi",
		HTTP:    &SysProxyEndpoint{Enabled: true, Host: "proxy.corp.local", Port: 3128},
	}}}
	if err := validateSysProxyRestore(req, allowed); err != nil {
		t.Fatal(err)
	}
	if req.Services[0].HTTPS != nil || req.Services[0].SOCKS != nil || req.Services[0].RestoreBypass {
		t.Fatal("partial restore must leave unspecified fields unset")
	}
	empty := SysProxyRestoreRequest{Services: []SysProxyServiceState{{Service: "Wi-Fi"}}}
	if err := validateSysProxyRestore(empty, allowed); err == nil {
		t.Fatal("restore without targets should be rejected")
	}
	raw := []byte(`{"services":[{"service":"Wi-Fi","http":{"enabled":true,"host":"192.168.1.10","port":8080},"restoreBypass":true,"bypass":["localhost"]}]}`)
	var decoded SysProxyRestoreRequest
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Services[0].HTTPS != nil || decoded.Services[0].SOCKS != nil {
		t.Fatal("omitted proxy kinds must stay unset")
	}
	if !decoded.Services[0].RestoreBypass || decoded.Services[0].HTTP == nil || decoded.Services[0].HTTP.Host != "192.168.1.10" {
		t.Fatal("partial restore payload decoded incorrectly")
	}
}
