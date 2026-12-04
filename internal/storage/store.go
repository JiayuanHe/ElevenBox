package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"elevenbox/internal/model"
)

// Store handles thread-safe persistence of ElevenBox state.
type Store struct {
	mu       sync.RWMutex
	baseDir  string
	filePath string
	state    model.AppState
}

// NewStore initializes the store under the user's home config directory.
func NewStore() (*Store, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		homeDir = "."
	}
	baseDir := filepath.Join(homeDir, ".elevenbox")
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, err
	}

	s := &Store{
		baseDir:  baseDir,
		filePath: filepath.Join(baseDir, "state.json"),
		state:    DefaultState(),
	}

	if err := s.load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

// DefaultState returns a ready-to-use, safe default configuration.
func DefaultState() model.AppState {
	return model.AppState{
		Nodes:         []model.Node{},
		Subscriptions: []model.Subscription{},
		Routing: model.RoutingConfig{
			Mode:      model.RoutingModeRule,
			BypassLAN: true,
			BypassCN:  true,
			BlockAds:  true,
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
			MixedPort:       7890,
			ClashAPIPort:    9090,
			SystemProxy:     true,
			TunEnabled:      false,
			TunStack:        "gvisor",
			TunStrictRoute:  false,
			AutoHealthCheck:    true,
			AutoRollback:       true,
			AutoSelectBest:     true,
			MinimizeToTray:     true,
			AutoStart:          true,
			AutoConnectOnStart: true,
			AllowLAN:           false,
			CorePath:        "",
			Theme:           "dark",
			LogLevel:        "info",
		},
	}
}

func (s *Store) BaseDir() string {
	return s.baseDir
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}

	var loaded model.AppState
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return err
	}

	// Detect if newer tray/autostart booleans were absent in older state.json files
	var rawMap map[string]any
	_ = json.Unmarshal(raw, &rawMap)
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
	}

	// Fill safe defaults if fields are zeroed from older state files
	def := DefaultState()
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
	if loaded.Nodes == nil {
		loaded.Nodes = []model.Node{}
	}
	if loaded.Subscriptions == nil {
		loaded.Subscriptions = []model.Subscription{}
	}
	if loaded.Routing.CustomRules == nil {
		loaded.Routing.CustomRules = []model.RoutingRule{}
	}

	// Backfill GroupName on existing nodes from saved subscriptions
	subNameMap := make(map[string]string, len(loaded.Subscriptions))
	for _, sub := range loaded.Subscriptions {
		subNameMap[sub.ID] = sub.Name
	}
	for i := range loaded.Nodes {
		if loaded.Nodes[i].GroupName == "" && loaded.Nodes[i].SubscriptionID != "" {
			if name, ok := subNameMap[loaded.Nodes[i].SubscriptionID]; ok {
				loaded.Nodes[i].GroupName = name
			}
		}
	}

	s.state = loaded
	return nil
}

// GetState returns a deep-enough copy of the current state with guaranteed non-nil slices.
func (s *Store) GetState() model.AppState {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cp := s.state
	cp.Nodes = make([]model.Node, len(s.state.Nodes))
	copy(cp.Nodes, s.state.Nodes)

	cp.Subscriptions = make([]model.Subscription, len(s.state.Subscriptions))
	copy(cp.Subscriptions, s.state.Subscriptions)

	cp.Routing.CustomRules = make([]model.RoutingRule, len(s.state.Routing.CustomRules))
	copy(cp.Routing.CustomRules, s.state.Routing.CustomRules)

	return cp
}

// Update mutates the state under a write lock and persists it atomically.
func (s *Store) Update(fn func(*model.AppState)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fn(&s.state)
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := s.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.filePath)
}
