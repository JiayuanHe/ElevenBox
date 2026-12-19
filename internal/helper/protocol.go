package helper

import (
	"elevenbox/internal/config"
	"elevenbox/internal/model"
	"errors"
)

const (
	ProtocolVersion    = 2
	ServiceName        = "ElevenBoxHelper"
	ServiceDisplayName = "ElevenBox Privileged TUN Helper"
	DarwinSocketPath   = "/var/run/elevenbox-helper.sock"
	TokenHeader        = "X-ElevenBox-Helper-Token"
)

type PingResponse struct {
	OK      bool   `json:"ok"`
	Build   string `json:"build"`
	Version int    `json:"version"`
	PID     int    `json:"pid"`
	Running bool   `json:"running"`
	TUN     bool   `json:"tun"`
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

func (req StartRequest) compile(paths config.RuleSetPaths) ([]byte, error) {
	st := req.Settings
	if !st.TunEnabled || st.CorePath != "" || len(req.Secret) < 32 || st.ClashAPIPort < 1 || st.ClashAPIPort > 65535 || st.MixedPort < 1 || st.MixedPort > 65535 || st.MixedPort == st.ClashAPIPort {
		return nil, errors.New("invalid TUN settings")
	}
	for _, node := range req.Nodes {
		if node.ID != "" && node.ID == req.Selected {
			return config.CompileSingBoxWithOptions(model.AppState{Nodes: req.Nodes, Routing: req.Routing, Settings: st}, node, config.CompileOptions{RuleSets: paths, ClashAPISecret: req.Secret})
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
