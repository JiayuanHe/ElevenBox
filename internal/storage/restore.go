package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"elevenbox/internal/model"
)

// Snapshot includes buffered traffic and the private daily rankings omitted
// from the high-frequency UI reads.
func (s *Store) Snapshot(history bool) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state := s.state
	if !history {
		state.TrafficHistory = []model.DailyTrafficRecord{}
	}
	return json.Marshal(state)
}

// WriteAtomic writes data to a sibling temp file, fsyncs it to disk before closing,
// and atomically replaces path, leaving the existing destination intact on any failure.
func WriteAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".elevenbox-*")
	if err != nil {
		return err
	}
	tmpName := f.Name()
	defer os.Remove(tmpName)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	var renameErr error
	for attempt := 0; attempt < 3; attempt++ {
		if renameErr = os.Rename(tmpName, path); renameErr == nil {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return renameErr
}

// Restore holds the same lock as metering, settings, flush and directory
// changes. No fallible operation follows the state file replacement.
func (s *Store) Restore(next model.AppState, rulesOnly bool, expectedPath string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.filePath != expectedPath {
		return "", errors.New("数据目录已变更，请重新预览")
	}
	if rulesOnly {
		routing := next.Routing
		next = s.state
		next.Routing = routing
	} else {
		// A portable backup is not authority to select an executable or register URL schemes.
		next.Settings.CorePath = s.state.Settings.CorePath
		next.Settings.AssociateClashScheme = s.state.Settings.AssociateClashScheme
		next.Settings.AccentColor = model.NormalizeAccentColor(next.Settings.AccentColor)
	}
	next.BaseValues = nil
	next.NodeOverrides = model.NormalizeNodeOverrides(next.NodeOverrides)
	data, err := json.Marshal(next)
	if err != nil {
		return "", err
	}
	var checked model.AppState
	if err = json.Unmarshal(data, &checked); err != nil {
		return "", err
	}
	if checked.Routing.ServiceRoutes == nil {
		checked.Routing.ServiceRoutes = []model.ServiceRouteRule{}
	}
	normalizeTrafficHistory(&checked.TrafficHistory)

	coldNext := checked
	coldNext.TrafficHistory = []model.DailyTrafficRecord{}
	coldData, err := json.MarshalIndent(coldNext, "", "  ")
	if err != nil {
		return "", err
	}
	var trafficData []byte
	if !rulesOnly {
		trafficData, err = marshalTraffic(checked.TrafficHistory)
		if err != nil {
			return "", err
		}
	}

	prior, err := os.ReadFile(s.filePath)
	if os.IsNotExist(err) {
		priorCfg := s.state
		priorCfg.TrafficHistory = []model.DailyTrafficRecord{}
		prior, err = json.MarshalIndent(priorCfg, "", "  ")
	}
	if err != nil {
		return "", err
	}
	rollback := s.filePath + ".pre-restore.bak"
	if err = WriteAtomic(rollback, prior); err != nil {
		return "", err
	}
	if !rulesOnly {
		if priorTraffic, tErr := os.ReadFile(s.trafficPath()); tErr == nil && isValidJSONObject(priorTraffic) {
			_ = WriteAtomic(s.trafficPath()+".pre-restore.bak", priorTraffic)
		}
		if err = WriteAtomic(s.trafficPath(), trafficData); err != nil {
			return "", err
		}
	}
	if err = WriteAtomic(s.filePath, coldData); err != nil {
		return "", err
	}
	s.state = checked
	s.trafficDirty = false
	s.lastTrafficFlush = time.Now()
	return rollback, nil
}

func (s *Store) SaveHotkeys(keys model.HotkeySettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.state.Settings.Hotkeys
	s.state.Settings.Hotkeys = &keys
	if err := s.saveConfigLocked(); err != nil {
		s.state.Settings.Hotkeys = prev
		return err
	}
	return nil
}
