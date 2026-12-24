package model

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxNodeNameLength = 120
	MaxNodeHostLength = 253
)

// NodeOverride stores field-level user edits layered over subscription source values.
// Nil pointers mean "follow the subscription/source value"; non-nil pointers override it.
type NodeOverride struct {
	Name   *string `json:"name,omitempty"`
	Server *string `json:"server,omitempty"`
	Port   *int    `json:"port,omitempty"`
	SNI    *string `json:"sni,omitempty"`
	Host   *string `json:"host,omitempty"`
}

// NodeBaseValues summarizes the persisted source values for a node so the UI can show
// original values and restore labels without exposing the full raw node tree.
type NodeBaseValues struct {
	Name   string `json:"name"`
	Server string `json:"server"`
	Port   int    `json:"port"`
	SNI    string `json:"sni,omitempty"`
	Host   string `json:"host,omitempty"`
}

// IsZero reports whether the override has no field set.
func (o NodeOverride) IsZero() bool {
	return o.Name == nil && o.Server == nil && o.Port == nil && o.SNI == nil && o.Host == nil
}

// HasConnectionFields reports whether any connection-affecting field is overridden.
func (o NodeOverride) HasConnectionFields() bool {
	return o.Server != nil || o.Port != nil || o.SNI != nil || o.Host != nil
}

// NodeOverrideFor returns the override entry for the node's subscription scope.
func (s AppState) NodeOverrideFor(n Node) (NodeOverride, bool) {
	if len(s.NodeOverrides) == 0 || n.ID == "" {
		return NodeOverride{}, false
	}
	scope, ok := s.NodeOverrides[n.SubscriptionID]
	if !ok {
		return NodeOverride{}, false
	}
	ov, ok := scope[n.ID]
	if !ok || ov.IsZero() {
		return NodeOverride{}, false
	}
	return ov, true
}

// ApplyNodeOverride returns a copy of n with valid override fields applied.
// The original node ID is always preserved.
func ApplyNodeOverride(n Node, ov NodeOverride) Node {
	if ov.Name != nil {
		if v := strings.TrimSpace(*ov.Name); v != "" {
			n.Name = v
		}
	}
	if ov.Server != nil {
		if v := strings.TrimSpace(*ov.Server); v != "" {
			n.Server = v
		}
	}
	if ov.Port != nil && *ov.Port >= 1 && *ov.Port <= 65535 {
		n.Port = *ov.Port
	}
	if ov.SNI != nil {
		n.SNI = strings.TrimSpace(*ov.SNI)
	}
	if ov.Host != nil {
		n.Host = strings.TrimSpace(*ov.Host)
	}
	return n
}

// EffectiveNode returns the node projected through its override layer.
func (s AppState) EffectiveNode(n Node) Node {
	if ov, ok := s.NodeOverrideFor(n); ok {
		return ApplyNodeOverride(n, ov)
	}
	return n
}

// EffectiveNodes returns a copied slice with every node projected through nodeOverrides.
// The receiver and its persisted Nodes slice are never mutated.
func (s AppState) EffectiveNodes() []Node {
	out := make([]Node, len(s.Nodes))
	for i, n := range s.Nodes {
		out[i] = s.EffectiveNode(n)
	}
	return out
}

// NodeBaseValues returns a map keyed by node ID with the persisted source values.
func (s AppState) NodeBaseValues() map[string]NodeBaseValues {
	if len(s.Nodes) == 0 {
		return nil
	}
	out := make(map[string]NodeBaseValues, len(s.Nodes))
	for _, n := range s.Nodes {
		if n.ID == "" {
			continue
		}
		out[n.ID] = NodeBaseValues{
			Name:   n.Name,
			Server: n.Server,
			Port:   n.Port,
			SNI:    n.SNI,
			Host:   n.Host,
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// CloneNodeOverrides deep-copies the override map and pointer values.
func CloneNodeOverrides(in map[string]map[string]NodeOverride) map[string]map[string]NodeOverride {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]map[string]NodeOverride, len(in))
	for subID, scope := range in {
		if len(scope) == 0 {
			continue
		}
		cpScope := make(map[string]NodeOverride, len(scope))
		for nodeID, ov := range scope {
			if ov.IsZero() {
				continue
			}
			cp := NodeOverride{}
			if ov.Name != nil {
				v := *ov.Name
				cp.Name = &v
			}
			if ov.Server != nil {
				v := *ov.Server
				cp.Server = &v
			}
			if ov.Port != nil {
				v := *ov.Port
				cp.Port = &v
			}
			if ov.SNI != nil {
				v := *ov.SNI
				cp.SNI = &v
			}
			if ov.Host != nil {
				v := *ov.Host
				cp.Host = &v
			}
			cpScope[nodeID] = cp
		}
		if len(cpScope) > 0 {
			out[subID] = cpScope
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ValidateNodeName normalizes and validates a node display name override.
func ValidateNodeName(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", errors.New("节点名称不能为空")
	}
	if !utf8.ValidString(v) || utf8.RuneCountInString(v) > MaxNodeNameLength {
		return "", errors.New("节点名称过长或包含无效字符")
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return "", errors.New("节点名称不能包含控制字符")
		}
	}
	return v, nil
}

// ValidateNodeServer normalizes and validates a node server address (preferred domain or IP).
func ValidateNodeServer(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", errors.New("服务器地址不能为空")
	}
	if err := validateHost(v, "服务器地址"); err != nil {
		return "", err
	}
	return v, nil
}

// ValidateNodePort validates the node port range.
func ValidateNodePort(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("端口必须在 1-65535 之间")
	}
	return nil
}

// ValidateNodeSNI normalizes and validates a TLS SNI override. Empty string is allowed
// as an explicit override (clearing the source SNI).
func ValidateNodeSNI(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	if err := validateHost(v, "TLS 伪装域名（SNI）"); err != nil {
		return "", err
	}
	return v, nil
}

// ValidateNodeHost normalizes and validates a transport Host override. Empty string is
// allowed as an explicit override (removing a source Host header).
func ValidateNodeHost(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	if strings.ContainsAny(v, " \t\r\n/\\?#@") {
		return "", errors.New("传输 Host 格式无效")
	}
	if strings.HasPrefix(v, "[") {
		host, port, err := net.SplitHostPort(v)
		if err != nil {
			return "", errors.New("传输 Host 格式无效")
		}
		if err := validateHost(host, "传输 Host"); err != nil {
			return "", err
		}
		p, err := strconv.Atoi(port)
		if err != nil || p < 1 || p > 65535 {
			return "", errors.New("传输 Host 端口无效")
		}
		return v, nil
	}
	if strings.Count(v, ":") == 1 {
		host, port, _ := net.SplitHostPort(v)
		if host == "" {
			return "", errors.New("传输 Host 格式无效")
		}
		if err := validateHost(host, "传输 Host"); err != nil {
			return "", err
		}
		p, err := strconv.Atoi(port)
		if err != nil || p < 1 || p > 65535 {
			return "", errors.New("传输 Host 端口无效")
		}
		return v, nil
	}
	if err := validateHost(v, "传输 Host"); err != nil {
		return "", err
	}
	return v, nil
}

func validateHost(host string, label string) error {
	if len(host) > MaxNodeHostLength {
		return errors.New(label + "过长")
	}
	if strings.ContainsAny(host, " \t\r\n/\\?#@") {
		return errors.New(label + "格式无效")
	}
	if net.ParseIP(host) != nil {
		return nil
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, "..") {
		return errors.New(label + "格式无效")
	}
	trimmed := strings.TrimSuffix(host, ".")
	if trimmed == "" {
		return errors.New(label + "格式无效")
	}
	for _, part := range strings.Split(trimmed, ".") {
		if part == "" || len(part) > 63 {
			return errors.New(label + "格式无效")
		}
		if part[0] == '-' || part[len(part)-1] == '-' {
			return errors.New(label + "格式无效")
		}
		for _, r := range part {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-') {
				return errors.New(label + "格式无效")
			}
		}
	}
	return nil
}

// ValidateNodeOverride checks a fully materialized override entry.
func ValidateNodeOverride(ov NodeOverride) error {
	if ov.Name != nil {
		if _, err := ValidateNodeName(*ov.Name); err != nil {
			return err
		}
	}
	if ov.Server != nil {
		if _, err := ValidateNodeServer(*ov.Server); err != nil {
			return err
		}
	}
	if ov.Port != nil {
		if err := ValidateNodePort(*ov.Port); err != nil {
			return err
		}
	}
	if ov.SNI != nil {
		if _, err := ValidateNodeSNI(*ov.SNI); err != nil {
			return err
		}
	}
	if ov.Host != nil {
		if _, err := ValidateNodeHost(*ov.Host); err != nil {
			return err
		}
	}
	return nil
}

// NormalizeNodeOverrides drops empty entries and invalid fields while preserving valid overrides.
// It returns nil when no effective override remains.
func NormalizeNodeOverrides(in map[string]map[string]NodeOverride) map[string]map[string]NodeOverride {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]map[string]NodeOverride, len(in))
	for subID, scope := range in {
		if len(scope) == 0 {
			continue
		}
		cleanScope := make(map[string]NodeOverride, len(scope))
		for nodeID, ov := range scope {
			nodeID = strings.TrimSpace(nodeID)
			if nodeID == "" {
				continue
			}
			var clean NodeOverride
			if ov.Name != nil {
				if v, err := ValidateNodeName(*ov.Name); err == nil {
					clean.Name = &v
				}
			}
			if ov.Server != nil {
				if v, err := ValidateNodeServer(*ov.Server); err == nil {
					clean.Server = &v
				}
			}
			if ov.Port != nil && ValidateNodePort(*ov.Port) == nil {
				v := *ov.Port
				clean.Port = &v
			}
			if ov.SNI != nil {
				if v, err := ValidateNodeSNI(*ov.SNI); err == nil {
					clean.SNI = &v
				}
			}
			if ov.Host != nil {
				if v, err := ValidateNodeHost(*ov.Host); err == nil {
					clean.Host = &v
				}
			}
			if !clean.IsZero() {
				cleanScope[nodeID] = clean
			}
		}
		if len(cleanScope) > 0 {
			out[subID] = cleanScope
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
