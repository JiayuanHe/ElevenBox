//go:build darwin

package network

import (
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"
)

var darwinBypassDomains = []string{
	"localhost",
	"127.0.0.1",
	"127.0.0.0/8",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"169.254.0.0/16",
	"::1",
	"*.local",
}

func setSystemProxy(enable bool, server string) error {
	services, err := listEnabledNetworkServices()
	if err != nil {
		return err
	}
	if len(services) == 0 {
		services = []string{"Wi-Fi", "Ethernet"}
	}

	if !enable {
		var firstErr error
		for _, svc := range services {
			for _, flag := range []string{"-setwebproxystate", "-setsecurewebproxystate", "-setsocksfirewallproxystate"} {
				if err := exec.Command("networksetup", flag, svc, "off").Run(); err != nil && firstErr == nil {
					firstErr = err
				}
			}
		}
		return firstErr
	}

	host, port, err := net.SplitHostPort(server)
	if err != nil || host == "" || port == "" {
		return fmt.Errorf("无效的代理地址: %s", server)
	}

	targets := selectActiveNetworkServices(services)
	configured := 0
	var lastErr error

	for _, svc := range targets {
		cmds := [][]string{
			{"-setwebproxy", svc, host, port},
			{"-setsecurewebproxy", svc, host, port},
			{"-setsocksfirewallproxy", svc, host, port},
			{"-setwebproxystate", svc, "on"},
			{"-setsecurewebproxystate", svc, "on"},
			{"-setsocksfirewallproxystate", svc, "on"},
			append([]string{"-setproxybypassdomains", svc}, darwinBypassDomains...),
		}
		svcOK := true
		for _, args := range cmds {
			if err := exec.Command("networksetup", args...).Run(); err != nil {
				lastErr = err
				svcOK = false
				break
			}
		}
		if svcOK {
			configured++
		}
	}

	if configured == 0 {
		if lastErr != nil {
			return lastErr
		}
		return errors.New("未找到可配置系统代理的活跃 macOS 网络服务")
	}
	return nil
}

func listEnabledNetworkServices() ([]string, error) {
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return nil, err
	}
	var services []string
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "An asterisk") || strings.HasPrefix(line, "*") {
			continue
		}
		services = append(services, line)
	}
	return services, nil
}

func selectActiveNetworkServices(services []string) []string {
	var activePhysical []string
	var activeOther []string

	for _, svc := range services {
		if !serviceHasActiveIPv4(svc) {
			continue
		}
		if isVirtualOrSecondaryService(svc) {
			activeOther = append(activeOther, svc)
		} else {
			activePhysical = append(activePhysical, svc)
		}
	}

	if len(activePhysical) > 0 {
		return activePhysical
	}
	if len(activeOther) > 0 {
		return activeOther
	}

	var fallback []string
	for _, svc := range services {
		lower := strings.ToLower(svc)
		if strings.Contains(lower, "wi-fi") ||
			strings.Contains(lower, "ethernet") ||
			strings.Contains(lower, "lan") ||
			strings.Contains(lower, "usb") ||
			strings.Contains(lower, "thunderbolt") {
			fallback = append(fallback, svc)
		}
	}
	if len(fallback) > 0 {
		return fallback
	}
	return services
}

func serviceHasActiveIPv4(svc string) bool {
	out, err := exec.Command("networksetup", "-getinfo", svc).Output()
	if err != nil {
		return false
	}
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "IP address:") {
			ipStr := strings.TrimSpace(strings.TrimPrefix(line, "IP address:"))
			if ip := net.ParseIP(ipStr); ip != nil && ip.To4() != nil {
				return true
			}
		}
	}
	return false
}

func isVirtualOrSecondaryService(svc string) bool {
	lower := strings.ToLower(svc)
	return strings.Contains(lower, "bluetooth") ||
		strings.Contains(lower, "bridge") ||
		strings.Contains(lower, "vpn") ||
		strings.Contains(lower, "utun")
}

func forceDisableSystemProxy() error {
	return setSystemProxy(false, "")
}

// disableSystemProxyIfOwned turns off macOS proxy toggles only on interfaces/protocols
// whose Server:Port matches the address ElevenBox configured.
func disableSystemProxyIfOwned(expectedServer string) (bool, error) {
	expectedHost, expectedPort, err := net.SplitHostPort(strings.TrimSpace(expectedServer))
	if err != nil || expectedHost == "" || expectedPort == "" {
		err = setSystemProxy(false, "")
		return err == nil, err
	}

	services, err := listEnabledNetworkServices()
	if err != nil {
		return false, err
	}
	if len(services) == 0 {
		services = []string{"Wi-Fi", "Ethernet"}
	}

	type proxyCheck struct {
		getFlag string
		setFlag string
	}
	checks := []proxyCheck{
		{"-getwebproxy", "-setwebproxystate"},
		{"-getsecurewebproxy", "-setsecurewebproxystate"},
		{"-getsocksfirewallproxy", "-setsocksfirewallproxystate"},
	}

	clearedAny := false
	var firstErr error
	for _, svc := range services {
		for _, chk := range checks {
			out, err := exec.Command("networksetup", chk.getFlag, svc).Output()
			if err != nil {
				continue
			}
			enabled, host, port := parseNetworkSetupProxy(string(out))
			if enabled && strings.EqualFold(host, expectedHost) && port == expectedPort {
				if err := exec.Command("networksetup", chk.setFlag, svc, "off").Run(); err != nil {
					if firstErr == nil {
						firstErr = err
					}
				} else {
					clearedAny = true
				}
			}
		}
	}
	return clearedAny, firstErr
}

func parseNetworkSetupProxy(output string) (enabled bool, server string, port string) {
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "Enabled:") {
			val := strings.TrimSpace(strings.TrimPrefix(line, "Enabled:"))
			enabled = strings.EqualFold(val, "Yes")
		} else if strings.HasPrefix(line, "Server:") {
			server = strings.TrimSpace(strings.TrimPrefix(line, "Server:"))
		} else if strings.HasPrefix(line, "Port:") {
			port = strings.TrimSpace(strings.TrimPrefix(line, "Port:"))
		}
	}
	return enabled, server, port
}

func flushDNSCache() error {
	err := exec.Command("dscacheutil", "-flushcache").Run()
	_ = exec.Command("killall", "-HUP", "mDNSResponder").Run()
	return err
}
