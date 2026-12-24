package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"elevenbox/internal/model"
)

// NodeOverrideResult is returned by UpdateNodeOverride / ResetNodeOverride.
type NodeOverrideResult struct {
	OK          bool       `json:"ok"`
	Reconnected bool       `json:"reconnected"`
	Node        model.Node `json:"node"`
	HasOverride bool       `json:"hasOverride"`
	Error       string     `json:"error,omitempty"`
}

// NodeOverridePatch is a field-level patch for a node override.
// For JSON callers: omitted field = unchanged, null = clear override (restore source value),
// non-null value = set override.
type NodeOverridePatch struct {
	Name   *string `json:"name,omitempty"`
	Server *string `json:"server,omitempty"`
	Port   *int    `json:"port,omitempty"`
	SNI    *string `json:"sni,omitempty"`
	Host   *string `json:"host,omitempty"`

	present map[string]bool
}

// UnmarshalJSON tracks which fields were explicitly present (including null clear markers).
func (p *NodeOverridePatch) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return errors.New("节点覆写参数格式无效")
	}
	p.Name, p.Server, p.Port, p.SNI, p.Host = nil, nil, nil, nil, nil
	p.present = make(map[string]bool, len(raw))
	for key, value := range raw {
		switch key {
		case "name":
			p.present[key] = true
			if err := decodeOverrideString(value, &p.Name); err != nil {
				return errors.New("节点名称参数格式无效")
			}
		case "server":
			p.present[key] = true
			if err := decodeOverrideString(value, &p.Server); err != nil {
				return errors.New("服务器地址参数格式无效")
			}
		case "port":
			p.present[key] = true
			if isJSONNull(value) {
				p.Port = nil
				continue
			}
			var port int
			if err := json.Unmarshal(value, &port); err != nil {
				return errors.New("端口参数格式无效")
			}
			p.Port = &port
		case "sni":
			p.present[key] = true
			if err := decodeOverrideString(value, &p.SNI); err != nil {
				return errors.New("TLS SNI 参数格式无效")
			}
		case "host":
			p.present[key] = true
			if err := decodeOverrideString(value, &p.Host); err != nil {
				return errors.New("传输 Host 参数格式无效")
			}
		default:
			return fmt.Errorf("不支持的节点覆写字段: %s", key)
		}
	}
	return nil
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func decodeOverrideString(raw json.RawMessage, dst **string) error {
	if isJSONNull(raw) {
		*dst = nil
		return nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*dst = &value
	return nil
}

func (p NodeOverridePatch) fieldSet(name string) bool {
	if p.present != nil {
		return p.present[name]
	}
	switch name {
	case "name":
		return p.Name != nil
	case "server":
		return p.Server != nil
	case "port":
		return p.Port != nil
	case "sni":
		return p.SNI != nil
	case "host":
		return p.Host != nil
	default:
		return false
	}
}

func applyNodeOverridePatch(base model.NodeOverride, patch NodeOverridePatch) (model.NodeOverride, error) {
	next := base
	if patch.fieldSet("name") {
		if patch.Name == nil {
			next.Name = nil
		} else {
			value, err := model.ValidateNodeName(*patch.Name)
			if err != nil {
				return next, err
			}
			next.Name = &value
		}
	}
	if patch.fieldSet("server") {
		if patch.Server == nil {
			next.Server = nil
		} else {
			value, err := model.ValidateNodeServer(*patch.Server)
			if err != nil {
				return next, err
			}
			next.Server = &value
		}
	}
	if patch.fieldSet("port") {
		if patch.Port == nil {
			next.Port = nil
		} else {
			if err := model.ValidateNodePort(*patch.Port); err != nil {
				return next, err
			}
			value := *patch.Port
			next.Port = &value
		}
	}
	if patch.fieldSet("sni") {
		if patch.SNI == nil {
			next.SNI = nil
		} else {
			value, err := model.ValidateNodeSNI(*patch.SNI)
			if err != nil {
				return next, err
			}
			next.SNI = &value
		}
	}
	if patch.fieldSet("host") {
		if patch.Host == nil {
			next.Host = nil
		} else {
			value, err := model.ValidateNodeHost(*patch.Host)
			if err != nil {
				return next, err
			}
			next.Host = &value
		}
	}
	return next, nil
}

func nodeConnectionChanged(before, after model.Node) bool {
	return before.Server != after.Server ||
		before.Port != after.Port ||
		before.SNI != after.SNI ||
		before.Host != after.Host
}

// applySelectedBestNode merges measured metrics back onto the persisted raw nodes while
// keeping any override values out of the persisted Nodes slice.
func applySelectedBestNode(s *model.AppState, tested []model.Node, bestID string) {
	mergeNodeMetrics(s.Nodes, tested)
	s.SelectedNodeID = bestID
}

// applyTestedNodeMetrics copies only measured metrics back onto the persisted raw node.
func applyTestedNodeMetrics(s *model.AppState, nodeID string, tested model.Node) {
	for i := range s.Nodes {
		if s.Nodes[i].ID == nodeID {
			s.Nodes[i].LatencyMs = tested.LatencyMs
			s.Nodes[i].SpeedBps = tested.SpeedBps
			return
		}
	}
}

func (a *App) reconnectAfterNodeChange(changed bool) (bool, error) {
	if !changed || a.runner == nil || !a.runner.IsRunning() {
		return false, nil
	}
	a.mu.Lock()
	a.exit.invalidate()
	a.mu.Unlock()
	if err := a.Connect(); err != nil {
		return false, err
	}
	return true, nil
}

// UpdateNodeOverride applies a field-level override patch to a node.
// Editing connection fields of a node while the core is running triggers a hot reconnect.
func (a *App) UpdateNodeOverride(nodeID string, patch NodeOverridePatch) (NodeOverrideResult, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return NodeOverrideResult{OK: false, Error: "节点 ID 不能为空"}, errors.New("节点 ID 不能为空")
	}
	var updated model.Node
	var before model.Node
	var applyErr error
	var connChanged bool
	var hasOverride bool

	err := a.store.Update(func(s *model.AppState) {
		idx := -1
		for i := range s.Nodes {
			if s.Nodes[i].ID == nodeID {
				idx = i
				break
			}
		}
		if idx < 0 {
			applyErr = errors.New("未找到该节点")
			return
		}
		before = s.EffectiveNode(s.Nodes[idx])
		subID := s.Nodes[idx].SubscriptionID
		var base model.NodeOverride
		if s.NodeOverrides != nil && s.NodeOverrides[subID] != nil {
			base = s.NodeOverrides[subID][nodeID]
		}
		next, err := applyNodeOverridePatch(base, patch)
		if err != nil {
			applyErr = err
			return
		}
		if next.IsZero() {
			if scope := s.NodeOverrides[subID]; scope != nil {
				delete(scope, nodeID)
				if len(scope) == 0 {
					delete(s.NodeOverrides, subID)
				}
			}
			if len(s.NodeOverrides) == 0 {
				s.NodeOverrides = nil
			}
		} else {
			if s.NodeOverrides == nil {
				s.NodeOverrides = map[string]map[string]model.NodeOverride{}
			}
			if s.NodeOverrides[subID] == nil {
				s.NodeOverrides[subID] = map[string]model.NodeOverride{}
			}
			s.NodeOverrides[subID][nodeID] = next
		}
		updated = s.EffectiveNode(s.Nodes[idx])
		hasOverride = !next.IsZero()
		connChanged = nodeConnectionChanged(before, updated)
	})
	if err != nil {
		return NodeOverrideResult{OK: false, Error: err.Error()}, err
	}
	if applyErr != nil {
		return NodeOverrideResult{OK: false, Error: applyErr.Error()}, applyErr
	}
	reconnected, err := a.reconnectAfterNodeChange(connChanged)
	if err != nil {
		return NodeOverrideResult{OK: false, Reconnected: false, Node: updated, HasOverride: hasOverride, Error: err.Error()}, fmt.Errorf("节点配置已保存，但自动重连失败：%w", err)
	}
	if a.runner != nil {
		a.runner.AddLog("info", "node", fmt.Sprintf("已保存节点「%s」的自定义配置", updated.Name))
	}
	return NodeOverrideResult{OK: true, Reconnected: reconnected, Node: updated, HasOverride: hasOverride}, nil
}

// ResetNodeOverride clears all overrides for a node and restores subscription/import source values.
func (a *App) ResetNodeOverride(nodeID string) (NodeOverrideResult, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return NodeOverrideResult{OK: false, Error: "节点 ID 不能为空"}, errors.New("节点 ID 不能为空")
	}
	var updated model.Node
	var before model.Node
	var findErr error
	var connChanged bool

	err := a.store.Update(func(s *model.AppState) {
		idx := -1
		for i := range s.Nodes {
			if s.Nodes[i].ID == nodeID {
				idx = i
				break
			}
		}
		if idx < 0 {
			findErr = errors.New("未找到该节点")
			return
		}
		before = s.EffectiveNode(s.Nodes[idx])
		subID := s.Nodes[idx].SubscriptionID
		if len(s.NodeOverrides) > 0 {
			if scope := s.NodeOverrides[subID]; scope != nil {
				delete(scope, nodeID)
				if len(scope) == 0 {
					delete(s.NodeOverrides, subID)
				}
			}
			if len(s.NodeOverrides) == 0 {
				s.NodeOverrides = nil
			}
		}
		updated = s.EffectiveNode(s.Nodes[idx])
		connChanged = nodeConnectionChanged(before, updated)
	})
	if err != nil {
		return NodeOverrideResult{OK: false, Error: err.Error()}, err
	}
	if findErr != nil {
		return NodeOverrideResult{OK: false, Error: findErr.Error()}, findErr
	}
	reconnected, err := a.reconnectAfterNodeChange(connChanged)
	if err != nil {
		return NodeOverrideResult{OK: false, Reconnected: false, Node: updated, HasOverride: false, Error: err.Error()}, fmt.Errorf("已恢复订阅原值，但自动重连失败：%w", err)
	}
	if a.runner != nil {
		a.runner.AddLog("info", "node", fmt.Sprintf("已恢复节点「%s」的订阅原值", updated.Name))
	}
	return NodeOverrideResult{OK: true, Reconnected: reconnected, Node: updated, HasOverride: false}, nil
}

func countUnmatchedOverrides(s *model.AppState, subID string) int {
	scope := s.NodeOverrides[subID]
	if len(scope) == 0 {
		return 0
	}
	present := make(map[string]bool, len(s.Nodes))
	for _, n := range s.Nodes {
		if n.SubscriptionID == subID {
			present[n.ID] = true
		}
	}
	count := 0
	for nodeID := range scope {
		if !present[nodeID] {
			count++
		}
	}
	return count
}

func removeNodeOverride(s *model.AppState, subID, nodeID string) {
	if len(s.NodeOverrides) == 0 {
		return
	}
	if scope := s.NodeOverrides[subID]; scope != nil {
		delete(scope, nodeID)
		if len(scope) == 0 {
			delete(s.NodeOverrides, subID)
		}
	}
	// Node IDs are unique in state.Nodes; clean stale entries with the same ID in other scopes.
	for sid, scope := range s.NodeOverrides {
		if sid == subID {
			continue
		}
		if _, ok := scope[nodeID]; ok {
			delete(scope, nodeID)
			if len(scope) == 0 {
				delete(s.NodeOverrides, sid)
			}
		}
	}
	if len(s.NodeOverrides) == 0 {
		s.NodeOverrides = nil
	}
}

func removeSubscriptionOverrides(s *model.AppState, subID string, removedNodeIDs []string) {
	if len(s.NodeOverrides) == 0 {
		return
	}
	delete(s.NodeOverrides, subID)
	if len(removedNodeIDs) > 0 {
		removed := make(map[string]bool, len(removedNodeIDs))
		for _, id := range removedNodeIDs {
			removed[id] = true
		}
		for sid, scope := range s.NodeOverrides {
			if sid == subID {
				continue
			}
			for nodeID := range scope {
				if removed[nodeID] {
					delete(scope, nodeID)
				}
			}
			if len(scope) == 0 {
				delete(s.NodeOverrides, sid)
			}
		}
	}
	if len(s.NodeOverrides) == 0 {
		s.NodeOverrides = nil
	}
}
