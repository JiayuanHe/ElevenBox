package subscription

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestParseClashMetaFlowYAMLAndMultiUAFallback(t *testing.T) {
	clashMetaYAML := `
proxies:
  - { name: HK-HY2, server: hk.example.com, port: 20000, ports: 20000-50000, udp: true, skip-cert-verify: true, sni: hk.example.com, type: hysteria2, password: p1 }
  - { name: SG-VLESS, type: vless, server: sg.example.com, port: 443, uuid: 11111111-1111-1111-1111-111111111111, udp: true, flow: xtls-rprx-vision, tls: true, skip-cert-verify: true, client-fingerprint: chrome, servername: sg.example.com, alpn: [h2, http/1.1] }
  - { name: JP-TR, type: trojan, server: jp.example.com, port: 443, password: p2, sni: jp.example.com, skip-cert-verify: true }
`
	nodes, err := ParseContent(clashMetaYAML, "sub-meta")
	if err != nil {
		t.Fatalf("ParseContent failed: %v", err)
	}
	if len(nodes) != 3 {
		t.Fatalf("expected 3 nodes (hy2 + vless + trojan), got %d", len(nodes))
	}
	if nodes[0].Protocol != "hysteria2" || !nodes[0].TLS || !nodes[0].AllowInsecure {
		t.Fatalf("unexpected hy2 node: %+v", nodes[0])
	}
	if nodes[1].Protocol != "vless" || nodes[1].Flow != "xtls-rprx-vision" || len(nodes[1].ALPN) != 2 {
		t.Fatalf("unexpected vless node: %+v", nodes[1])
	}

	// Simulate an airport that strips modern protocols for Clash but returns all nodes for v2rayN
	legacyOnlyYAML := `
proxies:
  - { name: JP-TR, type: trojan, server: jp.example.com, port: 443, password: p2, sni: jp.example.com }
`
	v2rayLinks := strings.Join([]string{
		"trojan://p2@jp.example.com:443?sni=jp.example.com#JP-TR",
		"hysteria2://p1@hk.example.com:20000?insecure=1&sni=hk.example.com#HK-HY2",
		"vless://11111111-1111-1111-1111-111111111111@sg.example.com:443?security=tls&flow=xtls-rprx-vision&sni=sg.example.com#SG-VLESS",
	}, "\n")
	v2rayB64 := base64.StdEncoding.EncodeToString([]byte(v2rayLinks))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1073741824; download=2147483648; total=107374182400; expire=1800000000")
		ua := strings.ToLower(r.Header.Get("User-Agent"))
		if strings.Contains(ua, "v2rayn") {
			_, _ = w.Write([]byte(v2rayB64))
			return
		}
		_, _ = w.Write([]byte(legacyOnlyYAML))
	}))
	defer srv.Close()

	res, err := FetchAndParseWithMeta(srv.URL, "sub-test")
	if err != nil {
		t.Fatalf("FetchAndParseWithMeta failed: %v", err)
	}
	if len(res.Nodes) != 3 {
		t.Fatalf("expected FetchAndParseWithMeta to fall back to v2rayN and return 3 nodes, got %d", len(res.Nodes))
	}
	if res.Usage == nil || res.Usage.Total != 107374182400 || res.Usage.Upload != 1073741824 || res.Usage.Download != 2147483648 || res.Usage.Expire != 1800000000 {
		t.Fatalf("unexpected parsed Subscription-Userinfo: %+v", res.Usage)
	}
}
