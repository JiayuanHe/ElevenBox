//go:build darwin

package network

import (
	"errors"
	"fmt"
	"net"
	"os/exec"
	"slices"
	"sort"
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

var proxyKinds = []string{"webproxy", "securewebproxy", "socksfirewallproxy"}

type proxyEntry struct {
	Enabled    bool
	Host, Port string
}
type serviceSnapshot struct {
	Service string
	Entries map[string]proxyEntry
	Bypass  []string
}
type proxySnapshot struct{ Services []serviceSnapshot }

func getProxy(svc, kind string) (proxyEntry, error) {
	out, err := exec.Command("networksetup", "-get"+kind, svc).Output()
	if err != nil {
		return proxyEntry{}, err
	}
	raw := string(out)
	if !strings.Contains(raw, "Enabled:") || strings.Contains(raw, "Authenticated Proxy Enabled: 1") {
		return proxyEntry{}, fmt.Errorf("无法无损接管 %s 的 %s 认证代理", svc, kind)
	}
	enabled, host, port := parseNetworkSetupProxy(raw)
	return proxyEntry{enabled, host, port}, nil
}
func getBypass(svc string) ([]string, error) {
	out, err := exec.Command("networksetup", "-getproxybypassdomains", svc).Output()
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" || strings.HasPrefix(raw, "There aren't any bypass domains") {
		return nil, nil
	}
	return strings.Split(raw, "\n"), nil
}

func captureProxy() (proxySnapshot, error) {
	var snap proxySnapshot
	services, err := listEnabledNetworkServices()
	if err != nil {
		return snap, err
	}
	for _, svc := range selectActiveNetworkServices(services) {
		entry := serviceSnapshot{Service: svc, Entries: map[string]proxyEntry{}}
		for _, kind := range proxyKinds {
			v, err := getProxy(svc, kind)
			if err != nil {
				return snap, err
			}
			entry.Entries[kind] = v
		}
		entry.Bypass, err = getBypass(svc)
		if err != nil {
			return snap, err
		}
		snap.Services = append(snap.Services, entry)
	}
	if len(snap.Services) == 0 {
		return snap, errors.New("未找到可配置的网络服务")
	}
	return snap, nil
}

func runNetworkSetup(args ...string) error {
	out, err := exec.Command("networksetup", args...).CombinedOutput()
	return formatNetworkSetupError(args, out, err)
}

func runNetworkSetupWithAdmin(commands [][]string) error {
	script := buildAdminOsascriptCommand(commands)
	if script == "" {
		return nil
	}
	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	return formatAdminOsascriptError(out, err)
}

func runNetworkSetupBatch(commands [][]string) error {
	for _, args := range commands {
		if len(args) == 0 {
			continue
		}
		if err := runNetworkSetup(args...); err != nil {
			if errors.Is(err, errNetworkSetupPermission) {
				return runNetworkSetupWithAdmin(commands)
			}
			return err
		}
	}
	return nil
}

func proxyEntryCommands(svc, kind string, v proxyEntry) [][]string {
	var cmds [][]string
	if v.Host != "" {
		cmds = append(cmds, []string{"-set" + kind, svc, v.Host, v.Port})
	}
	mode := "off"
	if v.Enabled {
		mode = "on"
	}
	cmds = append(cmds, []string{"-set" + kind + "state", svc, mode})
	return cmds
}

func bypassCommand(svc string, entries []string) []string {
	if len(entries) == 0 {
		entries = []string{"Empty"}
	}
	return append([]string{"-setproxybypassdomains", svc}, entries...)
}

func (snap proxySnapshot) apply(server string) error {
	host, port, err := net.SplitHostPort(server)
	if err != nil {
		return err
	}
	var cmds [][]string
	for _, svc := range snap.Services {
		for _, kind := range proxyKinds {
			cmds = append(cmds, proxyEntryCommands(svc.Service, kind, proxyEntry{true, host, port})...)
		}
		cmds = append(cmds, bypassCommand(svc.Service, darwinBypassDomains))
	}
	return runNetworkSetupBatch(cmds)
}

func sameBypass(a, b []string) bool {
	a = slices.Clone(a)
	b = slices.Clone(b)
	sort.Strings(a)
	sort.Strings(b)
	return slices.Equal(a, b)
}

func (snap proxySnapshot) restore(server string) (bool, error) {
	host, port, err := net.SplitHostPort(server)
	if err != nil {
		return false, err
	}
	var failures []error
	var restoreCmds [][]string
	for _, svc := range snap.Services {
		owned := []string{}
		for _, kind := range proxyKinds {
			current, err := getProxy(svc.Service, kind)
			if err != nil {
				failures = append(failures, err)
				continue
			}
			if current.Enabled && current.Host == host && current.Port == port {
				owned = append(owned, kind)
			}
		}
		if len(owned) > 0 {
			bypass, err := getBypass(svc.Service)
			if err == nil && sameBypass(bypass, darwinBypassDomains) {
				restoreCmds = append(restoreCmds, bypassCommand(svc.Service, svc.Bypass))
			} else if err != nil {
				failures = append(failures, err)
				continue
			}
		}
		for _, kind := range owned {
			restoreCmds = append(restoreCmds, proxyEntryCommands(svc.Service, kind, svc.Entries[kind])...)
		}
	}
	changed := false
	if len(restoreCmds) > 0 {
		if err := runNetworkSetupBatch(restoreCmds); err != nil {
			failures = append(failures, err)
		} else {
			changed = true
		}
	}
	return changed, errors.Join(failures...)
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
	services, err := listEnabledNetworkServices()
	if err != nil {
		return err
	}
	var cmds [][]string
	for _, svc := range services {
		for _, kind := range proxyKinds {
			cmds = append(cmds, proxyEntryCommands(svc, kind, proxyEntry{})...)
		}
	}
	return runNetworkSetupBatch(cmds)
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
