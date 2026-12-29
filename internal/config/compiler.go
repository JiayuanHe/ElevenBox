package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"elevenbox/internal/model"
)

// RuleSetPaths points to local binary .srs files bundled with ElevenBox.
type RuleSetPaths struct {
	GeositeCN string
	GeoipCN   string
}

// CompileOptions configures optional compilation inputs such as rulesets and Clash API authentication.
type CompileOptions struct {
	RuleSets         RuleSetPaths
	ClashAPISecret   string
	ForceTunIPv4Only bool
}

// NodeOutboundTag returns the deterministic sing-box outbound tag for a saved node ID.
func NodeOutboundTag(nodeID string) string {
	return "node-" + nodeID
}

// BuiltinDomainGroup groups built-in direct CN domains by category for both compilation and UI inspection.
type BuiltinDomainGroup struct {
	Category string   `json:"category"`
	Domains  []string `json:"domains"`
}

// BuiltinCNDomainGroups provides a categorized fallback list of major Chinese internet companies and CDNs
// in addition to the full official geosite-cn.srs + geoip-cn.srs binary rulesets.
var BuiltinCNDomainGroups = []BuiltinDomainGroup{
	{
		Category: "大陆顶级域名",
		Domains:  []string{"cn"},
	},
	{
		Category: "腾讯 / QQ / 微信系",
		Domains: []string{
			"qq.com", "qq.com.cn", "qqmail.com", "foxmail.com", "qzone.com", "imqq.com",
			"qqgame.com", "qqopenapp.com", "idqqimg.com", "qlogo.cn", "qplus.com",
			"qpic.cn", "gtimg.com", "gtimg.cn", "myapp.com", "tenpay.com", "weiyun.com",
			"weixin.qq.com", "wechat.com", "servicewechat.com",
			"tencent.com", "tencent-cloud.net", "tencent-cloud.com", "tencentcloudapi.com",
			"tencentyun.com", "tencentcs.com", "tencentcdb.com", "tencentmusic.com", "tencentvideo.com",
			"qcloud.com", "myqcloud.com", "qcloudcdn.com", "qcloudimg.com", "qcloudcos.com", "wegame.com",
			"cdntips.com", "cdntips.net", "smtcdns.com", "smtcdns.net", "spcdntip.com", "spcdntipbak.com",
			"gdtimg.com", "ugdtimg.com", "dnspod.com", "dnspod.net", "dns.pub",
			"tapd.cn", "tapd.com", "sogou.com", "sogoucdn.com", "soso.com", "qidian.com", "yuewen.com",
		},
	},
	{
		Category: "百度系",
		Domains:  []string{"baidu.com", "bdstatic.com", "baidustatic.com", "bcebos.com", "baidubce.com", "bdimg.com", "baidupcs.com", "bcelive.com"},
	},
	{
		Category: "阿里 / 淘宝 / 支付宝系",
		Domains: []string{
			"taobao.com", "tmall.com", "alicdn.com", "aliyun.com", "aliyuncs.com",
			"aliyunpan.com", "alipan.com", "alipay.com", "alipayobjects.com", "alibaba.com",
			"1688.com", "mmstat.com", "amap.com", "gaode.com", "dingtalk.com", "youku.com",
			"cainiao.com", "ele.me", "yuque.com", "quark.cn", "uc.cn",
		},
	},
	{
		Category: "字节跳动系",
		Domains: []string{
			"bytedance.com", "byteimg.com", "bytecdntp.com", "ibytedapm.com",
			"douyin.com", "douyinpic.com", "douyinvod.com", "toutiao.com", "toutiaoimg.com",
			"pstatp.com", "feishu.cn", "feishu.com", "larkoffice.com",
			"volcengine.com", "volces.com", "snssdk.com", "doubao.com", "coze.cn",
		},
	},
	{
		Category: "京东 / 美团 / 拼多多 / 小红书 / 携程 / 快手",
		Domains: []string{
			"jd.com", "360buyimg.com", "jcloudcs.com",
			"meituan.com", "meituan.net", "dianping.com",
			"pinduoduo.com", "yangkeduo.com", "pddpic.com",
			"xiaohongshu.com", "xhscdn.com", "ctrip.com", "trip.com",
			"kuaishou.com", "gifshow.com", "yximgs.com", "kwimgs.com",
		},
	},
	{
		Category: "B站 / 网易 / 知乎 / 微博 / 音视频",
		Domains: []string{
			"bilibili.com", "hdslb.com", "bilivideo.com", "biliapi.net", "b23.tv",
			"163.com", "126.com", "126.net", "netease.com", "ydstatic.com",
			"zhihu.com", "zhimg.com", "weibo.com", "sina.com.cn", "sinaimg.cn",
			"douban.com", "iqiyi.com", "mgtv.com", "kugou.com", "kuwo.cn",
			"ximalaya.com", "xmcdn.com", "xunlei.com",
		},
	},
	{
		Category: "硬件 / 办公 / 开发 / 国内 AI / 银行",
		Domains: []string{
			"mi.com", "xiaomi.com", "xiaomi.net", "huawei.com", "huaweicloud.com", "vivo.com", "oppo.com",
			"wps.cn", "wps.com", "kdocs.cn", "kingsoft.com",
			"csdn.net", "gitee.com", "cnblogs.com", "oschina.net", "coding.net",
			"deepseek.com", "moonshot.cn", "kimi.ai", "zhipuai.cn", "bigmodel.cn", "123pan.com",
			"12306.cn", "cmbchina.com", "icbc.com.cn", "ccb.com", "abchina.com", "boc.cn", "bankcomm.com",
		},
	},
}

// BuiltinCNDomains provides an immediate fallback list of major Chinese internet companies and CDNs
// in addition to the full official geosite-cn.srs + geoip-cn.srs binary rulesets.
var BuiltinCNDomains = flattenBuiltinCNDomains(BuiltinCNDomainGroups)

func flattenBuiltinCNDomains(groups []BuiltinDomainGroup) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, g := range groups {
		for _, d := range g.Domains {
			d = strings.TrimSpace(strings.ToLower(d))
			if d == "" {
				continue
			}
			if _, ok := seen[d]; ok {
				continue
			}
			seen[d] = struct{}{}
			out = append(out, d)
		}
	}
	return out
}

// SanitizeRuleValue normalizes user-pasted URLs/domains like "https://www.baidu.com/" -> "www.baidu.com".
func SanitizeRuleValue(matchType model.RuleMatchType, raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	switch matchType {
	case model.RuleMatchDomainExact, model.RuleMatchDomainSuffix:
		// Strip scheme & path if user pasted a full URL
		if strings.Contains(v, "://") {
			if u, err := url.Parse(v); err == nil && u.Hostname() != "" {
				v = u.Hostname()
			}
		} else if idx := strings.Index(v, "/"); idx > 0 {
			v = v[:idx]
		}
		if host, _, err := net.SplitHostPort(v); err == nil && host != "" {
			v = host
		}
		v = strings.TrimPrefix(v, "*.")
		v = strings.TrimPrefix(v, ".")
		return strings.ToLower(strings.TrimSpace(v))
	case model.RuleMatchDomainKeyword:
		return strings.ToLower(v)
	default:
		return v
	}
}

// CompileSingBox compiles without external ruleset files (uses built-in CN domain list).
func CompileSingBox(state model.AppState, activeNode model.Node) ([]byte, error) {
	return CompileSingBoxWithOptions(state, activeNode, CompileOptions{})
}

// CompileSingBoxWithRuleSets translates ElevenBox's simplified state into a modern sing-box 1.11+ JSON config.
func CompileSingBoxWithRuleSets(state model.AppState, activeNode model.Node, ruleSets RuleSetPaths) ([]byte, error) {
	return CompileSingBoxWithOptions(state, activeNode, CompileOptions{RuleSets: ruleSets})
}

// CompileSingBoxWithOptions compiles ElevenBox state into a sing-box 1.11+ JSON config with hot-switchable
// node selector and clash_mode routing plus optional Clash API secret authentication.
func CompileSingBoxWithOptions(state model.AppState, activeNode model.Node, opts CompileOptions) ([]byte, error) {
	// Project node overrides before compiling so outbound fields and TUN endpoint bypass
	// always use effective values, even when a caller passes raw state.Nodes.
	state.Nodes = state.EffectiveNodes()
	activeNode = state.EffectiveNode(activeNode)
	if activeNode.Server == "" || activeNode.Port <= 0 {
		return nil, errors.New("未选择有效的代理节点")
	}

	activeOutbound, err := buildProxyOutbound(activeNode)
	if err != nil {
		return nil, err
	}
	activeTag := NodeOutboundTag(activeNode.ID)
	activeOutbound["tag"] = activeTag

	nodeOutbounds := []map[string]any{activeOutbound}
	selectorTags := []string{activeTag}
	seenTags := map[string]struct{}{activeTag: {}}

	for _, n := range state.Nodes {
		if n.ID == "" || n.Server == "" || n.Port <= 0 {
			continue
		}
		tag := NodeOutboundTag(n.ID)
		if _, exists := seenTags[tag]; exists {
			continue
		}
		ob, obErr := buildProxyOutbound(n)
		if obErr != nil {
			continue
		}
		ob["tag"] = tag
		seenTags[tag] = struct{}{}
		nodeOutbounds = append(nodeOutbounds, ob)
		selectorTags = append(selectorTags, tag)
	}

	ruleSets := opts.RuleSets
	hasGeositeCN := fileExists(ruleSets.GeositeCN)
	hasGeoipCN := fileExists(ruleSets.GeoipCN)

	listenAddr := "127.0.0.1"
	if state.Settings.AllowLAN {
		listenAddr = "0.0.0.0"
	}

	inbounds := []map[string]any{
		{
			"type":        "mixed",
			"tag":         "mixed-in",
			"listen":      listenAddr,
			"listen_port": state.Settings.MixedPort,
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
		ifName := tunInterfaceName(runtime.GOOS, randBytes)
		octet := int(randBytes[2]%200) + 10
		tunAddr := fmt.Sprintf("172.23.%d.1/30", octet)
		tunAddrs := []string{tunAddr}
		ipv6Mode := state.Settings.ResolvedIPv6Mode()
		if !opts.ForceTunIPv4Only && ipv6Mode != model.IPv6ModeOff {
			tunAddrs = append(tunAddrs, tunIPv6ULA(randBytes))
		}

		tunInbound := map[string]any{
			"type":         "tun",
			"tag":          "tun-in",
			"address":      tunAddrs,
			"mtu":          1400,
			"auto_route":   true,
			"strict_route": state.Settings.TunStrictRoute,
			"stack":        stack,
			"route_exclude_address": []string{
				"10.0.0.0/8",
				"192.168.0.0/16",
				"169.254.0.0/16",
				"fe80::/10",
				"ff00::/8",
			},
		}
		if ifName != "" {
			tunInbound["interface_name"] = ifName
		}
		inbounds = append(inbounds, tunInbound)
	}

	// Collect all proxy server IPs & domains (active node + all saved nodes) so TUN never tunnels
	// proxy traffic or speedtest traffic through another proxy node (prevents TUN double-hop).
	nodeIPCIDRs, nodeDomains := collectNodeEndpoints(activeNode, state.Nodes)

	// Build DNS rules aligned with clash_mode hot-switching, custom whitelist/blacklist & CN bypass.
	dnsRules := []map[string]any{
		{
			"outbound": "any",
			"server":   "dns-direct",
		},
	}
	if len(nodeDomains) > 0 {
		dnsRules = append(dnsRules, map[string]any{
			"domain": nodeDomains,
			"server": "dns-direct",
		})
	}
	dnsRules = append(dnsRules,
		map[string]any{
			"clash_mode": "direct",
			"server":     "dns-direct",
		},
	)

	// Custom direct DNS stays above service routes. Custom proxy DNS sits below them
	// so factory openai.com / github.com proxy rules cannot steal a bound scene.
	dnsRules = append(dnsRules, compileCustomDNSRules(state.Routing.CustomRules, model.RuleActionDirect)...)
	ipv6Mode := state.Settings.ResolvedIPv6Mode()
	blockIPv6 := ipv6Mode == model.IPv6ModeBlock
	if blockIPv6 {
		dnsRules = append(dnsRules, compileProxyAAAAEmptyRules(state)...)
		if state.Settings.TunEnabled {
			dnsRules = append(dnsRules, map[string]any{
				"inbound":       []string{"tun-in"},
				"query_type":    []string{"AAAA"},
				"server":        "dns-empty",
				"disable_cache": true,
			})
		}
	}
	dnsRules = append(dnsRules, compileServiceRouteDNSRules(state)...)
	dnsRules = append(dnsRules, compileCustomDNSRules(state.Routing.CustomRules, model.RuleActionProxy)...)

	dnsRules = append(dnsRules, map[string]any{"clash_mode": "global", "server": "dns-remote"})

	// The fallback for rule mode must be independent of the initial mode.
	isRuleDefaultDirect := state.Routing.RuleFinalAction == "direct"

	if state.Routing.BypassCN && !isRuleDefaultDirect {
		if hasGeositeCN {
			dnsRules = append(dnsRules, map[string]any{
				"rule_set": []string{"geosite-cn"},
				"server":   "dns-direct",
			})
		}
		dnsRules = append(dnsRules, map[string]any{
			"domain_suffix": BuiltinCNDomains,
			"server":        "dns-direct",
		})
	}
	if blockIPv6 {
		dnsRules = append(dnsRules, map[string]any{
			"query_type":    []string{"AAAA"},
			"server":        "dns-empty",
			"disable_cache": true,
		})
	}

	// In TUN mode, avoid "local" OS resolver to prevent Windows TUN -> OS DNS -> TUN recursion loop.
	directDNSAddr := "local"
	if state.Settings.TunEnabled {
		directDNSAddr = "https://223.5.5.5/dns-query"
	}

	dnsStrategy := "prefer_ipv4"
	if blockIPv6 {
		dnsStrategy = "ipv4_only"
	}
	remoteDNS := map[string]any{
		"tag":      "dns-remote",
		"address":  "https://1.1.1.1/dns-query",
		"detour":   "proxy",
		"strategy": dnsStrategy,
	}
	dnsServers := []map[string]any{
		remoteDNS,
		{
			"tag":      "dns-direct",
			"address":  directDNSAddr,
			"detour":   "direct",
			"strategy": dnsStrategy,
		},
	}
	dnsServers = append(dnsServers, compileServiceRouteDNSServers(state)...)
	if blockIPv6 {
		dnsServers = append(dnsServers, map[string]any{
			"tag":     "dns-empty",
			"address": "rcode://success",
		})
	}
	dnsConfig := map[string]any{
		"servers":  dnsServers,
		"rules":    dnsRules,
		"final":    "dns-remote",
		"strategy": dnsStrategy,
	}
	if isRuleDefaultDirect {
		dnsConfig["final"] = "dns-direct"
	}

	// Build modern sing-box 1.11+ routing rules:
	// 1) sniff MUST be the first rule action so TUN & mixed IP connections recover their real domain (SNI/Host)
	//    before matching whitelist/blacklist and CN rules!
	// 2) hijack-dns intercepts DNS requests to the DNS router above.
	routeRules := []map[string]any{
		{
			"action": "sniff",
		},
		{
			"protocol": "dns",
			"action":   "hijack-dns",
		},
	}

	// In TUN mode, always let auxiliary sing-box speedtest processes and direct DoH IP bypass TUN
	// so speedtests measure the real direct link instead of double-hopping through the active node.
	if state.Settings.TunEnabled {
		procNames := []string{"sing-box.exe", "sing-box", "sing-box-1.11.4.exe", "elevenbox-tun.exe", "elevenbox-tun"}
		if customCore := strings.TrimSpace(state.Settings.CorePath); customCore != "" {
			base := filepath.Base(customCore)
			if base != "" && base != "." && base != "sing-box.exe" && base != "sing-box" {
				procNames = append(procNames, base)
			}
		}
		routeRules = append(routeRules, map[string]any{
			"process_name": procNames,
			"outbound":     "direct",
		})
		nodeIPCIDRs = appendUniqueStr(nodeIPCIDRs, "223.5.5.5/32")
	}

	// Always bypass all saved proxy node servers so TUN never loops or double-hops proxy/speedtest traffic.
	if len(nodeIPCIDRs) > 0 {
		routeRules = append(routeRules, map[string]any{
			"ip_cidr":  nodeIPCIDRs,
			"outbound": "direct",
		})
	}
	if len(nodeDomains) > 0 {
		routeRules = append(routeRules, map[string]any{
			"domain":   nodeDomains,
			"outbound": "direct",
		})
	}

	if state.Routing.BypassLAN {
		routeRules = append(routeRules, map[string]any{
			"ip_is_private": true,
			"outbound":      "direct",
		})
	}

	// Hot-switchable clash_mode rules sit right after loop/LAN safety guards so switching
	// between rule / global / direct via Clash API works instantaneously without restarting sing-box.
	routeRules = append(routeRules,
		map[string]any{
			"clash_mode": "direct",
			"outbound":   "direct",
		},
	)

	// Direct and block custom rules stay highest so a scene domain can still be forced direct or rejected.
	routeRules = append(routeRules, compileCustomRouteRules(state.Routing.CustomRules, model.RuleActionDirect, model.RuleActionBlock)...)

	// Block mode rejects remaining IPv6 literals after LAN / direct exclusions so proxy IPv6 cannot leak.
	if blockIPv6 {
		routeRules = append(routeRules, map[string]any{
			"ip_version": 6,
			"action":     "reject",
		})
	}

	sceneOutbounds := compileServiceRouteSelectors(state, selectorTags)
	routeRules = append(routeRules, compileServiceRouteRules(state)...)

	// Custom proxy rules apply only after enabled service routes, so default
	// openai.com / github.com proxy entries cannot hijack a bound scene.
	routeRules = append(routeRules, compileCustomRouteRules(state.Routing.CustomRules, model.RuleActionProxy)...)

	routeRules = append(routeRules, map[string]any{"clash_mode": "global", "outbound": "proxy"})

	// Register embedded official binary rule-sets whenever CN bypass is enabled so hot-switching to rule works seamlessly
	var ruleSetConfigs []map[string]any
	if state.Routing.BypassCN && !isRuleDefaultDirect {
		if hasGeositeCN {
			ruleSetConfigs = append(ruleSetConfigs, map[string]any{
				"tag":    "geosite-cn",
				"type":   "local",
				"format": "binary",
				"path":   ruleSets.GeositeCN,
			})
		}
		if hasGeoipCN {
			ruleSetConfigs = append(ruleSetConfigs, map[string]any{
				"tag":    "geoip-cn",
				"type":   "local",
				"format": "binary",
				"path":   ruleSets.GeoipCN,
			})
		}
	}

	// Built-in ad blocking & comprehensive China direct bypass (official geosite-cn + geoip-cn + major CN domains)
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
	if state.Routing.BypassCN && !isRuleDefaultDirect {
		cnRuleSets := []string{}
		if hasGeositeCN {
			cnRuleSets = append(cnRuleSets, "geosite-cn")
		}
		if hasGeoipCN {
			cnRuleSets = append(cnRuleSets, "geoip-cn")
		}
		if len(cnRuleSets) > 0 {
			routeRules = append(routeRules, map[string]any{
				"rule_set": cnRuleSets,
				"outbound": "direct",
			})
		}
		routeRules = append(routeRules, map[string]any{
			"domain_suffix": BuiltinCNDomains,
			"outbound":      "direct",
		})
	}

	finalOutbound := "proxy"
	if isRuleDefaultDirect {
		finalOutbound = "direct"
	}

	// sing-box only accepts modes referenced by a rule or the initial default.
	routeRules = append(routeRules, map[string]any{"clash_mode": "rule", "outbound": finalOutbound})

	selectorOutbound := map[string]any{
		"type":                        "selector",
		"tag":                         "proxy",
		"outbounds":                   selectorTags,
		"default":                     activeTag,
		"interrupt_exist_connections": false,
	}

	outbounds := make([]map[string]any, 0, len(nodeOutbounds)+2+len(sceneOutbounds))
	outbounds = append(outbounds, selectorOutbound)
	outbounds = append(outbounds, sceneOutbounds...)
	outbounds = append(outbounds, nodeOutbounds...)
	outbounds = append(outbounds, map[string]any{
		"type": "direct",
		"tag":  "direct",
	})

	routeObj := map[string]any{
		"auto_detect_interface": true,
		"find_process":          true,
		"rules":                 routeRules,
		"final":                 finalOutbound,
	}
	if len(ruleSetConfigs) > 0 {
		routeObj["rule_set"] = ruleSetConfigs
	}

	root := map[string]any{
		"log": map[string]any{
			"level":     defaultStr(state.Settings.LogLevel, "info"),
			"timestamp": true,
		},
		"dns":       dnsConfig,
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route":     routeObj,
	}
	if state.Settings.ClashAPIPort > 0 {
		clashAPICfg := map[string]any{
			"external_controller": fmt.Sprintf("127.0.0.1:%d", state.Settings.ClashAPIPort),
			"default_mode":        defaultStr(string(state.Routing.Mode), string(model.RoutingModeRule)),
		}
		if strings.TrimSpace(opts.ClashAPISecret) != "" {
			clashAPICfg["secret"] = opts.ClashAPISecret
		}
		root["experimental"] = map[string]any{
			"clash_api": clashAPICfg,
		}
	}

	return json.MarshalIndent(root, "", "  ")
}

// RouteSimulation is the detailed result of a domain route prediction.
type RouteSimulation struct {
	Action      string
	Reason      string
	ServiceID   string
	ServiceName string
	NodeName    string
}

// SimulateDomainRoute predicts how a domain will be routed under the current RoutingConfig.
func SimulateDomainRoute(cfg model.RoutingConfig, rawInput string) (action string, reason string) {
	sim := SimulateDomainRouteWithNodes(cfg, nil, "", rawInput)
	return sim.Action, sim.Reason
}

// SimulateDomainRouteWithNodes predicts routing and reports the matched service and target node.
func SimulateDomainRouteWithNodes(cfg model.RoutingConfig, nodes []model.Node, selectedNodeID, rawInput string) RouteSimulation {
	domain := SanitizeRuleValue(model.RuleMatchDomainExact, rawInput)
	if domain == "" {
		return RouteSimulation{Action: "unknown", Reason: "请输入有效域名"}
	}
	if cfg.Mode == model.RoutingModeDirect {
		return RouteSimulation{Action: "direct", Reason: "当前处于「仅直连」模式"}
	}

	// 1. Custom direct / block rules stay highest.
	if sim, ok := matchCustomDomainRule(cfg.CustomRules, domain, model.RuleActionDirect, model.RuleActionBlock); ok {
		return sim
	}

	if route, preset, ok := MatchServicePreset(cfg.ServiceRoutes, domain); ok {
		nodeName := selectedNodeName(nodes, selectedNodeID)
		if bound, found := NodeByID(nodes, route.NodeID); found && bound.Name != "" {
			nodeName = bound.Name
		} else if route.NodeID != "" && route.NodeName != "" {
			nodeName = route.NodeName + "（已回退默认节点）"
		}
		reason := fmt.Sprintf("专属线路 %s · 命中「%s」→ 出口：%s", domain, preset.Name, nodeName)
		return RouteSimulation{
			Action:      "proxy",
			Reason:      reason,
			ServiceID:   preset.ID,
			ServiceName: preset.Name,
			NodeName:    nodeName,
		}
	}

	// 2. Custom proxy rules apply only after enabled service routes.
	if sim, ok := matchCustomDomainRule(cfg.CustomRules, domain, model.RuleActionProxy); ok {
		return sim
	}

	if cfg.Mode == model.RoutingModeGlobal {
		return RouteSimulation{Action: "proxy", Reason: "当前处于「全局代理」模式（仅白名单直连）"}
	}

	if cfg.Mode == model.RoutingModeRule && cfg.RuleFinalAction == "direct" {
		return RouteSimulation{Action: "direct", Reason: "智能分流当前为「默认直连」，未命中黑名单，自动直连"}
	}

	// 2. Built-in CN major domains & .cn check
	if cfg.BypassCN {
		for _, suffix := range BuiltinCNDomains {
			if domain == suffix || strings.HasSuffix(domain, "."+suffix) {
				return RouteSimulation{Action: "direct", Reason: fmt.Sprintf("命中内置国内大厂/CN 规则集（%s），自动直连不走代理", suffix)}
			}
		}
	}

	return RouteSimulation{Action: "proxy", Reason: "未命中白名单或国内直连规则，默认走代理节点"}
}

func selectedNodeName(nodes []model.Node, selectedNodeID string) string {
	if node, ok := NodeByID(nodes, selectedNodeID); ok && node.Name != "" {
		return node.Name
	}
	return "默认主节点"
}

func actionWanted(action model.RuleAction, wanted []model.RuleAction) bool {
	for _, item := range wanted {
		if action == item {
			return true
		}
	}
	return false
}

func compileCustomDNSRules(rules []model.RoutingRule, action model.RuleAction) []map[string]any {
	var out []map[string]any
	server := "dns-direct"
	if action == model.RuleActionProxy {
		server = "dns-remote"
	}
	for _, r := range rules {
		if !r.Enabled || r.Action != action {
			continue
		}
		val := SanitizeRuleValue(r.MatchType, r.Value)
		if val == "" {
			continue
		}
		switch r.MatchType {
		case model.RuleMatchDomainExact:
			out = append(out, map[string]any{"domain": []string{val}, "server": server})
		case model.RuleMatchDomainSuffix:
			out = append(out, map[string]any{"domain_suffix": []string{val}, "server": server})
		case model.RuleMatchDomainKeyword:
			out = append(out, map[string]any{"domain_keyword": []string{val}, "server": server})
		}
	}
	return out
}

func compileCustomRouteRules(rules []model.RoutingRule, actions ...model.RuleAction) []map[string]any {
	var out []map[string]any
	for _, r := range rules {
		if !r.Enabled || !actionWanted(r.Action, actions) {
			continue
		}
		val := SanitizeRuleValue(r.MatchType, r.Value)
		if val == "" {
			continue
		}
		entry := map[string]any{}
		switch r.MatchType {
		case model.RuleMatchDomainExact:
			entry["domain"] = []string{val}
		case model.RuleMatchDomainSuffix:
			entry["domain_suffix"] = []string{val}
		case model.RuleMatchDomainKeyword:
			entry["domain_keyword"] = []string{val}
		case model.RuleMatchIPCIDR:
			entry["ip_cidr"] = []string{val}
		case model.RuleMatchProcessName:
			entry["process_name"] = []string{val}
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
		out = append(out, entry)
	}
	return out
}

func matchCustomDomainRule(rules []model.RoutingRule, domain string, actions ...model.RuleAction) (RouteSimulation, bool) {
	for _, r := range rules {
		if !r.Enabled || !actionWanted(r.Action, actions) {
			continue
		}
		val := SanitizeRuleValue(r.MatchType, r.Value)
		if val == "" {
			continue
		}
		matched := false
		switch r.MatchType {
		case model.RuleMatchDomainExact:
			matched = domain == val
		case model.RuleMatchDomainSuffix:
			matched = domain == val || strings.HasSuffix(domain, "."+val)
		case model.RuleMatchDomainKeyword:
			matched = strings.Contains(domain, val)
		}
		if !matched {
			continue
		}
		switch r.Action {
		case model.RuleActionDirect:
			return RouteSimulation{Action: "direct", Reason: fmt.Sprintf("命中自定义白名单（%s: %s）", r.MatchType, val)}, true
		case model.RuleActionProxy:
			return RouteSimulation{Action: "proxy", Reason: fmt.Sprintf("命中自定义黑名单（%s: %s）", r.MatchType, val)}, true
		case model.RuleActionBlock:
			return RouteSimulation{Action: "block", Reason: fmt.Sprintf("命中自定义拦截规则（%s: %s）", r.MatchType, val)}, true
		}
	}
	return RouteSimulation{}, false
}

func serviceRouteBound(state model.AppState, route model.ServiceRouteRule) bool {
	if !route.Enabled || strings.TrimSpace(route.NodeID) == "" {
		return false
	}
	_, found := NodeByID(state.Nodes, route.NodeID)
	return found
}

func compileServiceRouteRules(state model.AppState) []map[string]any {
	var rules []map[string]any
	for _, route := range OrderedServiceRoutes(state.Routing.ServiceRoutes) {
		if !route.Enabled {
			continue
		}
		preset, ok := LookupServicePreset(route.ServiceID)
		if !ok || len(preset.Domains) == 0 {
			continue
		}
		outbound := "proxy"
		if serviceRouteBound(state, route) {
			outbound = ServiceSceneTag(preset.ID)
		}
		rules = append(rules, map[string]any{
			"domain_suffix": append([]string{}, preset.Domains...),
			"outbound":      outbound,
		})
	}
	return rules
}

func compileServiceRouteDNSServers(state model.AppState) []map[string]any {
	var servers []map[string]any
	seen := map[string]struct{}{}
	for _, route := range OrderedServiceRoutes(state.Routing.ServiceRoutes) {
		if !serviceRouteBound(state, route) {
			continue
		}
		preset, ok := LookupServicePreset(route.ServiceID)
		if !ok {
			continue
		}
		tag := ServiceSceneDNSTag(preset.ID)
		if _, exists := seen[tag]; exists {
			continue
		}
		seen[tag] = struct{}{}
		server := map[string]any{
			"tag":     tag,
			"address": "https://1.1.1.1/dns-query",
			"detour":  ServiceSceneTag(preset.ID),
		}
		if state.Settings.ResolvedIPv6Mode() == model.IPv6ModeBlock {
			server["strategy"] = "ipv4_only"
		} else {
			server["strategy"] = "prefer_ipv4"
		}
		servers = append(servers, server)
	}
	return servers
}

func compileServiceRouteDNSRules(state model.AppState) []map[string]any {
	var rules []map[string]any
	for _, route := range OrderedServiceRoutes(state.Routing.ServiceRoutes) {
		if !route.Enabled {
			continue
		}
		preset, ok := LookupServicePreset(route.ServiceID)
		if !ok || len(preset.Domains) == 0 {
			continue
		}
		server := "dns-remote"
		if serviceRouteBound(state, route) {
			server = ServiceSceneDNSTag(preset.ID)
		}
		rules = append(rules, map[string]any{
			"domain_suffix": append([]string{}, preset.Domains...),
			"server":        server,
		})
	}
	return rules
}

func compileServiceRouteSelectors(state model.AppState, selectorTags []string) []map[string]any {
	var out []map[string]any
	members := append([]string{"proxy"}, selectorTags...)
	seen := map[string]struct{}{}
	for _, route := range OrderedServiceRoutes(state.Routing.ServiceRoutes) {
		if !serviceRouteBound(state, route) {
			continue
		}
		preset, ok := LookupServicePreset(route.ServiceID)
		if !ok {
			continue
		}
		tag := ServiceSceneTag(preset.ID)
		if _, exists := seen[tag]; exists {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, map[string]any{
			"type":                        "selector",
			"tag":                         tag,
			"outbounds":                   members,
			"default":                     NodeOutboundTag(route.NodeID),
			"interrupt_exist_connections": true,
		})
	}
	return out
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
	rules := make([]map[string]any, 0, len(nodes)+1)
	rules = append(rules, map[string]any{"action": "sniff"})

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
			"type":        "mixed",
			"tag":         inTag,
			"listen":      "127.0.0.1",
			"listen_port": port,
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
					"tag":     "dns-direct",
					"address": "https://223.5.5.5/dns-query",
					"detour":  "direct",
				},
				{
					"tag":     "dns-local",
					"address": "local",
					"detour":  "direct",
				},
			},
			"final":    "dns-direct",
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

func collectNodeEndpoints(active model.Node, all []model.Node) (ipCIDRs []string, domains []string) {
	seenIP := make(map[string]struct{})
	seenDom := make(map[string]struct{})

	add := func(raw string) {
		host := strings.TrimSpace(raw)
		if host == "" {
			return
		}
		if ip := net.ParseIP(host); ip != nil {
			cidr := host + "/32"
			if ip.To4() == nil {
				cidr = host + "/128"
			}
			if _, ok := seenIP[cidr]; !ok {
				seenIP[cidr] = struct{}{}
				ipCIDRs = append(ipCIDRs, cidr)
			}
			return
		}
		lower := strings.ToLower(host)
		if _, ok := seenDom[lower]; !ok {
			seenDom[lower] = struct{}{}
			domains = append(domains, lower)
		}
	}

	add(active.Server)
	for _, n := range all {
		add(n.Server)
	}
	return ipCIDRs, domains
}

func appendUniqueStr(list []string, item string) []string {
	for _, v := range list {
		if v == item {
			return list
		}
	}
	return append(list, item)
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

func fileExists(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func defaultStr(v, fb string) string {
	if strings.TrimSpace(v) == "" {
		return fb
	}
	return v
}

func tunIPv6ULA(randBytes [3]byte) string {
	return fmt.Sprintf("fdfe:dcba:9876:%02x%02x::1/126", randBytes[0], randBytes[1])
}

func compileProxyAAAAEmptyRules(state model.AppState) []map[string]any {
	var rules []map[string]any
	emptyAAAA := func(match map[string]any) map[string]any {
		rule := map[string]any{
			"query_type":    []string{"AAAA"},
			"server":        "dns-empty",
			"disable_cache": true,
		}
		for key, value := range match {
			rule[key] = value
		}
		return rule
	}
	for _, route := range OrderedServiceRoutes(state.Routing.ServiceRoutes) {
		if !route.Enabled {
			continue
		}
		preset, ok := LookupServicePreset(route.ServiceID)
		if !ok || len(preset.Domains) == 0 {
			continue
		}
		rules = append(rules, emptyAAAA(map[string]any{
			"domain_suffix": append([]string{}, preset.Domains...),
		}))
	}
	for _, r := range state.Routing.CustomRules {
		if !r.Enabled || r.Action != model.RuleActionProxy {
			continue
		}
		val := SanitizeRuleValue(r.MatchType, r.Value)
		if val == "" {
			continue
		}
		switch r.MatchType {
		case model.RuleMatchDomainExact:
			rules = append(rules, emptyAAAA(map[string]any{"domain": []string{val}}))
		case model.RuleMatchDomainSuffix:
			rules = append(rules, emptyAAAA(map[string]any{"domain_suffix": []string{val}}))
		case model.RuleMatchDomainKeyword:
			rules = append(rules, emptyAAAA(map[string]any{"domain_keyword": []string{val}}))
		}
	}
	return rules
}

func tunInterfaceName(goos string, randBytes [3]byte) string {
	if goos == "darwin" {
		// macOS kernel requires utun[0-9]* and rejects arbitrary names; leaving it empty lets sing-box pick a free utunX.
		return ""
	}
	return "eb-tun-" + hex.EncodeToString(randBytes[:2])
}
