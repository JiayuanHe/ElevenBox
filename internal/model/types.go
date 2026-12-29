package model

import (
	"encoding/json"
	"strings"
	"time"
)

// RoutingMode defines the high-level traffic routing preset.
type RoutingMode string

const (
	RoutingModeRule   RoutingMode = "rule"   // 智能分流
	RoutingModeGlobal RoutingMode = "global" // 全局代理
	RoutingModeDirect RoutingMode = "direct" // 仅直连
)

// RuleAction defines what happens when a routing rule matches.
type RuleAction string

const (
	RuleActionProxy  RuleAction = "proxy"
	RuleActionDirect RuleAction = "direct"
	RuleActionBlock  RuleAction = "block"
)

// RuleMatchType defines how a custom rule matches traffic.
type RuleMatchType string

const (
	RuleMatchDomainSuffix  RuleMatchType = "domain_suffix"
	RuleMatchDomainKeyword RuleMatchType = "domain_keyword"
	RuleMatchDomainExact   RuleMatchType = "domain"
	RuleMatchIPCIDR        RuleMatchType = "ip_cidr"
	RuleMatchProcessName   RuleMatchType = "process_name"
)

// Node represents a normalized proxy server node.
type Node struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Protocol       string            `json:"protocol"` // vless, vmess, trojan, shadowsocks, hysteria2
	Server         string            `json:"server"`
	Port           int               `json:"port"`
	UUID           string            `json:"uuid,omitempty"`
	Password       string            `json:"password,omitempty"`
	Method         string            `json:"method,omitempty"` // shadowsocks cipher or vmess security
	AlterID        int               `json:"alterId,omitempty"`
	Flow           string            `json:"flow,omitempty"`    // xtls-rprx-vision
	Network        string            `json:"network,omitempty"` // tcp, ws, grpc, h2
	Path           string            `json:"path,omitempty"`
	Host           string            `json:"host,omitempty"`
	ServiceName    string            `json:"serviceName,omitempty"`
	TLS            bool              `json:"tls"`
	SNI            string            `json:"sni,omitempty"`
	Fingerprint    string            `json:"fingerprint,omitempty"`
	RealityPubKey  string            `json:"realityPubKey,omitempty"`
	RealityShortID string            `json:"realityShortId,omitempty"`
	AllowInsecure  bool              `json:"allowInsecure,omitempty"`
	ALPN           []string          `json:"alpn,omitempty"`
	Obfs           string            `json:"obfs,omitempty"`
	ObfsPassword   string            `json:"obfsPassword,omitempty"`
	SubscriptionID string            `json:"subscriptionId,omitempty"`
	GroupName      string            `json:"groupName,omitempty"`
	Pinned         bool              `json:"pinned,omitempty"`
	LatencyMs      int               `json:"latencyMs"` // -1 = unreachable, 0 = untested
	SpeedBps       int64             `json:"speedBps"`  // -1 = failed, 0 = untested, >0 = bytes/sec
	Extra          map[string]string `json:"extra,omitempty"`
}

// Subscription represents a remote or imported node group.
type Subscription struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	URL          string    `json:"url"`
	UpdatedAt    time.Time `json:"updatedAt"`
	NodeCount    int       `json:"nodeCount"`
	UsedUpload   int64     `json:"usedUpload,omitempty"`
	UsedDownload int64     `json:"usedDownload,omitempty"`
	TotalTraffic int64     `json:"totalTraffic,omitempty"`
	ExpireAt     int64     `json:"expireAt,omitempty"` // Unix timestamp in seconds; 0 = unlimited/unknown
}

// RoutingRule represents a single user-friendly routing rule (whitelist/blacklist/block).
type RoutingRule struct {
	ID        string        `json:"id"`
	Enabled   bool          `json:"enabled"`
	MatchType RuleMatchType `json:"matchType"`
	Value     string        `json:"value"`
	Action    RuleAction    `json:"action"`
	Note      string        `json:"note,omitempty"`
}

// ServiceRouteRule binds one builtin service preset to an optional outbound node.
// Empty NodeID means the route follows the current default proxy selector.
type ServiceRouteRule struct {
	ServiceID      string `json:"serviceId"`
	NodeID         string `json:"nodeId"`
	NodeName       string `json:"nodeName,omitempty"`
	SubscriptionID string `json:"subscriptionId,omitempty"`
	Enabled        bool   `json:"enabled"`
}

// UnmarshalJSON defaults a missing enabled flag to true so older or partial
// payloads keep the route active unless the user explicitly turns it off.
func (r *ServiceRouteRule) UnmarshalJSON(data []byte) error {
	var raw struct {
		ServiceID      string `json:"serviceId"`
		NodeID         string `json:"nodeId"`
		NodeName       string `json:"nodeName,omitempty"`
		SubscriptionID string `json:"subscriptionId,omitempty"`
		Enabled        *bool  `json:"enabled"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	r.ServiceID = raw.ServiceID
	r.NodeID = raw.NodeID
	r.NodeName = raw.NodeName
	r.SubscriptionID = raw.SubscriptionID
	r.Enabled = true
	if raw.Enabled != nil {
		r.Enabled = *raw.Enabled
	}
	return nil
}

// RoutingConfig holds user-friendly routing preferences without exposing raw JSON.
type RoutingConfig struct {
	Mode            RoutingMode        `json:"mode"`
	RuleFinalAction string             `json:"ruleFinalAction,omitempty"` // "proxy" (default) or "direct" (only blacklist uses proxy)
	BypassLAN       bool               `json:"bypassLan"`
	BypassCN        bool               `json:"bypassCn"`
	BlockAds        bool               `json:"blockAds"`
	CustomRules     []RoutingRule      `json:"customRules"`
	ServiceRoutes   []ServiceRouteRule `json:"serviceRoutes,omitempty"`
}

// AppSettings holds runtime and safety settings.
type HotkeySettings struct {
	ToggleConnect    string `json:"toggleConnect,omitempty"`
	CycleRoutingMode string `json:"cycleRoutingMode,omitempty"`
}

// NormalizeAccentColor converges accentColor to the 3 supported palettes
// ("swiss" | "glacier" | "emerald"), mapping legacy values safely.
func NormalizeAccentColor(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "emerald":
		return "emerald"
	case "glacier", "sky", "indigo":
		return "glacier"
	default:
		return "swiss"
	}
}

type AppSettings struct {
	AccentColor          string          `json:"accentColor,omitempty"`
	ReducedMotion        string          `json:"reducedMotion,omitempty"`
	Hotkeys              *HotkeySettings `json:"hotkeys,omitempty"`
	AutoProbeExitInfo    *bool           `json:"autoProbeExitInfo,omitempty"`
	AssociateClashScheme bool            `json:"associateClashScheme,omitempty"`

	MixedPort          int    `json:"mixedPort"`
	ClashAPIPort       int    `json:"clashApiPort"`
	SystemProxy        bool   `json:"systemProxy"`
	TunEnabled         bool   `json:"tunEnabled"`
	TunStack           string `json:"tunStack"` // gvisor, mixed, system
	TunStrictRoute     bool   `json:"tunStrictRoute"`
	ProxyIPv6          *bool  `json:"proxyIPv6,omitempty"` // 旧版代理 IPv6 开关，仅兼容读取
	IPv6Mode           string `json:"ipv6Mode,omitempty"`  // block / proxy / off；缺省 block
	AutoHealthCheck    bool   `json:"autoHealthCheck"`     // 防断网健康自检
	AutoRollback       bool   `json:"autoRollback"`        // 自检失败自动回滚网络
	AutoFailover       bool   `json:"autoFailover"`        // 运行中节点掉线自动故障转移
	AutoSelectBest     bool   `json:"autoSelectBest"`      // 启动时自动选择延迟最低节点
	MinimizeToTray     bool   `json:"minimizeToTray"`      // 点击关闭按钮最小化到系统托盘后台运行
	AutoStart          bool   `json:"autoStart"`           // Windows 开机自动启动
	AutoConnectOnStart bool   `json:"autoConnectOnStart"`  // 软件启动时自动连接代理
	AutoCheckUpdate    bool   `json:"autoCheckUpdate"`     // 启动时自动检查 GitHub 更新
	AutoRefreshSubs    bool   `json:"autoRefreshSubs"`     // 启动/每日自动刷新远程订阅
	AllowLAN           bool   `json:"allowLan"`
	CorePath           string `json:"corePath"`
	Theme              string `json:"theme"` // system, dark, light
	LogLevel           string `json:"logLevel"`
}

const (
	IPv6ModeBlock = "block"
	IPv6ModeProxy = "proxy"
	IPv6ModeOff   = "off"
)

// NormalizeIPv6Mode converges ipv6Mode to block, proxy, or off.
// Missing or unknown values default to block. Legacy proxyIPv6 is ignored.
func NormalizeIPv6Mode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case IPv6ModeProxy:
		return IPv6ModeProxy
	case IPv6ModeOff:
		return IPv6ModeOff
	default:
		return IPv6ModeBlock
	}
}

// ResolvedIPv6Mode returns the effective IPv6 handling mode.
func (s AppSettings) ResolvedIPv6Mode() string {
	return NormalizeIPv6Mode(s.IPv6Mode)
}

// ProxyIPv6Enabled reports the legacy proxyIPv6 flag for compatibility reads only.
// Runtime IPv6 behavior must use ResolvedIPv6Mode.
func (s AppSettings) ProxyIPv6Enabled() bool {
	return s.ProxyIPv6 != nil && *s.ProxyIPv6
}

// GroupTrafficBucket records traffic usage for a single subscription/group on a given day.
type TrafficBytes struct {
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
}
type FlowDelta struct {
	TrafficBytes
	App, Domain, Node, Route string
}
type TrafficDetail struct {
	ProxyRanks     [2]map[string]TrafficBytes `json:"proxyRanks"`
	ProxyRankBytes int64                      `json:"proxyRankBytes,omitempty"`
	Proxy          TrafficBytes               `json:"proxy"`
	Direct         TrafficBytes               `json:"direct"`
	Unknown        TrafficBytes               `json:"unknown"`
	Ranks          [3]map[string]TrafficBytes `json:"ranks"`
}
type GroupTrafficBucket struct {
	Proxy       *TrafficBytes  `json:"proxy,omitempty"`
	DetailBytes int64          `json:"detailBytes,omitempty"`
	Detail      *TrafficDetail `json:"detail,omitempty"`
	GroupName   string         `json:"groupName"`
	Upload      int64          `json:"upload"`
	Download    int64          `json:"download"`
}

// DailyTrafficRecord records daily upload/download usage globally and per group.
type DailyTrafficRecord struct {
	Proxy       *TrafficBytes                 `json:"proxy,omitempty"`
	DetailBytes int64                         `json:"detailBytes,omitempty"`
	Date        string                        `json:"date"` // YYYY-MM-DD
	Upload      int64                         `json:"upload"`
	Download    int64                         `json:"download"`
	ByGroup     map[string]GroupTrafficBucket `json:"byGroup"`
}

// DataDirInfo describes the active and default data storage directories.
type DataDirInfo struct {
	CurrentDir    string `json:"currentDir"`
	DefaultDir    string `json:"defaultDir"`
	StateFilePath string `json:"stateFilePath"`
	IsCustom      bool   `json:"isCustom"`
}

// SwitchDataDirResult reports the outcome of switching the data directory.
type SwitchDataDirResult struct {
	Success  bool   `json:"success"`
	NewDir   string `json:"newDir"`
	Previous string `json:"previousDir"`
	Migrated bool   `json:"migrated"`
	Message  string `json:"message"`
}

// AppState is the persisted application configuration state.
type AppState struct {
	SelectedNodeID string                             `json:"selectedNodeId"`
	Nodes          []Node                             `json:"nodes"`
	Subscriptions  []Subscription                     `json:"subscriptions"`
	Routing        RoutingConfig                      `json:"routing"`
	Settings       AppSettings                        `json:"settings"`
	TrafficHistory []DailyTrafficRecord               `json:"trafficHistory"`
	NodeOverrides  map[string]map[string]NodeOverride `json:"nodeOverrides,omitempty"`
	// BaseValues is populated only in GetState responses for the node edit UI.
	// It is never persisted to state.json or backups.
	BaseValues map[string]NodeBaseValues `json:"baseValues,omitempty"`
}

// ConfigWarning describes a recoverable runtime issue.
type ConfigWarning struct {
	Code   string `json:"code,omitempty"`
	Level  string `json:"level,omitempty"`
	Title  string `json:"title,omitempty"`
	Detail string `json:"detail,omitempty"`
	Action string `json:"action,omitempty"`
}

// RuntimeStatus reports live connection and guard state to the UI.
type RuntimeStatus struct {
	ActiveMixedPort   int             `json:"activeMixedPort,omitempty"`
	ActiveCorePath    string          `json:"activeCorePath,omitempty"`
	TelemetryError    string          `json:"telemetryError,omitempty"`
	TelemetryLastOkAt string          `json:"telemetryLastOkAt,omitempty"`
	SystemProxyError  string          `json:"systemProxyError,omitempty"`
	TunError          string          `json:"tunError,omitempty"`
	ConfigWarnings    []ConfigWarning `json:"configWarnings,omitempty"`
	ViaHelper         bool            `json:"viaHelper"`

	Connected       bool   `json:"connected"`
	Connecting      bool   `json:"connecting"`
	CoreInstalled   bool   `json:"coreInstalled"`
	CorePath        string `json:"corePath"`
	ActiveNodeID    string `json:"activeNodeId"`
	ActiveNodeName  string `json:"activeNodeName"`
	RoutingMode     string `json:"routingMode"`
	SystemProxyOn   bool   `json:"systemProxyOn"`
	TunActive       bool   `json:"tunActive"`
	IsAdmin         bool   `json:"isAdmin"`
	HelperInstalled bool   `json:"helperInstalled"`
	HelperRunning   bool   `json:"helperRunning"`
	CanUseTun       bool   `json:"canUseTun"`
	HealthStatus    string `json:"healthStatus"` // idle, healthy, degraded, rolled_back
	LastError       string `json:"lastError,omitempty"`
	UptimeSeconds   int64  `json:"uptimeSeconds"`
	UploadSpeed     int64  `json:"uploadSpeed"`
	DownloadSpeed   int64  `json:"downloadSpeed"`
	UploadTotal     int64  `json:"uploadTotal"`
	DownloadTotal   int64  `json:"downloadTotal"`
}

// ConnectionInfo represents an active connection from Clash API.
type ConnectionInfo struct {
	Status      string `json:"status,omitempty"`
	Source      string `json:"source,omitempty"`
	FailReason  string `json:"failReason,omitempty"`
	ProcessName string `json:"processName,omitempty"`
	ProcessPath string `json:"processPath,omitempty"`
	AppIcon     string `json:"appIcon,omitempty"`
	RulePayload string `json:"rulePayload,omitempty"`

	ID          string `json:"id"`
	Host        string `json:"host"`
	Destination string `json:"destination"`
	Network     string `json:"network"`
	Rule        string `json:"rule"`
	Chain       string `json:"chain"`
	Upload      int64  `json:"upload"`
	Download    int64  `json:"download"`
	Start       string `json:"start"`
}

// LogEntry represents a structured log line shown in the diagnostics panel.
type LogEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"` // info, warn, error
	Source  string `json:"source"`
	Message string `json:"message"`
}

// EmergencyResult reports what the one-click network recovery cleaned up.
type EmergencyResult struct {
	Success bool     `json:"success"`
	Actions []string `json:"actions"`
	Message string   `json:"message"`
}

// UpdateInfo describes the latest GitHub Release check result.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseName    string `json:"releaseName"`
	ReleaseNotes   string `json:"releaseNotes"`
	ReleaseURL     string `json:"releaseUrl"`
	PublishedAt    string `json:"publishedAt"`
	AssetName      string `json:"assetName"`
	DownloadURL    string `json:"downloadUrl"`
	AssetSize      int64  `json:"assetSize"`
	SHA256         string `json:"sha256,omitempty"`
	CheckedAt      string `json:"checkedAt"`
}

// UpdateProgress tracks live update check, download, verification, and installation state.
type UpdateProgress struct {
	Status          string      `json:"status"` // idle, checking, available, up_to_date, downloading, verifying, installing, restarting, error
	DownloadedBytes int64       `json:"downloadedBytes"`
	TotalBytes      int64       `json:"totalBytes"`
	Percent         float64     `json:"percent"`
	Message         string      `json:"message"`
	Error           string      `json:"error,omitempty"`
	Info            *UpdateInfo `json:"info,omitempty"`
}
