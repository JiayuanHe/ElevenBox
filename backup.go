package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"elevenbox/internal/core"
	"elevenbox/internal/model"
	"elevenbox/internal/storage"
	"elevenbox/internal/updater"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type BackupExportOptions struct {
	Mode                  string `json:"mode"`
	IncludeTrafficHistory bool   `json:"includeTrafficHistory"`
}
type BackupOperationResult struct {
	Cancelled          bool   `json:"cancelled,omitempty"`
	Success            bool   `json:"success"`
	FilePath           string `json:"filePath,omitempty"`
	RollbackBackupPath string `json:"rollbackBackupPath,omitempty"`
	RequiresReconnect  bool   `json:"requiresReconnect,omitempty"`
	Message            string `json:"message"`
}
type backupMetadata struct {
	SchemaVersion int       `json:"schemaVersion"`
	AppVersion    string    `json:"appVersion"`
	ExportedAt    time.Time `json:"exportedAt"`
	Mode          string    `json:"mode"`
}
type backupFile struct {
	backupMetadata
	State model.AppState `json:"state"`
}
type BackupPreviewResult struct {
	backupMetadata
	Cancelled         bool   `json:"cancelled,omitempty"`
	Valid             bool   `json:"valid"`
	FilePath          string `json:"filePath,omitempty"`
	SubscriptionCount int    `json:"subscriptionCount"`
	NodeCount         int    `json:"nodeCount"`
	CustomRuleCount   int    `json:"customRuleCount"`
	TrafficDayCount   int    `json:"trafficDayCount"`
	Error             string `json:"error,omitempty"`
}
type previewState struct {
	sync.Mutex
	file, destination string
	digest            [32]byte
}

const backupSuffix = ".elevenbox-backup.json"
const maxBackupSize = 128 << 20

var (
	versionPattern = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+(?:[-+][a-zA-Z0-9.-]+)?$`)
	safeValue      = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,253}$`)
)

func safeRule(r model.RoutingRule) bool {
	if r.MatchType == model.RuleMatchIPCIDR {
		_, _, err := net.ParseCIDR(r.Value)
		return err == nil
	}
	return safeValue.MatchString(r.Value) && core.Redact(r.Value) == r.Value && !strings.Contains(r.Value, "..")
}
func validRouting(r model.RoutingConfig) bool {
	if r.Mode != "rule" && r.Mode != "global" && r.Mode != "direct" {
		return false
	}
	if r.RuleFinalAction != "" && r.RuleFinalAction != "proxy" && r.RuleFinalAction != "direct" {
		return false
	}
	if r.CustomRules == nil {
		return false
	}
	for _, v := range r.CustomRules {
		if v.Value == "" || !slices.Contains([]model.RuleMatchType{"domain", "domain_suffix", "domain_keyword", "ip_cidr", "process_name"}, v.MatchType) || !slices.Contains([]model.RuleAction{"proxy", "direct", "block"}, v.Action) {
			return false
		}
	}
	for _, route := range r.ServiceRoutes {
		if strings.TrimSpace(route.ServiceID) == "" {
			return false
		}
	}
	return true
}
func validState(s model.AppState) bool {
	cfg := s.Settings
	if s.Nodes == nil || s.Subscriptions == nil || s.TrafficHistory == nil || cfg.MixedPort < 1 || cfg.MixedPort > 65535 || cfg.ClashAPIPort < 1 || cfg.ClashAPIPort > 65535 || cfg.ClashAPIPort == cfg.MixedPort {
		return false
	}
	if len(s.BaseValues) > 0 || !validNodeOverrides(s) {
		return false
	}
	if !slices.Contains([]string{"", "swiss", "glacier", "emerald", "indigo", "amber", "sky", "rose"}, cfg.AccentColor) || !slices.Contains([]string{"", "system", "on", "off"}, cfg.ReducedMotion) {
		return false
	}
	ids := map[string]bool{}
	for _, n := range s.Nodes {
		if n.ID == "" || ids[n.ID] || n.Protocol == "" || n.Server == "" || n.Port < 1 || n.Port > 65535 {
			return false
		}
		ids[n.ID] = true
	}
	if s.SelectedNodeID != "" && !ids[s.SelectedNodeID] {
		return false
	}
	for _, sub := range s.Subscriptions {
		if sub.ID == "" {
			return false
		}
	}
	if len(s.TrafficHistory) > 1095 {
		return false
	}
	for _, day := range s.TrafficHistory {
		if _, err := time.Parse(time.DateOnly, day.Date); err != nil || day.Upload < 0 || day.Download < 0 {
			return false
		}
		for _, b := range day.ByGroup {
			if b.Detail == nil {
				continue
			}
			if b.Detail.ProxyRankBytes < 0 || b.Detail.ProxyRankBytes > b.Detail.Proxy.Upload+b.Detail.Proxy.Download {
				return false
			}
			for _, m := range append(b.Detail.Ranks[:], b.Detail.ProxyRanks[:]...) {
				if len(m) > 51 {
					return false
				}
				for k, v := range m {
					if len(k) > 255 || v.Upload < 0 || v.Download < 0 {
						return false
					}
				}
			}
		}
	}
	return true
}

func validNodeOverrides(s model.AppState) bool {
	if s.NodeOverrides == nil {
		return true
	}
	subscriptions := map[string]bool{"": true}
	for _, sub := range s.Subscriptions {
		if sub.ID != "" {
			subscriptions[sub.ID] = true
		}
	}
	for subID, scope := range s.NodeOverrides {
		if scope == nil || !subscriptions[subID] {
			return false
		}
		for nodeID, ov := range scope {
			if nodeID == "" || ov.IsZero() || model.ValidateNodeOverride(ov) != nil {
				return false
			}
		}
	}
	return true
}
func (a *App) ExportBackup(o BackupExportOptions) BackupOperationResult {
	if o.Mode != "full" && o.Mode != "sanitized_template" {
		return BackupOperationResult{Message: "不支持此备份类型"}
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存本地备份", DefaultFilename: "ElevenBox-" + time.Now().Format("20060102-150405") + backupSuffix, Filters: []runtime.FileFilter{{DisplayName: "ElevenBox", Pattern: "*" + backupSuffix}}})
	if err != nil {
		return BackupOperationResult{Message: "无法打开保存对话框"}
	}
	if path == "" {
		return BackupOperationResult{Cancelled: true, Message: "已取消"}
	}
	return a.exportTo(path, o)
}
func (a *App) exportTo(path string, o BackupExportOptions) BackupOperationResult {
	fail := BackupOperationResult{Message: "导出失败，请检查文件名、可用空间和写入权限"}
	if !strings.HasSuffix(strings.ToLower(path), backupSuffix) {
		path += backupSuffix
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			return fail
		}
	}
	meta := backupMetadata{1, updater.CurrentVersion, time.Now().UTC(), o.Mode}
	var state any
	switch o.Mode {
	case "full":
		raw, err := a.store.Snapshot(o.IncludeTrafficHistory)
		if err != nil {
			return fail
		}
		state = json.RawMessage(raw)
	case "sanitized_template":
		st := a.store.GetState()
		r := st.Routing
		if !validRouting(r) {
			return fail
		}
		rules := []model.RoutingRule{}
		for _, v := range r.CustomRules {
			if safeRule(v) {
				rules = append(rules, model.RoutingRule{ID: fmt.Sprintf("rule-%d", len(rules)), Enabled: v.Enabled, MatchType: v.MatchType, Action: v.Action, Value: v.Value})
			}
		}
		r.CustomRules = rules
		state = map[string]any{"routing": r, "settings": map[string]bool{"minimizeToTray": st.Settings.MinimizeToTray, "autoHealthCheck": st.Settings.AutoHealthCheck}}
	default:
		return fail
	}
	data, err := json.Marshal(struct {
		backupMetadata
		State any `json:"state"`
	}{meta, state})
	if err != nil || len(data) > maxBackupSize || storage.WriteAtomic(path, data) != nil {
		return fail
	}
	return BackupOperationResult{Success: true, FilePath: path, Message: "备份已保存"}
}
func readBackup(path string) (backupFile, [32]byte, error) {
	var b backupFile
	var digest [32]byte
	errInvalid := errors.New("文件损坏或备份结构无效，请重新选择")
	f, err := os.Open(path)
	if err != nil {
		return b, digest, errors.New("无法读取备份文件")
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, maxBackupSize+1))
	if err != nil || len(buf) > maxBackupSize {
		return b, digest, errors.New("读取失败或文件超过 128 MiB")
	}
	dec := json.NewDecoder(bytes.NewReader(buf))
	dec.DisallowUnknownFields()
	if dec.Decode(&b) != nil || dec.Decode(new(any)) != io.EOF {
		return b, digest, errInvalid
	}
	if b.SchemaVersion != 1 || !versionPattern.MatchString(b.AppVersion) {
		return b, digest, errors.New("不兼容的备份版本")
	}
	if b.ExportedAt.IsZero() || !validRouting(b.State.Routing) {
		return b, digest, errInvalid
	}
	switch b.Mode {
	case "full":
		if !validState(b.State) {
			return b, digest, errInvalid
		}
	case "sanitized_template":
		if len(b.State.Nodes)+len(b.State.Subscriptions)+len(b.State.TrafficHistory) > 0 {
			return b, digest, errInvalid
		}
		for i, v := range b.State.Routing.CustomRules {
			if !safeRule(v) {
				return b, digest, errInvalid
			}
			b.State.Routing.CustomRules[i].Note = ""
			b.State.Routing.CustomRules[i].ID = fmt.Sprintf("rule-%d", i)
		}
	default:
		return b, digest, errInvalid
	}
	return b, sha256.Sum256(buf), nil
}
func (a *App) PickAndPreviewBackup() BackupPreviewResult {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择本地备份", Filters: []runtime.FileFilter{{DisplayName: "ElevenBox", Pattern: "*" + backupSuffix}}})
	if err != nil {
		return BackupPreviewResult{Error: "无法打开文件选择框"}
	}
	return a.previewFile(path)
}
func (a *App) previewFile(path string) BackupPreviewResult {
	p := &a.preview
	p.Lock()
	defer p.Unlock()
	p.file = ""
	if path == "" {
		return BackupPreviewResult{Cancelled: true}
	}
	b, hash, err := readBackup(path)
	if err != nil {
		return BackupPreviewResult{Error: err.Error()}
	}
	p.file, p.destination, p.digest = path, a.store.GetDataDirInfo().StateFilePath, hash
	return BackupPreviewResult{backupMetadata: b.backupMetadata, Valid: true, FilePath: path, SubscriptionCount: len(b.State.Subscriptions), NodeCount: len(b.State.Nodes), CustomRuleCount: len(b.State.Routing.CustomRules), TrafficDayCount: len(b.State.TrafficHistory)}
}
func (a *App) RestoreBackup(path, mode string) BackupOperationResult {
	p := &a.preview
	p.Lock()
	defer p.Unlock()
	invalid := BackupOperationResult{Message: "备份已变更或预览已失效，请重新选择"}
	if path == "" || path != p.file {
		return invalid
	}
	p.file = ""
	b, hash, err := readBackup(path)
	if err != nil || hash != p.digest {
		return invalid
	}
	if mode != "rules_only" && (mode != "full" || b.Mode != "full") {
		return BackupOperationResult{Message: "脱敏模板仅可导入分流规则"}
	}
	// Exclude stale writes by imports, batch tests and connection changes.
	a.importMu.Lock()
	defer a.importMu.Unlock()
	a.batchMu.Lock()
	defer a.batchMu.Unlock()
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	a.desktop.mu.Lock()
	defer a.desktop.mu.Unlock()
	rollback, err := a.store.Restore(b.State, mode == "rules_only", p.destination)
	if err != nil {
		return BackupOperationResult{Message: "恢复失败，原配置未更改。请检查目录、磁盘空间和写入权限"}
	}
	msg := "已恢复配置并保留恢复前备份"
	if mode == "full" {
		a.applyWindowTheme(b.State.Settings.Theme)
		if a.desktop.driver != nil {
			a.bindSavedKeys()
		}
	}
	return BackupOperationResult{Success: true, Message: msg, RollbackBackupPath: rollback, RequiresReconnect: a.runner.IsRunning()}
}
