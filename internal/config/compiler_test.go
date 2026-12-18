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

	raw, err := CompileSingBoxWithOptions(st, node, CompileOptions{
		ClashAPISecret: "test-secret-123",
	})
	if err != nil {
		t.Fatalf("CompileSingBox failed: %v", err)
	}

	rawStr := string(raw)
	for _, mustContain := range []string{
		"sing-box.exe",
		"223.5.5.5/32",
		"203.0.113.10/32",
		"example.com",
		`"type": "selector"`,
		`"node-test-vless"`,
		`"node-test-ss"`,
		`"clash_mode": "direct"`,
		`"clash_mode": "global"`,
		`"secret": "test-secret-123"`,
		`"default_mode": "rule"`,
	} {
		if !strings.Contains(rawStr, mustContain) {
			t.Fatalf("expected compiled TUN config to contain %q", mustContain)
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
	for _, binPath := range []string{
		filepath.Join("..", "..", "dist", "ElevenBox-Portable", "core", "sing-box.exe"),
		filepath.Join("..", "..", "dist", "ElevenBox-Windows-x64-Portable", "core", "sing-box.exe"),
	} {
		if _, err := os.Stat(binPath); err == nil {
			out, err := exec.Command(binPath, "check", "-c", tmpCfg).CombinedOutput()
			if err != nil {
				t.Fatalf("sing-box check failed (%s): %v\noutput:\n%s\nconfig:\n%s", binPath, err, string(out), string(raw))
			}
			break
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

func TestCompileRuleDefaultDirectMode(t *testing.T) {
	st := storage.DefaultState()
	st.Routing.Mode = model.RoutingModeRule
	st.Routing.RuleFinalAction = "direct"
	st.Routing.CustomRules = append(st.Routing.CustomRules, model.RoutingRule{
		ID:        "p-cursor",
		Enabled:   true,
		MatchType: model.RuleMatchProcessName,
		Value:     "Cursor.exe",
		Action:    model.RuleActionProxy,
	})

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

	raw, err := CompileSingBox(st, node)
	if err != nil {
		t.Fatalf("CompileSingBox default-direct failed: %v", err)
	}
	rawStr := string(raw)
	for _, must := range []string{"Cursor.exe", "openai.com"} {
		if !strings.Contains(rawStr, must) {
			t.Fatalf("expected compiled default-direct config to contain %q", must)
		}
	}

	var parsed struct {
		DNS struct {
			Final string `json:"final"`
		} `json:"dns"`
		Route struct {
			Final string `json:"final"`
		} `json:"route"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal compiled JSON failed: %v", err)
	}
	if parsed.DNS.Final != "dns-direct" {
		t.Fatalf("expected dns.final=dns-direct in default-direct mode, got %q", parsed.DNS.Final)
	}
	if parsed.Route.Final != "direct" {
		t.Fatalf("expected route.final=direct in default-direct mode, got %q", parsed.Route.Final)
	}

	if act, _ := SimulateDomainRoute(st.Routing, "api.openai.com"); act != "proxy" {
		t.Fatalf("expected blacklisted openai.com to use proxy in default-direct mode, got %s", act)
	}
	if act, _ := SimulateDomainRoute(st.Routing, "google.com"); act != "direct" {
		t.Fatalf("expected unconfigured google.com to use direct in default-direct mode, got %s", act)
	}
}

func TestTunInterfaceNameByOS(t *testing.T) {
	rb := [3]byte{0xab, 0xcd, 0x12}
	if got := tunInterfaceName("darwin", rb); got != "" {
		t.Fatalf("expected empty TUN interface_name on darwin so kernel picks utunX, got %q", got)
	}
	if got := tunInterfaceName("windows", rb); got != "eb-tun-abcd" {
		t.Fatalf("expected eb-tun-abcd on windows, got %q", got)
	}
}
