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
	"time"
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
	out, err := exec.Command("/usr/sbin/networksetup", "-get"+kind, svc).Output()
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
	out, err := exec.Command("/usr/sbin/networksetup", "-getproxybypassdomains", svc).Output()
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" || strings.HasPrefix(raw, "There aren't any bypass domains") {
		return nil, nil
	}
	var entries []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		// 丢弃无法安全回写的条目（空、以 - 开头会被当作参数）
		if line == "" || strings.HasPrefix(line, "-") {
			continue
		}
		entries = append(entries, line)
	}
	return entries, nil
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
	out, err := exec.Command("/usr/sbin/networksetup", args...).CombinedOutput()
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

func runNetworkSetupBatchUser(commands [][]string) error {
	for _, args := range commands {
		if len(args) == 0 {
			continue
		}
		if err := runNetworkSetup(args...); err != nil {
			return err
		}
	}
	return nil
}

func runNetworkSetupBatch(commands [][]string, allowInstall bool) error {
	if err := runNetworkSetupBatchUser(commands); err != nil {
		if !errors.Is(err, errNetworkSetupPermission) {
			return err
		}
		return elevateNetworkSetup(commands, allowInstall)
	}
	return nil
}

func elevateNetworkSetup(commands [][]string, allowInstall bool) error {
	return elevateAfterUserPermission(allowInstall, currentSysProxyHelper(), func() error {
		return runNetworkSetupWithAdmin(commands)
	}, func() {
		time.Sleep(400 * time.Millisecond)
	})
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
	portNum := 0
	if _, err := fmt.Sscanf(port, "%d", &portNum); err != nil {
		return err
	}
	if helper := currentSysProxyHelper(); helper != nil && helper.Available() {
		return helper.Apply(host, portNum, darwinBypassDomains)
	}
	cmds := snap.applyCommands(host, port)
	if err := runNetworkSetupBatch(cmds, true); err != nil {
		if errors.Is(err, errHelperReadyRetry) {
			if helper := currentSysProxyHelper(); helper != nil && helper.Available() {
				return helper.Apply(host, portNum, darwinBypassDomains)
			}
		}
		return err
	}
	return nil
}

func (snap proxySnapshot) applyCommands(host, port string) [][]string {
	var cmds [][]string
	for _, svc := range snap.Services {
		for _, kind := range proxyKinds {
			cmds = append(cmds, proxyEntryCommands(svc.Service, kind, proxyEntry{true, host, port})...)
		}
		cmds = append(cmds, bypassCommand(svc.Service, darwinBypassDomains))
	}
	return cmds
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
	if snap.matchesCurrentState() {
		return false, nil
	}
	var failures []error
	var restoreCmds [][]string
	var helperPlans []SysProxyServiceSnapshot
	for _, svc := range snap.Services {
		current := map[string]proxyKindState{}
		before := map[string]proxyKindState{}
		skipService := false
		for _, kind := range proxyKinds {
			got, err := getProxy(svc.Service, kind)
			if err != nil {
				failures = append(failures, err)
				skipService = true
				break
			}
			current[kind] = proxyKindState{Enabled: got.Enabled, Host: got.Host, Port: got.Port}
			entry := svc.Entries[kind]
			before[kind] = proxyKindState{Enabled: entry.Enabled, Host: entry.Host, Port: entry.Port}
		}
		if skipService {
			continue
		}
		bypass, err := getBypass(svc.Service)
		currentBypassOK := err == nil
		if err != nil {
			failures = append(failures, err)
		}
		plan := planOwnedRestore(svc.Service, before, current, svc.Bypass, bypass, currentBypassOK, host, port, darwinBypassDomains)
		if plan.empty() {
			continue
		}
		helperPlans = append(helperPlans, plan.helperSnapshot())
		if plan.RestoreBypass {
			restoreCmds = append(restoreCmds, bypassCommand(svc.Service, svc.Bypass))
		}
		if plan.HTTP != nil {
			restoreCmds = append(restoreCmds, proxyEntryCommands(svc.Service, "webproxy", svc.Entries["webproxy"])...)
		}
		if plan.HTTPS != nil {
			restoreCmds = append(restoreCmds, proxyEntryCommands(svc.Service, "securewebproxy", svc.Entries["securewebproxy"])...)
		}
		if plan.SOCKS != nil {
			restoreCmds = append(restoreCmds, proxyEntryCommands(svc.Service, "socksfirewallproxy", svc.Entries["socksfirewallproxy"])...)
		}
	}
	changed := false
	if len(restoreCmds) > 0 {
		if helper := currentSysProxyHelper(); helper != nil && helper.Available() {
			if err := helper.Restore(helperPlans); err != nil {
				failures = append(failures, err)
			} else {
				changed = true
			}
		} else if err := runNetworkSetupBatch(restoreCmds, false); err != nil {
			failures = append(failures, err)
		} else {
			changed = true
		}
	}
	return changed, errors.Join(failures...)
}

func (p ownedRestorePlan) helperSnapshot() SysProxyServiceSnapshot {
	item := SysProxyServiceSnapshot{Service: p.Service, RestoreBypass: p.RestoreBypass}
	if p.RestoreBypass {
		item.Bypass = append([]string(nil), p.Bypass...)
	}
	if p.HTTP != nil {
		ep := endpointFromKind(*p.HTTP)
		item.HTTP = &ep
	}
	if p.HTTPS != nil {
		ep := endpointFromKind(*p.HTTPS)
		item.HTTPS = &ep
	}
	if p.SOCKS != nil {
		ep := endpointFromKind(*p.SOCKS)
		item.SOCKS = &ep
	}
	return item
}

func endpointFromKind(v proxyKindState) SysProxyEndpointSnapshot {
	port := 0
	if v.Port != "" {
		_, _ = fmt.Sscanf(v.Port, "%d", &port)
	}
	return SysProxyEndpointSnapshot{Enabled: v.Enabled, Host: v.Host, Port: port}
}

func (snap proxySnapshot) matchesCurrentState() bool {
	if len(snap.Services) == 0 {
		return false
	}
	for _, svc := range snap.Services {
		for _, kind := range proxyKinds {
			current, err := getProxy(svc.Service, kind)
			if err != nil {
				return false
			}
			want := svc.Entries[kind]
			if current.Enabled != want.Enabled || current.Host != want.Host || current.Port != want.Port {
				return false
			}
		}
		bypass, err := getBypass(svc.Service)
		if err != nil || !sameBypass(bypass, svc.Bypass) {
			return false
		}
	}
	return true
}

func listEnabledNetworkServices() ([]string, error) {
	out, err := exec.Command("/usr/sbin/networksetup", "-listallnetworkservices").Output()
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
	out, err := exec.Command("/usr/sbin/networksetup", "-getinfo", svc).Output()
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
	if helper := currentSysProxyHelper(); helper != nil && helper.Available() {
		return helper.ForceClear()
	}
	return runNetworkSetupBatch(cmds, false)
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

func resetStaleElevenBoxDNS() []string {
	var actions []string
	services, err := listEnabledNetworkServices()
	if err != nil {
		actions = append(actions, "检查活跃网络服务 DNS 失败: "+err.Error())
		return actions
	}
	for _, svc := range selectActiveNetworkServices(services) {
		out, getErr := exec.Command("/usr/sbin/networksetup", "-getdnsservers", svc).Output()
		if getErr != nil {
			actions = append(actions, "读取 "+svc+" DNS 失败: "+getErr.Error())
			continue
		}
		if !dnsServersNeedElevenBoxReset(parseNetworkSetupDNSServers(string(out))) {
			continue
		}
		if setErr := runNetworkSetup("-setdnsservers", svc, "Empty"); setErr != nil {
			actions = append(actions, "重置 "+svc+" DNS 失败: "+setErr.Error())
			continue
		}
		actions = append(actions, "已将 "+svc+" 的残留 ElevenBox DNS 恢复为 Empty")
	}
	return actions
}
