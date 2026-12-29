package helper

import (
	"bytes"
	"elevenbox/internal/config"
	"elevenbox/internal/model"
	"encoding/json"
	"errors"
)

const (
	ProtocolVersion    = 8 // v8: IPv6 处理模式 ipv6Mode；旧 helper 会被判定不兼容并自动重装
	ServiceName        = "ElevenBoxHelper"
	ServiceDisplayName = "ElevenBox Privileged TUN Helper"
	DarwinSocketPath   = "/var/run/elevenbox-helper.sock"
	TokenHeader        = "X-ElevenBox-Helper-Token"
)

type PingResponse struct {
	OK         bool   `json:"ok"`
	Build      string `json:"build"`
	Version    int    `json:"version"`
	PID        int    `json:"pid"`
	Running    bool   `json:"running"`
	TUN        bool   `json:"tun"`
	CoreSHA256 string `json:"coreSha256,omitempty"`
}

type SysProxyApplyRequest struct {
	Host   string   `json:"host"`
	Port   int      `json:"port"`
	Bypass []string `json:"bypass,omitempty"`
}

type SysProxyEndpoint struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
}

type SysProxyServiceState struct {
	Service       string            `json:"service"`
	HTTP          *SysProxyEndpoint `json:"http,omitempty"`
	HTTPS         *SysProxyEndpoint `json:"https,omitempty"`
	SOCKS         *SysProxyEndpoint `json:"socks,omitempty"`
	Bypass        []string          `json:"bypass,omitempty"`
	RestoreBypass bool              `json:"restoreBypass,omitempty"`
}

type SysProxyRestoreRequest struct {
	Services []SysProxyServiceState `json:"services"`
}

type SysProxyForceClearRequest struct{}

type SysProxyResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func decodeStrictJSON(data []byte, dest any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("invalid JSON payload")
	}
	return nil
}

func (req *SysProxyApplyRequest) UnmarshalJSON(data []byte) error {
	type wire SysProxyApplyRequest
	var decoded wire
	if err := decodeStrictJSON(data, &decoded); err != nil {
		return err
	}
	*req = SysProxyApplyRequest(decoded)
	return nil
}

func (req *SysProxyRestoreRequest) UnmarshalJSON(data []byte) error {
	type wire SysProxyRestoreRequest
	var decoded wire
	if err := decodeStrictJSON(data, &decoded); err != nil {
		return err
	}
	*req = SysProxyRestoreRequest(decoded)
	return nil
}

func (req *SysProxyForceClearRequest) UnmarshalJSON(data []byte) error {
	type wire SysProxyForceClearRequest
	var decoded wire
	if err := decodeStrictJSON(data, &decoded); err != nil {
		return err
	}
	*req = SysProxyForceClearRequest(decoded)
	return nil
}

func (req *SysProxyEndpoint) UnmarshalJSON(data []byte) error {
	type wire SysProxyEndpoint
	var decoded wire
	if err := decodeStrictJSON(data, &decoded); err != nil {
		return err
	}
	*req = SysProxyEndpoint(decoded)
	return nil
}

func (req *SysProxyServiceState) UnmarshalJSON(data []byte) error {
	type wire SysProxyServiceState
	var decoded wire
	if err := decodeStrictJSON(data, &decoded); err != nil {
		return err
	}
	*req = SysProxyServiceState(decoded)
	return nil
}

// Only typed settings cross the privilege boundary. The service selects its
// own executable, rule sets and config source.
type StartRequest struct {
	Nodes    []model.Node        `json:"nodes"`
	Selected string              `json:"selected"`
	Routing  model.RoutingConfig `json:"routing"`
	Settings model.AppSettings   `json:"settings"`
	Secret   string              `json:"secret"`
}

type startWire StartRequest
type startPacket struct {
	startWire
	Settings legacySettings `json:"settings"`
}

func (req StartRequest) MarshalJSON() ([]byte, error) {
	return json.Marshal(startPacket{startWire: startWire(req), Settings: legacySettings{
		MixedPort:          req.Settings.MixedPort,
		ClashAPIPort:       req.Settings.ClashAPIPort,
		SystemProxy:        req.Settings.SystemProxy,
		TunEnabled:         req.Settings.TunEnabled,
		TunStack:           req.Settings.TunStack,
		TunStrictRoute:     req.Settings.TunStrictRoute,
		ProxyIPv6:          req.Settings.ProxyIPv6,
		IPv6Mode:           req.Settings.IPv6Mode,
		AutoHealthCheck:    req.Settings.AutoHealthCheck,
		AutoRollback:       req.Settings.AutoRollback,
		AutoFailover:       req.Settings.AutoFailover,
		AutoSelectBest:     req.Settings.AutoSelectBest,
		MinimizeToTray:     req.Settings.MinimizeToTray,
		AutoStart:          req.Settings.AutoStart,
		AutoConnectOnStart: req.Settings.AutoConnectOnStart,
		AutoCheckUpdate:    req.Settings.AutoCheckUpdate,
		AutoRefreshSubs:    req.Settings.AutoRefreshSubs,
		AllowLAN:           req.Settings.AllowLAN,
		CorePath:           req.Settings.CorePath,
		Theme:              req.Settings.Theme,
		LogLevel:           req.Settings.LogLevel,
	}})
}

// Keep the helper receive schema fixed even when the desktop adds preferences.
type legacySettings struct {
	MixedPort          int    `json:"mixedPort"`
	ClashAPIPort       int    `json:"clashApiPort"`
	SystemProxy        bool   `json:"systemProxy"`
	TunEnabled         bool   `json:"tunEnabled"`
	TunStack           string `json:"tunStack"` // gvisor, mixed, system
	TunStrictRoute     bool   `json:"tunStrictRoute"`
	ProxyIPv6          *bool  `json:"proxyIPv6,omitempty"`
	IPv6Mode           string `json:"ipv6Mode,omitempty"`
	AutoHealthCheck    bool   `json:"autoHealthCheck"`    // 防断网健康自检
	AutoRollback       bool   `json:"autoRollback"`       // 自检失败自动回滚网络
	AutoFailover       bool   `json:"autoFailover"`       // 运行中节点掉线自动故障转移
	AutoSelectBest     bool   `json:"autoSelectBest"`     // 启动时自动选择延迟最低节点
	MinimizeToTray     bool   `json:"minimizeToTray"`     // 点击关闭按钮最小化到系统托盘后台运行
	AutoStart          bool   `json:"autoStart"`          // Windows 开机自动启动
	AutoConnectOnStart bool   `json:"autoConnectOnStart"` // 软件启动时自动连接代理
	AutoCheckUpdate    bool   `json:"autoCheckUpdate"`    // 启动时自动检查 GitHub 更新
	AutoRefreshSubs    bool   `json:"autoRefreshSubs"`    // 启动/每日自动刷新远程订阅
	AllowLAN           bool   `json:"allowLan"`
	CorePath           string `json:"corePath"`
	Theme              string `json:"theme"` // system, dark, light
	LogLevel           string `json:"logLevel"`
}

func (req *StartRequest) UnmarshalJSON(data []byte) error {
	var packet startPacket
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&packet); err != nil {
		return err
	}
	*req = StartRequest(packet.startWire)
	req.Settings = model.AppSettings{
		MixedPort:          packet.Settings.MixedPort,
		ClashAPIPort:       packet.Settings.ClashAPIPort,
		SystemProxy:        packet.Settings.SystemProxy,
		TunEnabled:         packet.Settings.TunEnabled,
		TunStack:           packet.Settings.TunStack,
		TunStrictRoute:     packet.Settings.TunStrictRoute,
		ProxyIPv6:          packet.Settings.ProxyIPv6,
		IPv6Mode:           packet.Settings.IPv6Mode,
		AutoHealthCheck:    packet.Settings.AutoHealthCheck,
		AutoRollback:       packet.Settings.AutoRollback,
		AutoFailover:       packet.Settings.AutoFailover,
		AutoSelectBest:     packet.Settings.AutoSelectBest,
		MinimizeToTray:     packet.Settings.MinimizeToTray,
		AutoStart:          packet.Settings.AutoStart,
		AutoConnectOnStart: packet.Settings.AutoConnectOnStart,
		AutoCheckUpdate:    packet.Settings.AutoCheckUpdate,
		AutoRefreshSubs:    packet.Settings.AutoRefreshSubs,
		AllowLAN:           packet.Settings.AllowLAN,
		CorePath:           packet.Settings.CorePath,
		Theme:              packet.Settings.Theme,
		LogLevel:           packet.Settings.LogLevel,
	}
	return nil
}

func (req StartRequest) compile(paths config.RuleSetPaths) ([]byte, error) {
	return req.compileMode(paths, false)
}

func (req StartRequest) compileMode(paths config.RuleSetPaths, forceTunIPv4Only bool) ([]byte, error) {
	st := req.Settings
	if !st.TunEnabled || st.CorePath != "" || len(req.Secret) < 32 || st.ClashAPIPort < 1 || st.ClashAPIPort > 65535 || st.MixedPort < 1 || st.MixedPort > 65535 || st.MixedPort == st.ClashAPIPort {
		return nil, errors.New("invalid TUN settings")
	}
	for _, node := range req.Nodes {
		if node.ID != "" && node.ID == req.Selected {
			return config.CompileSingBoxWithOptions(model.AppState{Nodes: req.Nodes, Routing: req.Routing, Settings: st}, node, config.CompileOptions{RuleSets: paths, ClashAPISecret: req.Secret, ForceTunIPv4Only: forceTunIPv4Only})
		}
	}
	return nil, errors.New("missing selected node")
}

type StartResponse struct {
	OK  bool `json:"ok"`
	PID int  `json:"pid"`
}

type StopResponse struct {
	OK bool `json:"ok"`
}

type StatusResponse struct {
	Running       bool   `json:"running"`
	TUN           bool   `json:"tun"`
	PID           int    `json:"pid"`
	UptimeSeconds int64  `json:"uptimeSeconds"`
	LastError     string `json:"lastError,omitempty"`
}

type LogItem struct {
	Seq     int64  `json:"seq"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

type LogsResponse struct {
	Items   []LogItem `json:"items"`
	LastSeq int64     `json:"lastSeq"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}
