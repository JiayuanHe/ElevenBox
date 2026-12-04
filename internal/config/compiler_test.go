package config

import (
	"os"
	"os/exec"
	"path/filepath"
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

	raw, err := CompileSingBox(st, node)
	if err != nil {
		t.Fatalf("CompileSingBox failed: %v", err)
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
	if act, _ := SimulateDomainRoute(cfg, "https://example.com/"); act != "direct" {
		t.Fatalf("expected whitelisted example.com direct, got %s", act)
	}
	if act, _ := SimulateDomainRoute(cfg, "api.openai.com"); act != "proxy" {
		t.Fatalf("expected blacklisted openai.com proxy, got %s", act)
	}
}
