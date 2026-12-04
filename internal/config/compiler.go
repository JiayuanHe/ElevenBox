package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"elevenbox/internal/model"
)

// CompileSingBox translates ElevenBox's simplified state into a safe, modern sing-box JSON config.
func CompileSingBox(state model.AppState, activeNode model.Node) ([]byte, error) {
	if activeNode.Server == "" || activeNode.Port <= 0 {
		return nil, errors.New("未选择有效的代理节点")
	}

	proxyOutbound, err := buildProxyOutbound(activeNode)
	if err != nil {
		return nil, err
	}

	listenAddr := "127.0.0.1"
	if state.Settings.AllowLAN {
		listenAddr = "0.0.0.0"
	}

	inbounds := []map[string]any{
		{
			"type":                     "mixed",
			"tag":                      "mixed-in",
			"listen":                   listenAddr,
			"listen_port":              state.Settings.MixedPort,
			"sniff":                    true,
			"sniff_override_destination": false,
		},
	}

	// Safe TUN configuration designed to prevent routing loops, stale adapter collisions, and DNS deadlocks.
	if state.Settings.TunEnabled {
		stack := state.Settings.TunStack
		if stack == "" {
			stack = "gvisor"
		}
		var randBytes [3]byte
		_, _ = rand.Read(randBytes[:])
		ifName := "eb-tun-" + hex.EncodeToString(randBytes[:2])
		// Pick a fresh /30 subnet in 172.23.x.1/30 (avoids Clash/v2rayN default 172.18/172.19 collisions)
		octet := int(randBytes[2]%200) + 10
		tunAddr := fmt.Sprintf("172.23.%d.1/30", octet)

		tunInbound := map[string]any{
			"type":           "tun",
			"tag":            "tun-in",
			"interface_name": ifName,
			"address":        []string{tunAddr},
			"mtu":            1400,
			"auto_route":     true,
			"strict_route":   state.Settings.TunStrictRoute,
			"stack":          stack,
			"sniff":          true,
			"route_exclude_address": []string{
				"10.0.0.0/8",
				"192.168.0.0/16",
				"169.254.0.0/16",
			},
		}
		inbounds = append(inbounds, tunInbound)
	}

	// DNS configuration: isolate proxy server domain resolution to direct DNS to avoid bootstrap deadlock.
	dnsRules := []map[string]any{
		{
			"outbound": "any",
			"server":   "dns-direct",
		},
	}
	if state.Routing.Mode == model.RoutingModeRule && state.Routing.BypassCN {
		dnsRules = append(dnsRules, map[string]any{
			"domain_suffix": []string{".cn", "baidu.com", "qq.com", "taobao.com", "jd.com", "aliyun.com", "bilibili.com", "zhihu.com", "163.com", "weixin.qq.com"},
			"server":        "dns-direct",
		})
	}

	// In TUN mode, avoid "local" OS resolver to prevent Windows TUN -> OS DNS -> TUN recursion loop.
	// Use IP-based DoH over TCP 443 so it bypasses UDP/53 blocks and resolves cleanly via physical NIC.
	directDNSAddr := "local"
	if state.Settings.TunEnabled {
		directDNSAddr = "https://223.5.5.5/dns-query"
	}

	dnsConfig := map[string]any{
		"servers": []map[string]any{
			{
				"tag":     "dns-remote",
				"address": "https://1.1.1.1/dns-query",
				"detour":  "proxy",
			},
			{
				"tag":     "dns-direct",
				"address": directDNSAddr,
				"detour":  "direct",
			},
		},
		"rules":    dnsRules,
		"final":    "dns-remote",
		"strategy": "prefer_ipv4",
	}
	if state.Routing.Mode == model.RoutingModeDirect {
		dnsConfig["final"] = "dns-direct"
	}

	// Build routing rules
	routeRules := []map[string]any{
		{
			"protocol": "dns",
			"action":   "hijack-dns",
		},
	}

	// Always bypass the proxy server itself so TUN never loops proxy traffic back into TUN
	if ip := net.ParseIP(activeNode.Server); ip != nil {
		cidr := activeNode.Server + "/32"
		if ip.To4() == nil {
			cidr = activeNode.Server + "/128"
		}
		routeRules = append(routeRules, map[string]any{
			"ip_cidr":  []string{cidr},
			"outbound": "direct",
		})
	} else {
		routeRules = append(routeRules, map[string]any{
			"domain":   []string{activeNode.Server},
			"outbound": "direct",
		})
	}

	if state.Routing.BypassLAN {
		routeRules = append(routeRules, map[string]any{
			"ip_is_private": true,
			"outbound":      "direct",
		})
	}

	// Compile user-defined whitelist / blacklist / block rules
	if state.Routing.Mode != model.RoutingModeDirect {
		for _, r := range state.Routing.CustomRules {
			if !r.Enabled || strings.TrimSpace(r.Value) == "" {
				continue
			}
			entry := map[string]any{}
			switch r.MatchType {
			case model.RuleMatchDomainExact:
				entry["domain"] = []string{strings.TrimSpace(r.Value)}
			case model.RuleMatchDomainSuffix:
				entry["domain_suffix"] = []string{strings.TrimSpace(r.Value)}
			case model.RuleMatchDomainKeyword:
				entry["domain_keyword"] = []string{strings.TrimSpace(r.Value)}
			case model.RuleMatchIPCIDR:
				entry["ip_cidr"] = []string{strings.TrimSpace(r.Value)}
			case model.RuleMatchProcessName:
				entry["process_name"] = []string{strings.TrimSpace(r.Value)}
			default:
				continue
			}

			switch r.Action {
			case model.RuleActionDirect:
				entry["outbound"] = "direct"
			case model.RuleActionProxy:
				entry["outbound"] = "proxy"
			case model.RuleActionBlock:
				entry["action"] = "reject"
			default:
				continue
			}
			routeRules = append(routeRules, entry)
		}
	}

	// Lightweight built-in ad block & CN bypass rules (works offline without broken geoip downloads)
	if state.Routing.Mode == model.RoutingModeRule {
		if state.Routing.BlockAds {
			routeRules = append(routeRules, map[string]any{
				"domain_suffix": []string{
					"doubleclick.net",
					"googlesyndication.com",
					"googleadservices.com",
					"adservice.google.com",
					"cpro.baidu.com",
					"pos.baidu.com",
				},
				"action": "reject",
			})
		}
		if state.Routing.BypassCN {
			routeRules = append(routeRules, map[string]any{
				"domain_suffix": []string{
					".cn",
					"baidu.com",
					"qq.com",
					"weixin.qq.com",
					"taobao.com",
					"tmall.com",
					"jd.com",
					"aliyun.com",
					"aliyuncs.com",
					"bilibili.com",
					"zhihu.com",
					"163.com",
					"126.com",
					"weibo.com",
					"douyin.com",
					"toutiao.com",
					"mi.com",
					"huawei.com",
					"feishu.cn",
					"dingtalk.com",
				},
				"outbound": "direct",
			})
		}
	}

	finalOutbound := "proxy"
	if state.Routing.Mode == model.RoutingModeDirect {
		finalOutbound = "direct"
	}

	outbounds := []map[string]any{
		proxyOutbound,
		{
			"type": "direct",
			"tag":  "direct",
		},
	}

	root := map[string]any{
		"log": map[string]any{
			"level":     defaultStr(state.Settings.LogLevel, "info"),
			"timestamp": true,
		},
		"dns":       dnsConfig,
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route": map[string]any{
			"auto_detect_interface": true,
			"rules":                 routeRules,
			"final":                 finalOutbound,
		},
	}
	if state.Settings.ClashAPIPort > 0 {
		root["experimental"] = map[string]any{
			"clash_api": map[string]any{
				"external_controller": fmt.Sprintf("127.0.0.1:%d", state.Settings.ClashAPIPort),
			},
		}
	}

	return json.MarshalIndent(root, "", "  ")
}

func buildProxyOutbound(n model.Node) (map[string]any, error) {
	out := map[string]any{
		"tag":         "proxy",
		"server":      n.Server,
		"server_port": n.Port,
	}

	switch strings.ToLower(n.Protocol) {
	case "vless":
		out["type"] = "vless"
		out["uuid"] = n.UUID
		if n.Flow != "" {
			out["flow"] = n.Flow
		}
	case "vmess":
		out["type"] = "vmess"
		out["uuid"] = n.UUID
		out["security"] = defaultStr(n.Method, "auto")
		out["alter_id"] = n.AlterID
	case "trojan":
		out["type"] = "trojan"
		out["password"] = n.Password
	case "shadowsocks":
		out["type"] = "shadowsocks"
		out["method"] = n.Method
		out["password"] = n.Password
	case "hysteria2":
		out["type"] = "hysteria2"
		out["password"] = n.Password
		if n.Obfs != "" {
			out["obfs"] = map[string]any{
				"type":     n.Obfs,
				"password": n.ObfsPassword,
			}
		}
	default:
		return nil, fmt.Errorf("暂不支持的协议类型: %s", n.Protocol)
	}

	// Transport layer
	switch strings.ToLower(n.Network) {
	case "ws":
		wsPath, maxED := splitWebSocketEarlyData(defaultStr(n.Path, "/"))
		transport := map[string]any{
			"type": "ws",
			"path": wsPath,
		}
		if maxED > 0 {
			transport["max_early_data"] = maxED
			transport["early_data_header_name"] = "Sec-WebSocket-Protocol"
		}
		if n.Host != "" {
			transport["headers"] = map[string]any{"Host": n.Host}
		}
		out["transport"] = transport
	case "grpc":
		out["transport"] = map[string]any{
			"type":         "grpc",
			"service_name": n.ServiceName,
		}
	case "h2", "http":
		transport := map[string]any{
			"type": "http",
			"path": defaultStr(n.Path, "/"),
		}
		if n.Host != "" {
			transport["host"] = []string{n.Host}
		}
		out["transport"] = transport
	}

	// TLS / Reality
	if n.TLS || n.RealityPubKey != "" {
		tlsCfg := map[string]any{
			"enabled":     true,
			"server_name": defaultStr(n.SNI, n.Server),
			"insecure":    n.AllowInsecure,
		}
		if len(n.ALPN) > 0 {
			tlsCfg["alpn"] = n.ALPN
		}
		if n.Fingerprint != "" {
			tlsCfg["utls"] = map[string]any{
				"enabled":     true,
				"fingerprint": n.Fingerprint,
			}
		}
		if n.RealityPubKey != "" {
			tlsCfg["reality"] = map[string]any{
				"enabled":    true,
				"public_key": n.RealityPubKey,
				"short_id":   n.RealityShortID,
			}
		}
		out["tls"] = tlsCfg
	}

	return out, nil
}

// CompileSpeedTestBatch builds a single sing-box config with one dedicated local mixed inbound
// per node so all nodes can be tested concurrently or sequentially with only ONE process startup.
func CompileSpeedTestBatch(nodes []model.Node, ports map[string]int) ([]byte, error) {
	inbounds := make([]map[string]any, 0, len(nodes))
	outbounds := make([]map[string]any, 0, len(nodes)+1)
	rules := make([]map[string]any, 0, len(nodes))

	for i, n := range nodes {
		port, ok := ports[n.ID]
		if !ok || port <= 0 {
			continue
		}
		out, err := buildProxyOutbound(n)
		if err != nil {
			continue
		}
		inTag := fmt.Sprintf("in-%d", i)
		outTag := fmt.Sprintf("out-%d", i)
		out["tag"] = outTag

		inbounds = append(inbounds, map[string]any{
			"type":                       "mixed",
			"tag":                        inTag,
			"listen":                     "127.0.0.1",
			"listen_port":                port,
			"sniff":                      true,
			"sniff_override_destination": false,
		})
		outbounds = append(outbounds, out)
		rules = append(rules, map[string]any{
			"inbound":  []string{inTag},
			"outbound": outTag,
		})
	}

	if len(inbounds) == 0 {
		return nil, errors.New("没有可供测速的有效节点")
	}

	outbounds = append(outbounds, map[string]any{
		"type": "direct",
		"tag":  "direct",
	})

	root := map[string]any{
		"log": map[string]any{
			"level": "error",
		},
		"dns": map[string]any{
			"servers": []map[string]any{
				{
					"tag":     "dns-local",
					"address": "local",
					"detour":  "direct",
				},
			},
			"final":    "dns-local",
			"strategy": "prefer_ipv4",
		},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route": map[string]any{
			"auto_detect_interface": true,
			"rules":                 rules,
			"final":                 "direct",
		},
	}

	return json.Marshal(root)
}

func splitWebSocketEarlyData(rawPath string) (string, int) {
	u, err := url.Parse(rawPath)
	if err != nil {
		return rawPath, 0
	}
	q := u.Query()
	edStr := q.Get("ed")
	if edStr == "" {
		return rawPath, 0
	}
	edVal, err := strconv.Atoi(edStr)
	if err != nil || edVal <= 0 {
		return rawPath, 0
	}
	q.Del("ed")
	u.RawQuery = q.Encode()
	cleaned := u.String()
	if cleaned == "" {
		cleaned = "/"
	}
	return cleaned, edVal
}

func defaultStr(v, fb string) string {
	if strings.TrimSpace(v) == "" {
		return fb
	}
	return v
}
