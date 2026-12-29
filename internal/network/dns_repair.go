package network

import (
	"net"
	"strings"
)

func parseNetworkSetupDNSServers(output string) []string {
	raw := strings.TrimSpace(output)
	if raw == "" {
		return nil
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "there aren't any dns servers") || strings.Contains(lower, "aren't any dns servers set") {
		return nil
	}
	var servers []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		servers = append(servers, line)
	}
	return servers
}

func dnsServerLooksLikeElevenBoxTUN(server string) bool {
	host := strings.TrimSpace(server)
	if host == "" {
		return false
	}
	if strings.HasPrefix(host, "172.23.") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return strings.HasPrefix(strings.ToLower(host), "fdfe:dcba:9876:")
	}
	if v4 := ip.To4(); v4 != nil {
		return v4[0] == 172 && v4[1] == 23
	}
	return strings.HasPrefix(strings.ToLower(ip.String()), "fdfe:dcba:9876:")
}

func dnsServersNeedElevenBoxReset(servers []string) bool {
	for _, server := range servers {
		if dnsServerLooksLikeElevenBoxTUN(server) {
			return true
		}
	}
	return false
}
