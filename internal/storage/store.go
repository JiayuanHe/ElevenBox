package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"elevenbox/internal/model"
)

type bootstrapConfig struct {
	DataDir string `json:"dataDir"`
}

// Store handles thread-safe persistence of ElevenBox state and custom data directory switching.
type Store struct {
	mu               sync.RWMutex
	defaultDir       string
	bootstrapPath    string
	baseDir          string
	filePath         string
	state            model.AppState
	lastTrafficFlush time.Time
	trafficDirty     bool
	recoveryNotice   string
}

// NewStore initializes the store, respecting any custom dataDir saved in bootstrap.json.
func NewStore() (*Store, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		homeDir = "."
	}
	defaultDir := filepath.Join(homeDir, ".elevenbox")
	if err := os.MkdirAll(defaultDir, 0o755); err != nil {
		return nil, err
	}

	bootstrapPath := filepath.Join(defaultDir, "bootstrap.json")
	activeDir := defaultDir

	if raw, err := os.ReadFile(bootstrapPath); err == nil {
		var b bootstrapConfig
		if json.Unmarshal(raw, &b) == nil && strings.TrimSpace(b.DataDir) != "" {
			candidate := filepath.Clean(strings.TrimSpace(b.DataDir))
			if mkErr := os.MkdirAll(candidate, 0o755); mkErr == nil {
				activeDir = candidate
			}
		}
	}

	s := &Store{
		defaultDir:       defaultDir,
		bootstrapPath:    bootstrapPath,
		baseDir:          activeDir,
		filePath:         filepath.Join(activeDir, "state.json"),
		state:            DefaultState(),
		lastTrafficFlush: time.Now(),
	}

	if err := s.load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

func boolPtr(b bool) *bool { return &b }

// DefaultState returns a ready-to-use, safe default configuration.
func DefaultState() model.AppState {
	return model.AppState{
		Nodes:          []model.Node{},
		Subscriptions:  []model.Subscription{},
		TrafficHistory: []model.DailyTrafficRecord{},
		Routing: model.RoutingConfig{
			Mode:            model.RoutingModeRule,
			RuleFinalAction: "proxy",
			BypassLAN:       true,
			BypassCN:        true,
			BlockAds:        true,
			CustomRules: []model.RoutingRule{
				{
					ID:        "rule-openai",
					Enabled:   true,
					MatchType: model.RuleMatchDomainSuffix,
					Value:     "openai.com",
					Action:    model.RuleActionProxy,
					Note:      "AI 服务强制走代理",
				},
				{
					ID:        "rule-github",
					Enabled:   true,
					MatchType: model.RuleMatchDomainSuffix,
					Value:     "github.com",
					Action:    model.RuleActionProxy,
					Note:      "GitHub 加速访问",
				},
				{
					ID:        "rule-local-dev",
					Enabled:   true,
					MatchType: model.RuleMatchDomainSuffix,
					Value:     "local",
					Action:    model.RuleActionDirect,
					Note:      "本地域名直连",
				},
			},
		},
		Settings: model.AppSettings{
			AccentColor: "swiss", ReducedMotion: "system",
			AutoProbeExitInfo:  boolPtr(true),
			MixedPort:          7890,
			ClashAPIPort:       9090,
			SystemProxy:        true,
			TunEnabled:         false,
			TunStack:           "gvisor",
			TunStrictRoute:     false,
			AutoHealthCheck:    true,
			AutoRollback:       true,
			AutoFailover:       true,
			AutoSelectBest:     true,
			MinimizeToTray:     true,
			AutoStart:          true,
			AutoConnectOnStart: true,
			AutoCheckUpdate:    true,
			AutoRefreshSubs:    true,
			AllowLAN:           false,
			CorePath:           "",
			Theme:              "light",
			LogLevel:           "info",
		},
	}
}

// RecoveryNotice returns a human-readable message if startup recovered from a corrupt or missing state file.
func (s *Store) RecoveryNotice() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recoveryNotice
}

func (s *Store) backupPath() string {
	return s.filePath + ".bak"
}

func (s *Store) BaseDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.baseDir
}

func (s *Store) GetDataDirInfo() model.DataDirInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	isCustom := !strings.EqualFold(filepath.Clean(s.baseDir), filepath.Clean(s.defaultDir))
	return model.DataDirInfo{
		CurrentDir:    s.baseDir,
		DefaultDir:    s.defaultDir,
		StateFilePath: s.filePath,
		IsCustom:      isCustom,
	}
}

// SwitchDataDir switches the active storage folder, optionally migrating current state.json over.
func (s *Store) SwitchDataDir(newDir string, migrateData bool) (model.SwitchDataDirResult, error) {
	cleaned := filepath.Clean(strings.TrimSpace(newDir))
	if cleaned == "" || cleaned == "." {
		return model.SwitchDataDirResult{}, errors.New("请输入或选择有效的目标目录")
	}
	absDir, err := filepath.Abs(cleaned)
	if err != nil {
		return model.SwitchDataDirResult{}, fmt.Errorf("解析目录路径失败: %w", err)
	}

	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return model.SwitchDataDirResult{}, fmt.Errorf("无法创建目标目录（请检查权限）: %w", err)
	}

	// Verify directory is writable
	probeFile := filepath.Join(absDir, ".elevenbox-write-test")
	if err := os.WriteFile(probeFile, []byte("ok"), 0o644); err != nil {
		return model.SwitchDataDirResult{}, fmt.Errorf("目标目录不可写: %w", err)
	}
	_ = os.Remove(probeFile)

	s.mu.Lock()
	defer s.mu.Unlock()

	prevDir := s.baseDir
	if strings.EqualFold(filepath.Clean(prevDir), filepath.Clean(absDir)) {
		return model.SwitchDataDirResult{
			Success:  true,
			NewDir:   absDir,
			Previous: prevDir,
			Migrated: false,
			Message:  "当前已经在使用该数据目录，无需切换",
		}, nil
	}

	// Flush current state first so old folder keeps a clean backup
	_ = s.saveLocked()
	s.trafficDirty = false

	newStatePath := filepath.Join(absDir, "state.json")
	migrated := false

	if migrateData {
		s.baseDir = absDir
		s.filePath = newStatePath
		if err := s.saveLocked(); err != nil {
			s.baseDir = prevDir
			s.filePath = filepath.Join(prevDir, "state.json")
			return model.SwitchDataDirResult{}, fmt.Errorf("迁移数据到新目录失败: %w", err)
		}
		migrated = true
	} else {
		s.baseDir = absDir
		s.filePath = newStatePath
		// Load existing state if present in target directory, otherwise start fresh with defaults
		if _, err := os.Stat(newStatePath); err == nil {
			if loadErr := s.loadLocked(); loadErr != nil {
				s.state = DefaultState()
			}
		} else {
			s.state = DefaultState()
			_ = s.saveLocked()
		}
	}

	// Persist bootstrap pointer
	isDefault := strings.EqualFold(filepath.Clean(absDir), filepath.Clean(s.defaultDir))
	if isDefault {
		_ = os.Remove(s.bootstrapPath)
	} else {
		bBytes, _ := json.MarshalIndent(bootstrapConfig{DataDir: absDir}, "", "  ")
		if err := WriteAtomic(s.bootstrapPath, bBytes); err != nil {
			return model.SwitchDataDirResult{}, fmt.Errorf("保存目录引导配置失败: %w", err)
		}
	}

	msg := fmt.Sprintf("数据目录已切换至 %s（原目录数据已保留作为备份）", absDir)
	if migrated {
		msg = fmt.Sprintf("已将节点、规则与流量统计迁移并切换至 %s（原目录备份已保留）", absDir)
	}

	return model.SwitchDataDirResult{
		Success:  true,
		NewDir:   absDir,
		Previous: prevDir,
		Migrated: migrated,
		Message:  msg,
	}, nil
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *Store) loadLocked() error {
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			if recovered, src, ok := s.loadFromBackupLocked(); ok {
				s.state = recovered
				_ = s.writeStateOnlyLocked()
				s.recoveryNotice = fmt.Sprintf("检测到主配置文件缺失，已自动从备份（%s）恢复配置", filepath.Base(src))
				return nil
			}
		}
		return err
	}

	loaded, parseErr := parseState(raw)
	if parseErr == nil {
		s.state = loaded
		return nil
	}

	// Primary state.json is corrupted (e.g. zero-filled or truncated after sudden power loss).
	// Quarantine it and recover automatically so the app never fails to launch.
	quarantined := s.quarantineCorruptFileLocked()
	if recovered, src, ok := s.loadFromBackupLocked(); ok {
		s.state = recovered
		_ = s.writeStateOnlyLocked()
		if quarantined != "" {
			s.recoveryNotice = fmt.Sprintf("检测到配置文件损坏（已备份至 %s），已自动从 %s 恢复配置", filepath.Base(quarantined), filepath.Base(src))
		} else {
			s.recoveryNotice = fmt.Sprintf("检测到配置文件损坏，已自动从 %s 恢复配置", filepath.Base(src))
		}
		return nil
	}

	s.state = DefaultState()
	_ = s.writeStateOnlyLocked()
	if quarantined != "" {
		s.recoveryNotice = fmt.Sprintf("检测到配置文件损坏（已备份至 %s）且无可用备份，已重置为默认配置以安全启动", filepath.Base(quarantined))
	} else {
		s.recoveryNotice = "检测到配置文件损坏且无可用备份，已重置为默认配置以安全启动"
	}
	return nil
}

func (s *Store) quarantineCorruptFileLocked() string {
	stamp := time.Now().Format("20060102-150405")
	base := fmt.Sprintf("%s.corrupt-%s", s.filePath, stamp)
	target := base
	for i := 1; i <= 99; i++ {
		if _, err := os.Stat(target); os.IsNotExist(err) {
			break
		}
		target = fmt.Sprintf("%s-%d", base, i)
	}
	if err := os.Rename(s.filePath, target); err == nil {
		return target
	}
	return ""
}

func (s *Store) loadFromBackupLocked() (model.AppState, string, bool) {
	candidates := []string{
		s.backupPath(),
		s.filePath + ".pre-restore.bak",
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if loaded, err := parseState(raw); err == nil {
			return loaded, p, true
		}
	}
	return model.AppState{}, "", false
}

func parseState(raw []byte) (model.AppState, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return model.AppState{}, errors.New("invalid state file: expected JSON object")
	}

	var loaded model.AppState
	if err := json.Unmarshal(trimmed, &loaded); err != nil {
		return model.AppState{}, err
	}
	// BaseValues is a response-only projection for the node edit UI and must never persist.
	loaded.BaseValues = nil
	loaded.NodeOverrides = model.NormalizeNodeOverrides(loaded.NodeOverrides)

	// Detect if newer tray/autostart booleans were absent in older state.json files
	var rawMap map[string]any
	_ = json.Unmarshal(trimmed, &rawMap)
	if settingsMap, ok := rawMap["settings"].(map[string]any); ok {
		if _, exists := settingsMap["minimizeToTray"]; !exists {
			loaded.Settings.MinimizeToTray = true
		}
		if _, exists := settingsMap["autoStart"]; !exists {
			loaded.Settings.AutoStart = true
		}
		if _, exists := settingsMap["autoConnectOnStart"]; !exists {
			loaded.Settings.AutoConnectOnStart = true
		}
		if _, exists := settingsMap["autoCheckUpdate"]; !exists {
			loaded.Settings.AutoCheckUpdate = true
		}
		if _, exists := settingsMap["autoFailover"]; !exists {
			loaded.Settings.AutoFailover = true
		}
		if _, exists := settingsMap["autoRefreshSubs"]; !exists {
			loaded.Settings.AutoRefreshSubs = true
		}
	}

	def := DefaultState()
	loaded.Settings.AccentColor = model.NormalizeAccentColor(loaded.Settings.AccentColor)
	if loaded.Settings.ReducedMotion == "" {
		loaded.Settings.ReducedMotion = "system"
	}
	if loaded.Settings.AutoProbeExitInfo == nil {
		loaded.Settings.AutoProbeExitInfo = def.Settings.AutoProbeExitInfo
	}
	if loaded.Settings.MixedPort == 0 {
		loaded.Settings.MixedPort = def.Settings.MixedPort
	}
	if loaded.Settings.ClashAPIPort == 0 {
		loaded.Settings.ClashAPIPort = def.Settings.ClashAPIPort
	}
	if loaded.Settings.TunStack == "" {
		loaded.Settings.TunStack = def.Settings.TunStack
	}
	if loaded.Settings.Theme == "" {
		loaded.Settings.Theme = def.Settings.Theme
	}
	if loaded.Settings.LogLevel == "" {
		loaded.Settings.LogLevel = def.Settings.LogLevel
	}
	if loaded.Routing.Mode == "" {
		loaded.Routing.Mode = model.RoutingModeRule
	}
	if loaded.Routing.RuleFinalAction != "direct" {
		loaded.Routing.RuleFinalAction = "proxy"
	}
	if loaded.Nodes == nil {
		loaded.Nodes = []model.Node{}
	}
	if loaded.Subscriptions == nil {
		loaded.Subscriptions = []model.Subscription{}
	}
	if loaded.Routing.CustomRules == nil {
		loaded.Routing.CustomRules = []model.RoutingRule{}
	}
	if loaded.TrafficHistory == nil {
		loaded.TrafficHistory = []model.DailyTrafficRecord{}
	}
	for i := range loaded.TrafficHistory {
		if loaded.TrafficHistory[i].ByGroup == nil {
			loaded.TrafficHistory[i].ByGroup = map[string]model.GroupTrafficBucket{}
		}
	}

	// Backfill GroupName on existing nodes and traffic history buckets from saved subscriptions
	subNameMap := make(map[string]string, len(loaded.Subscriptions))
	for _, sub := range loaded.Subscriptions {
		subNameMap[sub.ID] = sub.Name
	}
	for i := range loaded.Nodes {
		if loaded.Nodes[i].SubscriptionID != "" {
			if name, ok := subNameMap[loaded.Nodes[i].SubscriptionID]; ok && name != "" {
				loaded.Nodes[i].GroupName = name
			}
		}
	}
	for i := range loaded.TrafficHistory {
		for groupID, bucket := range loaded.TrafficHistory[i].ByGroup {
			if name, ok := subNameMap[groupID]; ok && name != "" {
				bucket.GroupName = name
				loaded.TrafficHistory[i].ByGroup[groupID] = bucket
			}
		}
	}

	return loaded, nil
}

// GetState returns a deep-enough copy of the current state with guaranteed non-nil slices.
func (s *Store) GetState() model.AppState {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cp := s.state
	if cp.Settings.Hotkeys != nil {
		keys := *cp.Settings.Hotkeys
		cp.Settings.Hotkeys = &keys
	}
	if cp.Settings.AutoProbeExitInfo != nil {
		cp.Settings.AutoProbeExitInfo = boolPtr(*cp.Settings.AutoProbeExitInfo)
	}
	cp.Nodes = make([]model.Node, len(s.state.Nodes))
	copy(cp.Nodes, s.state.Nodes)
	// Present effective (override-projected) nodes to all callers; persisted s.state.Nodes stay raw.
	cp.Nodes = cp.EffectiveNodes()
	cp.NodeOverrides = model.CloneNodeOverrides(s.state.NodeOverrides)
	cp.BaseValues = nil

	cp.Subscriptions = make([]model.Subscription, len(s.state.Subscriptions))
	copy(cp.Subscriptions, s.state.Subscriptions)

	cp.Routing.CustomRules = make([]model.RoutingRule, len(s.state.Routing.CustomRules))
	copy(cp.Routing.CustomRules, s.state.Routing.CustomRules)

	cp.TrafficHistory = make([]model.DailyTrafficRecord, len(s.state.TrafficHistory))
	for i, rec := range s.state.TrafficHistory {
		recCopy := rec
		recCopy.Proxy, recCopy.DetailBytes = nil, 0
		var proxy model.TrafficBytes
		recCopy.ByGroup = make(map[string]model.GroupTrafficBucket, len(rec.ByGroup))
		for k, v := range rec.ByGroup {
			v.Proxy, v.DetailBytes = nil, 0
			if d := v.Detail; d != nil {
				p := d.Proxy
				v.Proxy = &p
				v.DetailBytes = detailBytes(d)
				proxy = add(proxy, p)
				recCopy.DetailBytes += v.DetailBytes
				recCopy.Proxy = &proxy
			}
			v.Detail = nil
			recCopy.ByGroup[k] = v
		}
		cp.TrafficHistory[i] = recCopy
	}

	return cp
}

// BaseValues returns the persisted subscription/import source values keyed by node ID.
func (s *Store) BaseValues() map[string]model.NodeBaseValues {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.NodeBaseValues()
}

// RecordTrafficDelta accumulates upload/download bytes into today's daily total and group bucket.
func (s *Store) RecordTrafficDelta(date string, groupID string, groupName string, deltaUp, deltaDown int64, samples ...[]model.FlowDelta) {
	if deltaUp <= 0 && deltaDown <= 0 {
		return
	}
	if groupID == "" {
		groupID = "ungrouped"
	}
	if strings.TrimSpace(groupName) == "" {
		groupName = "未分组节点"
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.state.TrafficHistory {
		if s.state.TrafficHistory[i].Date == date {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.state.TrafficHistory = append(s.state.TrafficHistory, model.DailyTrafficRecord{
			Date:    date,
			ByGroup: map[string]model.GroupTrafficBucket{},
		})
		idx = len(s.state.TrafficHistory) - 1
	}

	rec := &s.state.TrafficHistory[idx]
	if rec.ByGroup == nil {
		rec.ByGroup = map[string]model.GroupTrafficBucket{}
	}
	rec.Upload += deltaUp
	rec.Download += deltaDown

	bucket := rec.ByGroup[groupID]
	bucket.GroupName = groupName
	bucket.Upload += deltaUp
	bucket.Download += deltaDown
	if len(samples) > 0 {
		recordDetail(&bucket, samples[0], deltaUp, deltaDown)
	}
	rec.ByGroup[groupID] = bucket
	if len(samples) > 0 {
		limitDay(rec)
	}

	// Keep sorted by date and retain up to 3 years (1095 days) locally for monthly/quarterly/yearly analytics
	sort.Slice(s.state.TrafficHistory, func(i, j int) bool {
		return s.state.TrafficHistory[i].Date < s.state.TrafficHistory[j].Date
	})
	if len(s.state.TrafficHistory) > 1095 {
		s.state.TrafficHistory = s.state.TrafficHistory[len(s.state.TrafficHistory)-1095:]
	}

	s.trafficDirty = true
	if time.Since(s.lastTrafficFlush) >= 15*time.Second {
		if err := s.saveLocked(); err == nil {
			s.lastTrafficFlush = time.Now()
			s.trafficDirty = false
		}
	}
}

// Flush persists any buffered traffic statistics immediately.
func (s *Store) Flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.trafficDirty {
		return
	}
	if err := s.saveLocked(); err == nil {
		s.lastTrafficFlush = time.Now()
		s.trafficDirty = false
	}
}

// ResetGroupTraffic removes a single group's traffic buckets across all days,
// deducts its bytes from each day's total, and drops any day that becomes completely empty.
func (s *Store) ResetGroupTraffic(groupID string) error {
	return s.Update(func(st *model.AppState) {
		kept := make([]model.DailyTrafficRecord, 0, len(st.TrafficHistory))
		for _, rec := range st.TrafficHistory {
			if bucket, ok := rec.ByGroup[groupID]; ok {
				delete(rec.ByGroup, groupID)
				rec.Upload -= bucket.Upload
				if rec.Upload < 0 {
					rec.Upload = 0
				}
				rec.Download -= bucket.Download
				if rec.Download < 0 {
					rec.Download = 0
				}
			}
			if len(rec.ByGroup) == 0 && rec.Upload == 0 && rec.Download == 0 {
				continue
			}
			kept = append(kept, rec)
		}
		st.TrafficHistory = kept
	})
}

// Update mutates the state under a write lock and persists it atomically.
func (s *Store) Update(fn func(*model.AppState)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fn(&s.state)
	s.trafficDirty = false
	s.lastTrafficFlush = time.Now()
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	s.backupCurrentFileLocked()
	return s.writeStateOnlyLocked()
}

func (s *Store) writeStateOnlyLocked() error {
	s.state.BaseValues = nil
	s.state.NodeOverrides = model.NormalizeNodeOverrides(s.state.NodeOverrides)
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomic(s.filePath, data)
}

func (s *Store) backupCurrentFileLocked() {
	existing, err := os.ReadFile(s.filePath)
	if err != nil {
		return
	}
	trimmed := bytes.TrimSpace(existing)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return
	}
	_ = WriteAtomic(s.backupPath(), existing)
}
