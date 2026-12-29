package config

import (
	"strings"

	"elevenbox/internal/model"
)

// ServicePreset is one builtin application/service route group.
type ServicePreset struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Badge   string   `json:"badge"`
	Domains []string `json:"domains"`
}

// BuiltinServicePresets is the single source of truth for the 9 service route groups.
var BuiltinServicePresets = []ServicePreset{
	{ID: "chatgpt", Name: "ChatGPT / OpenAI", Badge: "GPT", Domains: []string{"openai.com", "chatgpt.com", "oaistatic.com", "oaiusercontent.com", "auth0.openai.com"}},
	{ID: "claude", Name: "Claude / Anthropic", Badge: "CL", Domains: []string{"claude.ai", "anthropic.com", "claudeusercontent.com"}},
	{ID: "gemini", Name: "Gemini / AI Studio", Badge: "GM", Domains: []string{"gemini.google.com", "aistudio.google.com", "generativelanguage.googleapis.com", "notebooklm.google.com"}},
	{ID: "cursor", Name: "Cursor / Copilot", Badge: "CU", Domains: []string{"cursor.sh", "cursor.com", "githubcopilot.com", "copilot.github.com"}},
	{ID: "youtube", Name: "YouTube", Badge: "YT", Domains: []string{"youtube.com", "youtu.be", "googlevideo.com", "ytimg.com", "ggpht.com"}},
	{ID: "netflix", Name: "Netflix", Badge: "NF", Domains: []string{"netflix.com", "nflxvideo.net", "nflximg.net", "nflxext.com"}},
	{ID: "telegram", Name: "Telegram", Badge: "TG", Domains: []string{"telegram.org", "t.me", "telegra.ph", "tdesktop.com"}},
	{ID: "x", Name: "X / Twitter", Badge: "X", Domains: []string{"x.com", "twitter.com", "twimg.com", "t.co"}},
	{ID: "github", Name: "GitHub", Badge: "GH", Domains: []string{"github.com", "githubusercontent.com", "githubassets.com"}},
}

// ServiceSceneTag returns the lightweight selector tag for a service route.
func ServiceSceneTag(serviceID string) string {
	return "scene-" + serviceID
}

// LookupServicePreset finds a builtin preset by id.
func LookupServicePreset(serviceID string) (ServicePreset, bool) {
	id := strings.TrimSpace(strings.ToLower(serviceID))
	for _, preset := range BuiltinServicePresets {
		if preset.ID == id {
			return preset, true
		}
	}
	return ServicePreset{}, false
}

// DomainMatchesSuffix reports whether domain equals suffix or is a subdomain of it.
func DomainMatchesSuffix(domain, suffix string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	suffix = strings.ToLower(strings.TrimSpace(suffix))
	if domain == "" || suffix == "" {
		return false
	}
	return domain == suffix || strings.HasSuffix(domain, "."+suffix)
}

// MatchServicePreset returns the first enabled service route whose preset domains match the host.
func MatchServicePreset(routes []model.ServiceRouteRule, domain string) (model.ServiceRouteRule, ServicePreset, bool) {
	for _, route := range routes {
		if !route.Enabled {
			continue
		}
		preset, ok := LookupServicePreset(route.ServiceID)
		if !ok {
			continue
		}
		for _, suffix := range preset.Domains {
			if DomainMatchesSuffix(domain, suffix) {
				return route, preset, true
			}
		}
	}
	return model.ServiceRouteRule{}, ServicePreset{}, false
}

// NodeByID finds a node in the given list.
func NodeByID(nodes []model.Node, id string) (model.Node, bool) {
	if id == "" {
		return model.Node{}, false
	}
	for _, n := range nodes {
		if n.ID == id {
			return n, true
		}
	}
	return model.Node{}, false
}

// RebindServiceRoutes keeps service routes attached after subscription refresh or node deletion.
// If the original node ID disappeared, it first rebinds by the same subscriptionId + nodeName.
// If that also fails, the stale nodeId is kept so the UI can show the fallback notice;
// compilers treat a missing node as the default "proxy" selector.
func RebindServiceRoutes(state *model.AppState) {
	if state == nil || len(state.Routing.ServiceRoutes) == 0 {
		return
	}
	for i := range state.Routing.ServiceRoutes {
		route := &state.Routing.ServiceRoutes[i]
		if strings.TrimSpace(route.NodeID) == "" {
			continue
		}
		if node, ok := NodeByID(state.Nodes, route.NodeID); ok {
			if node.Name != "" {
				route.NodeName = node.Name
			}
			if node.SubscriptionID != "" {
				route.SubscriptionID = node.SubscriptionID
			}
			continue
		}
		if route.SubscriptionID == "" || strings.TrimSpace(route.NodeName) == "" {
			continue
		}
		for _, n := range state.Nodes {
			if n.SubscriptionID == route.SubscriptionID && n.Name == route.NodeName {
				route.NodeID = n.ID
				break
			}
		}
	}
}

// NormalizeServiceRoutes drops unknown presets, fills enabled defaults, and removes duplicates.
func NormalizeServiceRoutes(routes []model.ServiceRouteRule) []model.ServiceRouteRule {
	if len(routes) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(routes))
	out := make([]model.ServiceRouteRule, 0, len(routes))
	for _, route := range routes {
		preset, ok := LookupServicePreset(route.ServiceID)
		if !ok {
			continue
		}
		if _, exists := seen[preset.ID]; exists {
			continue
		}
		seen[preset.ID] = struct{}{}
		route.ServiceID = preset.ID
		route.NodeID = strings.TrimSpace(route.NodeID)
		route.NodeName = strings.TrimSpace(route.NodeName)
		route.SubscriptionID = strings.TrimSpace(route.SubscriptionID)
		out = append(out, route)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
