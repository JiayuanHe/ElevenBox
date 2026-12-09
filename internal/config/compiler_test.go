package config

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"elevenbox/internal/model"
	"elevenbox/internal/storage"
)

func TestCompileSingBoxAndValidate(t *testing.T) {
	st := storage.DefaultState()
	st.Settings.TunEnabled = true

	node := model.Node{
		ID:       "test-vless",
		Name:     "Test VLESS",
		Protocol: "vless",
		Server:   "example.com",
		Port:     443,
		UUID:     "11111111-1111-1111-1111-111111111111",
		TLS:      true,
		SNI:      "example.com",
	}
	otherNode := model.Node{
		ID:       "test-ss",
		Name:     "Test SS",
		Protocol: "shadowsocks",
		Server:   "203.0.113.10",
		Port:     8388,
		Method:   "aes-256-gcm",
		Password: "secret",
	}
	st.Nodes = []model.Node{node, otherNode}

	raw, err := CompileSingBox(st, node)
	if err != nil {
		t.Fatalf("CompileSingBox failed: %v", err)
	}

	rawStr := string(raw)
	for _, mustContain := range []string{"sing-box.exe", "223.5.5.5/32", "203.0.113.10/32", "example.com"} {
		if !strings.Contains(rawStr, mustContain) {
			t.Fatalf("expected compiled TUN config to contain %q for speedtest bypass", mustContain)
		}
	}

	// Verify batch speedtest config compiles cleanly with direct DoH DNS
	batchRaw, err := CompileSpeedTestBatch(st.Nodes, map[string]int{"test-vless": 18001, "test-ss": 18002})
	if err != nil {
		t.Fatalf("CompileSpeedTestBatch failed: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(batchRaw, &parsed); err != nil {
		t.Fatalf("invalid batch speedtest JSON: %v", err)
	}
	if !strings.Contains(string(batchRaw), "223.5.5.5/dns-query") {
		t.Fatalf("expected batch speedtest config to use direct DoH DNS")
	}

	tmpCfg := filepath.Join(t.TempDir(), "sing-box.json")
	if err := os.WriteFile(tmpCfg, raw, 0o600); err != nil {
		t.Fatalf("write temp config failed: %v", err)
	}

	// Validate against bundled sing-box binary if present
	binPath := filepath.Join("..", "..", "dist", "ElevenBox-Portable", "core", "sing-box.exe")
	if _, err := os.Stat(binPath); err == nil {
		out, err := exec.Command(binPath, "check", "-c", tmpCfg).CombinedOutput()
		if err != nil {
			t.Fatalf("sing-box check failed: %v\noutput:\n%s\nconfig:\n%s", err, string(out), string(raw))
		}
	}
}

func TestSanitizeAndSimulateRouting(t *testing.T) {
	if got := SanitizeRuleValue(model.RuleMatchDomainSuffix, "https://www.Baidu.com/search?q=1"); got != "www.baidu.com" {
		t.Fatalf("unexpected sanitized domain: %q", got)
	}

	cfg := storage.DefaultState().Routing
	cfg.CustomRules = append(cfg.CustomRules, model.RoutingRule{
		ID: "wl-test", Enabled: true, MatchType: model.RuleMatchDomainSuffix, Value: "example.com", Action: model.RuleActionDirect,
	})

	if act, _ := SimulateDomainRoute(cfg, "www.baidu.com"); act != "direct" {
		t.Fatalf("expected baidu.com direct, got %s", act)
	}
	for _, qqDomain := range []string{
		"www.qq.com", "mail.qq.com", "qqmail.com", "qzone.com",
		"idqqimg.com", "smtcdns.net", "cdntips.net", "tenpay.com", "qcloudcdn.com",
		"tapd.cn", "tapd.com",
	} {
		if act, _ := SimulateDomainRoute(cfg, qqDomain); act != "direct" {
			t.Fatalf("expected QQ/Tencent domain %s direct, got %s", qqDomain, act)
		}
	}
	if len(BuiltinCNDomainGroups) == 0 || len(BuiltinCNDomains) == 0 {
		t.Fatalf("expected non-empty BuiltinCNDomainGroups and BuiltinCNDomains")
	}
	if act, _ := SimulateDomainRoute(cfg, "https://example.com/"); act != "direct" {
		t.Fatalf("expected whitelisted example.com direct, got %s", act)
	}
	if act, _ := SimulateDomainRoute(cfg, "api.openai.com"); act != "proxy" {
		t.Fatalf("expected blacklisted openai.com proxy, got %s", act)
	}
}
