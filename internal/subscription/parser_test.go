package subscription

import (
	"testing"
)

func TestParseClashProxyProvidersAndShareLinks(t *testing.T) {
	clashYAML := `
proxy-providers:
  demo:
    type: http
    url: https://example.com/proxies
proxies:
`
	nodes, providers, err := parseContentWithProviders(clashYAML, "sub-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(nodes) != 0 {
		t.Fatalf("expected 0 inline nodes, got %d", len(nodes))
	}
	if len(providers) != 1 || providers[0] != "https://example.com/proxies" {
		t.Fatalf("expected 1 provider url, got %v", providers)
	}

	links := `
vless://11111111-1111-1111-1111-111111111111@saas.example.com:443?encryption=none&security=tls&sni=node.example.com&type=ws&host=node.example.com&path=%2Fsba-vl%3Fed%3D2560#SG-VL
trojan://secretpass@saas.example.com:443?security=tls&sni=node.example.com&type=ws&host=node.example.com&path=%2Fsba-tr%3Fed%3D2560#SG-TR
`
	parsed, err := ParseContent(links, "sub-2")
	if err != nil {
		t.Fatalf("ParseContent failed: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(parsed))
	}
	if parsed[0].Path != "/sba-vl?ed=2560" || parsed[0].Name != "SG-VL" {
		t.Fatalf("unexpected vless node: %+v", parsed[0])
	}
	if parsed[1].Path != "/sba-tr?ed=2560" || parsed[1].Name != "SG-TR" {
		t.Fatalf("unexpected trojan node: %+v", parsed[1])
	}
}
