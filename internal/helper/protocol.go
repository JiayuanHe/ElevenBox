package helper

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	ProtocolVersion    = 1
	ServiceName        = "ElevenBoxHelper"
	ServiceDisplayName = "ElevenBox Privileged TUN Helper"
	DefaultWindowsAddr = "127.0.0.1:47891"
	DarwinSocketPath   = "/var/run/elevenbox-helper.sock"
	TokenHeader        = "X-ElevenBox-Helper-Token"
)

type PingResponse struct {
	OK      bool   `json:"ok"`
	Version int    `json:"version"`
	PID     int    `json:"pid"`
	Running bool   `json:"running"`
	TUN     bool   `json:"tun"`
}

type StartRequest struct {
	CorePath   string `json:"corePath"`
	ConfigPath string `json:"configPath"`
	TUN        bool   `json:"tun"`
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

type CleanupRequest struct {
	CorePath string `json:"corePath"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

// ValidateCoreAndConfig ensures the helper only launches a genuine sing-box binary with a JSON config file.
func ValidateCoreAndConfig(corePath, configPath string) error {
	cp := strings.TrimSpace(corePath)
	cfg := strings.TrimSpace(configPath)
	if cp == "" || cfg == "" {
		return errors.New("corePath and configPath are required")
	}
	if !filepath.IsAbs(cp) || !filepath.IsAbs(cfg) {
		return errors.New("corePath and configPath must be absolute paths")
	}
	if hasParentTraversal(cp) || hasParentTraversal(cfg) {
		return errors.New("path traversal is not allowed")
	}

	expectedBase := "sing-box"
	if runtime.GOOS == "windows" {
		expectedBase = "sing-box.exe"
	}
	if !strings.EqualFold(filepath.Base(cp), expectedBase) {
		return errors.New("corePath must point to sing-box executable")
	}
	if !strings.EqualFold(filepath.Ext(cfg), ".json") {
		return errors.New("configPath must be a .json file")
	}

	coreInfo, err := os.Stat(cp)
	if err != nil || coreInfo.IsDir() {
		return errors.New("corePath does not exist or is not a file")
	}
	cfgInfo, err := os.Stat(cfg)
	if err != nil || cfgInfo.IsDir() {
		return errors.New("configPath does not exist or is not a file")
	}
	return nil
}

func hasParentTraversal(p string) bool {
	cleaned := filepath.Clean(p)
	for _, seg := range strings.Split(cleaned, string(filepath.Separator)) {
		if seg == ".." {
			return true
		}
	}
	return false
}
