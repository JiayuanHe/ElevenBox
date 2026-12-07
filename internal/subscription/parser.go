package subscription

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"elevenbox/internal/model"
	"gopkg.in/yaml.v3"
)

// SubscriptionUsage holds quota and expiration parsed from the HTTP Subscription-Userinfo header.
type SubscriptionUsage struct {
	Upload   int64
	Download int64
	Total    int64
	Expire   int64
}

// FetchResult bundles parsed nodes with optional airport subscription usage metadata.
type FetchResult struct {
	Nodes []model.Node
	Usage *SubscriptionUsage
}

// FetchAndParse fetches a remote subscription URL and parses its nodes.
// It automatically handles Clash proxy-providers, sing-box JSON, Base64/v2rayN lists,
// and falls back across standard client User-Agents for /auto subscription endpoints.
func FetchAndParse(subURL string, subID string) ([]model.Node, error) {
	res, err := FetchAndParseWithMeta(subURL, subID)
	if err != nil {
		return nil, err
	}
	return res.Nodes, nil
}

// FetchAndParseWithMeta fetches a remote subscription URL, returning both nodes and Subscription-Userinfo metadata.
func FetchAndParseWithMeta(subURL string, subID string) (FetchResult, error) {
	return fetchWithDepth(subURL, subID, 0)
}

func fetchWithDepth(subURL string, subID string, depth int) (FetchResult, error) {
	if depth > 2 {
		return FetchResult{}, errors.New("订阅嵌套层级过深")
	}

	// Use standard Clash Meta / Mihomo UA first so V2Board/XBoard/SSPanel return modern protocols
	// (vless, hysteria2, reality) instead of stripping them for legacy Clash.
	userAgents := []string{
		"clash.meta",
		"v2rayN/6.45",
		"sing-box/1.11.4",
	}

	var bestNodes []model.Node
	var bestUsage *SubscriptionUsage
	var lastErr error
	for i, ua := range userAgents {
		body, usage, err := httpGetText(subURL, ua)
		if err != nil {
			lastErr = err
			continue
		}
		if usage != nil && bestUsage == nil {
			bestUsage = usage
		}

		nodes, providerURLs, err := parseContentWithProviders(body, subID)
		if err != nil && len(providerURLs) == 0 {
			lastErr = err
			continue
		}

		var collected []model.Node
		if len(nodes) > 0 {
			collected = append(collected, nodes...)
		}

		// Also follow Clash proxy-providers HTTP URLs (even if inline proxies are also present).
		if len(providerURLs) > 0 && depth < 2 {
			for _, pURL := range providerURLs {
				pRes, pErr := fetchWithDepth(pURL, subID, depth+1)
				if pErr == nil && len(pRes.Nodes) > 0 {
					collected = append(collected, pRes.Nodes...)
					if bestUsage == nil && pRes.Usage != nil {
						bestUsage = pRes.Usage
					}
				}
			}
		}

		collected = deduplicateNodes(collected)
		if len(collected) > len(bestNodes) {
			bestNodes = collected
			if usage != nil {
				bestUsage = usage
			}
		}

		// Fast path: if the primary UA already returned modern protocols (vless/hysteria2), no need to probe further.
		// If it only returned legacy protocols, probe the next UA (v2rayN) in case the panel hid modern nodes from Clash.
		if len(bestNodes) > 0 && (hasModernProtocol(bestNodes) || i >= 1) {
			return FetchResult{Nodes: bestNodes, Usage: bestUsage}, nil
		}
	}

	if len(bestNodes) > 0 {
		return FetchResult{Nodes: bestNodes, Usage: bestUsage}, nil
	}
	if lastErr != nil {
		return FetchResult{}, lastErr
	}
	return FetchResult{}, errors.New("未从该订阅地址解析到有效节点")
}

func hasModernProtocol(nodes []model.Node) bool {
	for _, n := range nodes {
		if n.Protocol == "vless" || n.Protocol == "hysteria2" {
			return true
		}
	}
	return false
}

// ParseUserInfoHeader parses standard "upload=...; download=...; total=...; expire=..." subscription headers.
func ParseUserInfoHeader(header string) *SubscriptionUsage {
	trimmed := strings.TrimSpace(header)
	if trimmed == "" {
		return nil
	}
	var u SubscriptionUsage
	found := false
	for _, part := range strings.Split(trimmed, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(kv[0]))
		valStr := strings.TrimSpace(kv[1])
		if valStr == "" {
			continue
		}
		f, err := strconv.ParseFloat(valStr, 64)
		if err != nil || f < 0 {
			continue
		}
		val := int64(f)
		switch key {
		case "upload":
			u.Upload = val
			found = true
		case "download":
			u.Download = val
			found = true
		case "total":
			u.Total = val
			found = true
		case "expire":
			u.Expire = val
			found = true
		}
	}
	if !found {
		return nil
	}
	return &u
}

func httpGetText(targetURL string, userAgent string) (string, *SubscriptionUsage, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodGet, strings.TrimSpace(targetURL), nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("拉取订阅失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("订阅服务器返回状态码 %d", resp.StatusCode)
	}

	usage := ParseUserInfoHeader(resp.Header.Get("Subscription-Userinfo"))

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return "", usage, fmt.Errorf("读取订阅内容失败: %w", err)
	}
	return string(body), usage, nil
}

// ParseContent parses raw text containing share links, base64 links, Clash YAML, or sing-box JSON.
func ParseContent(raw string, subID string) ([]model.Node, error) {
	nodes, providerURLs, err := parseContentWithProviders(raw, subID)
	if err == nil && len(nodes) > 0 {
		return nodes, nil
	}
	if len(providerURLs) > 0 {
		var collected []model.Node
		for _, pURL := range providerURLs {
			if pRes, pErr := fetchWithDepth(pURL, subID, 1); pErr == nil {
				collected = append(collected, pRes.Nodes...)
			}
		}
		if len(collected) > 0 {
			return deduplicateNodes(collected), nil
		}
	}
	if err != nil {
		return nil, err
	}
	return nil, errors.New("未识别到有效的代理节点（支持 vless/vmess/trojan/ss/hysteria2 链接、Base64、Clash YAML 与 sing-box JSON）")
}

func parseContentWithProviders(raw string, subID string) ([]model.Node, []string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil, errors.New("导入内容为空")
	}

	// 1. Try sing-box JSON format
	if strings.HasPrefix(trimmed, "{") && strings.Contains(trimmed, `"outbounds"`) {
		if nodes, err := parseSingBoxJSON(trimmed, subID); err == nil && len(nodes) > 0 {
			return deduplicateNodes(nodes), nil, nil
		}
	}

	// 2. Try Clash YAML format (both inline proxies and proxy-providers)
	if strings.Contains(trimmed, "proxies:") || strings.Contains(trimmed, "proxy-providers:") {
		nodes, providers, err := parseClashYAML(trimmed, subID)
		if err == nil {
			if len(nodes) > 0 {
				return deduplicateNodes(nodes), providers, nil
			}
			if len(providers) > 0 {
				return nil, providers, nil
			}
		}
	}

	// 3. Try parsing as raw share links
	nodes := parseLines(trimmed, subID)
	if len(nodes) > 0 {
		return deduplicateNodes(nodes), nil, nil
	}

	// 4. Try base64 decoding
	if decoded, err := decodeBase64Flexible(trimmed); err == nil {
		nodes = parseLines(decoded, subID)
		if len(nodes) > 0 {
			return deduplicateNodes(nodes), nil, nil
		}
	}

	return nil, nil, errors.New("未识别到有效的代理节点（支持 vless/vmess/trojan/ss/hysteria2 链接、Base64、Clash YAML 与 sing-box JSON）")
}

func deduplicateNodes(nodes []model.Node) []model.Node {
	seen := make(map[string]struct{}, len(nodes))
	out := make([]model.Node, 0, len(nodes))
	for _, n := range nodes {
		if _, ok := seen[n.ID]; ok {
			continue
		}
		seen[n.ID] = struct{}{}
		out = append(out, n)
	}
	return out
}

func parseLines(content string, subID string) []model.Node {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	var result []model.Node
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		node, err := ParseShareLink(line)
		if err != nil {
			continue
		}
		node.SubscriptionID = subID
		result = append(result, node)
	}
	return result
}

// ParseShareLink parses a single proxy share URI.
func ParseShareLink(link string) (model.Node, error) {
	lower := strings.ToLower(link)
	switch {
	case strings.HasPrefix(lower, "vless://"):
		return parseVLESS(link)
	case strings.HasPrefix(lower, "vmess://"):
		return parseVMess(link)
	case strings.HasPrefix(lower, "trojan://"):
		return parseTrojan(link)
	case strings.HasPrefix(lower, "ss://"):
		return parseShadowsocks(link)
	case strings.HasPrefix(lower, "hysteria2://"), strings.HasPrefix(lower, "hy2://"):
		return parseHysteria2(link)
	default:
		return model.Node{}, errors.New("unsupported scheme")
	}
}

func makeNodeID(seed string) string {
	sum := sha1.Sum([]byte(seed))
	return "node-" + hex.EncodeToString(sum[:6])
}

func parseVLESS(link string) (model.Node, error) {
	u, err := url.Parse(link)
	if err != nil {
		return model.Node{}, err
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		return model.Node{}, errors.New("invalid vless port")
	}
	q := u.Query()
	name := unescapeSafe(u.Fragment)
	if name == "" {
		name = fmt.Sprintf("VLESS-%s:%d", u.Hostname(), port)
	}

	security := strings.ToLower(q.Get("security"))
	tlsEnabled := security == "tls" || security == "reality"

	node := model.Node{
		ID:             makeNodeID(link),
		Name:           name,
		Protocol:       "vless",
		Server:         u.Hostname(),
		Port:           port,
		UUID:           u.User.Username(),
		Flow:           q.Get("flow"),
		Network:        defaultString(q.Get("type"), "tcp"),
		Path:           q.Get("path"),
		Host:           q.Get("host"),
		ServiceName:    q.Get("serviceName"),
		TLS:            tlsEnabled,
		SNI:            firstNonEmpty(q.Get("sni"), q.Get("peer"), u.Hostname()),
		Fingerprint:    defaultString(q.Get("fp"), "chrome"),
		RealityPubKey:  q.Get("pbk"),
		RealityShortID: q.Get("sid"),
		AllowInsecure:  q.Get("allowInsecure") == "1" || q.Get("insecure") == "1",
	}
	if alpn := q.Get("alpn"); alpn != "" {
		node.ALPN = strings.Split(alpn, ",")
	}
	return node, nil
}

type vmessPayload struct {
	V    any    `json:"v"`
	PS   string `json:"ps"`
	Add  string `json:"add"`
	Port any    `json:"port"`
	ID   string `json:"id"`
	Aid  any    `json:"aid"`
	Scy  string `json:"scy"`
	Net  string `json:"net"`
	Host string `json:"host"`
	Path string `json:"path"`
	TLS  string `json:"tls"`
	SNI  string `json:"sni"`
	FP   string `json:"fp"`
}

func parseVMess(link string) (model.Node, error) {
	encoded := link[8:] // strip vmess://
	raw, err := decodeBase64Flexible(encoded)
	if err != nil {
		return model.Node{}, err
	}

	var p vmessPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return model.Node{}, err
	}
	port := anyToInt(p.Port)
	if p.Add == "" || port <= 0 {
		return model.Node{}, errors.New("invalid vmess address or port")
	}

	name := strings.TrimSpace(p.PS)
	if name == "" {
		name = fmt.Sprintf("VMess-%s:%d", p.Add, port)
	}

	return model.Node{
		ID:          makeNodeID(link),
		Name:        name,
		Protocol:    "vmess",
		Server:      p.Add,
		Port:        port,
		UUID:        p.ID,
		AlterID:     anyToInt(p.Aid),
		Method:      defaultString(p.Scy, "auto"),
		Network:     defaultString(p.Net, "tcp"),
		Host:        p.Host,
		Path:        p.Path,
		TLS:         strings.EqualFold(p.TLS, "tls"),
		SNI:         firstNonEmpty(p.SNI, p.Host, p.Add),
		Fingerprint: p.FP,
	}, nil
}

func parseTrojan(link string) (model.Node, error) {
	u, err := url.Parse(link)
	if err != nil {
		return model.Node{}, err
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		port = 443
	}
	q := u.Query()
	name := unescapeSafe(u.Fragment)
	if name == "" {
		name = fmt.Sprintf("Trojan-%s:%d", u.Hostname(), port)
	}

	return model.Node{
		ID:            makeNodeID(link),
		Name:          name,
		Protocol:      "trojan",
		Server:        u.Hostname(),
		Port:          port,
		Password:      u.User.Username(),
		Network:       defaultString(q.Get("type"), "tcp"),
		Path:          q.Get("path"),
		Host:          q.Get("host"),
		ServiceName:   q.Get("serviceName"),
		TLS:           true,
		SNI:           firstNonEmpty(q.Get("sni"), q.Get("peer"), u.Hostname()),
		Fingerprint:   q.Get("fp"),
		AllowInsecure: q.Get("allowInsecure") == "1" || q.Get("insecure") == "1",
	}, nil
}

func parseShadowsocks(link string) (model.Node, error) {
	body := link[5:] // strip ss://
	name := ""
	if idx := strings.Index(body, "#"); idx >= 0 {
		name = unescapeSafe(body[idx+1:])
		body = body[:idx]
	}

	if idx := strings.Index(body, "?"); idx >= 0 {
		body = body[:idx]
	}

	var userInfo, hostPort string
	if strings.Contains(body, "@") {
		parts := strings.SplitN(body, "@", 2)
		decoded, err := decodeBase64Flexible(parts[0])
		if err == nil && strings.Contains(decoded, ":") {
			userInfo = decoded
		} else {
			userInfo = parts[0]
		}
		hostPort = parts[1]
	} else {
		decoded, err := decodeBase64Flexible(body)
		if err != nil {
			return model.Node{}, err
		}
		parts := strings.SplitN(decoded, "@", 2)
		if len(parts) != 2 {
			return model.Node{}, errors.New("invalid ss uri")
		}
		userInfo = parts[0]
		hostPort = parts[1]
	}

	cred := strings.SplitN(userInfo, ":", 2)
	if len(cred) != 2 {
		return model.Node{}, errors.New("invalid ss credentials")
	}

	u, err := url.Parse("http://" + hostPort)
	if err != nil {
		return model.Node{}, err
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		return model.Node{}, errors.New("invalid ss port")
	}

	if name == "" {
		name = fmt.Sprintf("SS-%s:%d", u.Hostname(), port)
	}

	return model.Node{
		ID:       makeNodeID(link),
		Name:     name,
		Protocol: "shadowsocks",
		Server:   u.Hostname(),
		Port:     port,
		Method:   cred[0],
		Password: cred[1],
	}, nil
}

func parseHysteria2(link string) (model.Node, error) {
	normalized := link
	if strings.HasPrefix(strings.ToLower(normalized), "hy2://") {
		normalized = "hysteria2://" + normalized[6:]
	}
	u, err := url.Parse(normalized)
	if err != nil {
		return model.Node{}, err
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		port = 443
	}
	q := u.Query()
	name := unescapeSafe(u.Fragment)
	if name == "" {
		name = fmt.Sprintf("Hysteria2-%s:%d", u.Hostname(), port)
	}

	return model.Node{
		ID:            makeNodeID(link),
		Name:          name,
		Protocol:      "hysteria2",
		Server:        u.Hostname(),
		Port:          port,
		Password:      u.User.Username(),
		TLS:           true,
		SNI:           firstNonEmpty(q.Get("sni"), u.Hostname()),
		AllowInsecure: q.Get("insecure") == "1" || q.Get("allowInsecure") == "1",
		Obfs:          q.Get("obfs"),
		ObfsPassword:  q.Get("obfs-password"),
	}, nil
}

type clashConfig struct {
	Proxies        []map[string]any          `yaml:"proxies"`
	ProxyProviders map[string]map[string]any `yaml:"proxy-providers"`
}

func parseClashYAML(content string, subID string) ([]model.Node, []string, error) {
	var cfg clashConfig
	if err := yaml.Unmarshal([]byte(content), &cfg); err != nil {
		return nil, nil, err
	}

	var providerURLs []string
	for _, provider := range cfg.ProxyProviders {
		pType := strings.ToLower(anyToString(provider["type"]))
		pURL := strings.TrimSpace(anyToString(provider["url"]))
		if (pType == "" || pType == "http") && (strings.HasPrefix(pURL, "http://") || strings.HasPrefix(pURL, "https://")) {
			providerURLs = append(providerURLs, pURL)
		}
	}

	var nodes []model.Node
	for _, p := range cfg.Proxies {
		proto := strings.ToLower(anyToString(p["type"]))
		switch proto {
		case "ss":
			proto = "shadowsocks"
		case "hy2":
			proto = "hysteria2"
		}
		if proto != "vless" && proto != "vmess" && proto != "trojan" && proto != "shadowsocks" && proto != "hysteria2" {
			continue
		}
		server := anyToString(p["server"])
		port := anyToInt(p["port"])
		name := anyToString(p["name"])
		if server == "" || port <= 0 {
			continue
		}
		if name == "" {
			name = fmt.Sprintf("%s-%s:%d", strings.ToUpper(proto), server, port)
		}

		node := model.Node{
			ID:             makeNodeID(fmt.Sprintf("%s|%s|%d|%s", proto, server, port, name)),
			Name:           name,
			Protocol:       proto,
			Server:         server,
			Port:           port,
			UUID:           anyToString(p["uuid"]),
			Password:       anyToString(p["password"]),
			Method:         anyToString(p["cipher"]),
			AlterID:        anyToInt(p["alterId"]),
			Flow:           anyToString(p["flow"]),
			Network:        defaultString(anyToString(p["network"]), "tcp"),
			TLS:            anyToBool(p["tls"]) || proto == "trojan" || proto == "hysteria2",
			SNI:            firstNonEmpty(anyToString(p["servername"]), anyToString(p["sni"]), server),
			Fingerprint:    anyToString(p["client-fingerprint"]),
			AllowInsecure:  anyToBool(p["skip-cert-verify"]),
			Obfs:           anyToString(p["obfs"]),
			ObfsPassword:   anyToString(p["obfs-password"]),
			SubscriptionID: subID,
		}

		if wsOpts, ok := p["ws-opts"].(map[string]any); ok {
			node.Path = anyToString(wsOpts["path"])
			if headers, ok := wsOpts["headers"].(map[string]any); ok {
				node.Host = anyToString(headers["Host"])
			}
		}
		if grpcOpts, ok := p["grpc-opts"].(map[string]any); ok {
			node.ServiceName = anyToString(grpcOpts["grpc-service-name"])
		}
		if realityOpts, ok := p["reality-opts"].(map[string]any); ok {
			node.RealityPubKey = anyToString(realityOpts["public-key"])
			node.RealityShortID = anyToString(realityOpts["short-id"])
		}
		if alpnRaw, ok := p["alpn"].([]any); ok {
			for _, item := range alpnRaw {
				if s := anyToString(item); s != "" {
					node.ALPN = append(node.ALPN, s)
				}
			}
		}

		nodes = append(nodes, node)
	}
	return nodes, providerURLs, nil
}

type singBoxDoc struct {
	Outbounds []map[string]any `json:"outbounds"`
}

func parseSingBoxJSON(content string, subID string) ([]model.Node, error) {
	var doc singBoxDoc
	if err := json.Unmarshal([]byte(content), &doc); err != nil {
		return nil, err
	}

	var nodes []model.Node
	for _, o := range doc.Outbounds {
		proto := strings.ToLower(anyToString(o["type"]))
		if proto != "vless" && proto != "vmess" && proto != "trojan" && proto != "shadowsocks" && proto != "hysteria2" {
			continue
		}
		server := anyToString(o["server"])
		port := anyToInt(o["server_port"])
		if server == "" || port <= 0 {
			continue
		}
		name := firstNonEmpty(anyToString(o["tag"]), fmt.Sprintf("%s-%s:%d", strings.ToUpper(proto), server, port))

		node := model.Node{
			ID:             makeNodeID(fmt.Sprintf("sb|%s|%s|%d|%s", proto, server, port, name)),
			Name:           name,
			Protocol:       proto,
			Server:         server,
			Port:           port,
			UUID:           anyToString(o["uuid"]),
			Password:       anyToString(o["password"]),
			Method:         firstNonEmpty(anyToString(o["method"]), anyToString(o["security"])),
			AlterID:        anyToInt(o["alter_id"]),
			Flow:           anyToString(o["flow"]),
			Network:        "tcp",
			SubscriptionID: subID,
		}

		if tr, ok := o["transport"].(map[string]any); ok {
			node.Network = defaultString(anyToString(tr["type"]), "tcp")
			node.Path = anyToString(tr["path"])
			node.ServiceName = anyToString(tr["service_name"])
			if headers, ok := tr["headers"].(map[string]any); ok {
				node.Host = anyToString(headers["Host"])
			}
		}

		if tlsObj, ok := o["tls"].(map[string]any); ok {
			node.TLS = anyToBool(tlsObj["enabled"])
			node.SNI = firstNonEmpty(anyToString(tlsObj["server_name"]), server)
			node.AllowInsecure = anyToBool(tlsObj["insecure"])
			if utls, ok := tlsObj["utls"].(map[string]any); ok {
				node.Fingerprint = anyToString(utls["fingerprint"])
			}
			if reality, ok := tlsObj["reality"].(map[string]any); ok {
				node.RealityPubKey = anyToString(reality["public_key"])
				node.RealityShortID = anyToString(reality["short_id"])
			}
		}

		nodes = append(nodes, node)
	}
	return nodes, nil
}

func decodeBase64Flexible(input string) (string, error) {
	cleaned := strings.TrimSpace(input)
	cleaned = strings.ReplaceAll(cleaned, "\n", "")
	cleaned = strings.ReplaceAll(cleaned, "\r", "")

	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	for _, enc := range encodings {
		if b, err := enc.DecodeString(cleaned); err == nil {
			return string(b), nil
		}
	}
	return "", errors.New("base64 decode failed")
}

func unescapeSafe(s string) string {
	if s == "" {
		return ""
	}
	if decoded, err := url.PathUnescape(s); err == nil && decoded != "" {
		return decoded
	}
	if decoded, err := url.QueryUnescape(s); err == nil && decoded != "" {
		return decoded
	}
	return s
}

func defaultString(val, fallback string) string {
	if strings.TrimSpace(val) == "" {
		return fallback
	}
	return val
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func anyToString(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func anyToInt(v any) int {
	switch val := v.(type) {
	case int:
		return val
	case int64:
		return int(val)
	case float64:
		return int(val)
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(val))
		return i
	default:
		return 0
	}
}

func anyToBool(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case string:
		return strings.EqualFold(val, "true") || val == "1"
	case int:
		return val != 0
	default:
		return false
	}
}
