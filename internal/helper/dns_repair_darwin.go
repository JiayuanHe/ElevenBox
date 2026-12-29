//go:build darwin

package helper

import (
	"net"
	"os/exec"
	"strings"
)

func recoverHelperDNS() error {
	if err := resetHelperStaleDNS(); err != nil {
		return err
	}
	_ = exec.Command("dscacheutil", "-flushcache").Run()
	_ = exec.Command("killall", "-HUP", "mDNSResponder").Run()
	return nil
}

func resetHelperStaleDNS() error {
	services, err := listHelperNetworkServices()
	if err != nil {
		return err
	}
	for _, svc := range selectHelperActiveServices(services) {
		out, getErr := exec.Command(networkSetupBin, "-getdnsservers", svc).Output()
		if getErr != nil {
			continue
		}
		if !helperDNSNeedsReset(parseHelperDNSServers(string(out))) {
			continue
		}
		if err := runNetworkSetupHelper("-setdnsservers", svc, "Empty"); err != nil {
			return err
		}
	}
	return nil
}

func parseHelperDNSServers(output string) []string {
	raw := strings.TrimSpace(output)
	if raw == "" {
		return nil
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "there aren't any dns servers") {
		return nil
	}
	var servers []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			servers = append(servers, line)
		}
	}
	return servers
}

func helperDNSNeedsReset(servers []string) bool {
	for _, server := range servers {
		host := strings.TrimSpace(server)
		if strings.HasPrefix(host, "172.23.") || strings.HasPrefix(strings.ToLower(host), "fdfe:dcba:9876:") {
			return true
		}
		ip := net.ParseIP(host)
		if ip == nil {
			continue
		}
		if v4 := ip.To4(); v4 != nil && v4[0] == 172 && v4[1] == 23 {
			return true
		}
		if strings.HasPrefix(strings.ToLower(ip.String()), "fdfe:dcba:9876:") {
			return true
		}
	}
	return false
}
