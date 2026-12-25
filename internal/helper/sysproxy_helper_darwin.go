//go:build darwin

package helper

import (
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
)

const networkSetupBin = "/usr/sbin/networksetup"

var helperProxyKinds = []string{"webproxy", "securewebproxy", "socksfirewallproxy"}

func applySystemProxyHelper(req SysProxyApplyRequest) error {
	if err := validateSysProxyApply(req); err != nil {
		return err
	}
	if req.Host == "" || req.Port == 0 {
		return forceClearSystemProxyHelper()
	}
	services, err := listHelperNetworkServices()
	if err != nil {
		return err
	}
	active := selectHelperActiveServices(services)
	if len(active) == 0 {
		return fmt.Errorf("未找到可配置的网络服务")
	}
	bypass := req.Bypass
	if len(bypass) == 0 {
		bypass = []string{"Empty"}
	}
	port := strconv.Itoa(req.Port)
	for _, svc := range active {
		if err := validateSysProxyServiceName(svc, serviceSet(services)); err != nil {
			return err
		}
		for _, kind := range helperProxyKinds {
			if err := runNetworkSetupHelper("-set"+kind, svc, req.Host, port); err != nil {
				return err
			}
			if err := runNetworkSetupHelper("-set"+kind+"state", svc, "on"); err != nil {
				return err
			}
		}
		args := append([]string{"-setproxybypassdomains", svc}, bypass...)
		if err := runNetworkSetupHelper(args...); err != nil {
			return err
		}
	}
	return nil
}

func restoreSystemProxyHelper(req SysProxyRestoreRequest) error {
	services, err := listHelperNetworkServices()
	if err != nil {
		return err
	}
	allowed := serviceSet(services)
	if err := validateSysProxyRestore(req, allowed); err != nil {
		return err
	}
	for _, svc := range req.Services {
		if svc.HTTP != nil {
			if err := restoreHelperEndpoint(svc.Service, "webproxy", *svc.HTTP); err != nil {
				return err
			}
		}
		if svc.HTTPS != nil {
			if err := restoreHelperEndpoint(svc.Service, "securewebproxy", *svc.HTTPS); err != nil {
				return err
			}
		}
		if svc.SOCKS != nil {
			if err := restoreHelperEndpoint(svc.Service, "socksfirewallproxy", *svc.SOCKS); err != nil {
				return err
			}
		}
		if !svc.RestoreBypass {
			continue
		}
		bypass := svc.Bypass
		if len(bypass) == 0 {
			bypass = []string{"Empty"}
		}
		args := append([]string{"-setproxybypassdomains", svc.Service}, bypass...)
		if err := runNetworkSetupHelper(args...); err != nil {
			return err
		}
	}
	return nil
}

func forceClearSystemProxyHelper() error {
	services, err := listHelperNetworkServices()
	if err != nil {
		return err
	}
	allowed := serviceSet(services)
	for _, svc := range services {
		if err := validateSysProxyServiceName(svc, allowed); err != nil {
			return err
		}
		for _, kind := range helperProxyKinds {
			if err := runNetworkSetupHelper("-set"+kind+"state", svc, "off"); err != nil {
				return err
			}
		}
	}
	return nil
}

func restoreHelperEndpoint(service, kind string, ep SysProxyEndpoint) error {
	if ep.Host != "" && ep.Port > 0 {
		if err := runNetworkSetupHelper("-set"+kind, service, ep.Host, strconv.Itoa(ep.Port)); err != nil {
			return err
		}
	}
	mode := "off"
	if ep.Enabled {
		mode = "on"
	}
	return runNetworkSetupHelper("-set"+kind+"state", service, mode)
}

func runNetworkSetupHelper(args ...string) error {
	cmd := exec.Command(networkSetupBin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail != "" {
			return fmt.Errorf("networksetup 失败: %s", detail)
		}
		return err
	}
	return nil
}

func listHelperNetworkServices() ([]string, error) {
	out, err := exec.Command(networkSetupBin, "-listallnetworkservices").Output()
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

func serviceSet(services []string) map[string]struct{} {
	allowed := make(map[string]struct{}, len(services))
	for _, svc := range services {
		allowed[svc] = struct{}{}
	}
	return allowed
}

func selectHelperActiveServices(services []string) []string {
	var activePhysical []string
	var activeOther []string
	for _, svc := range services {
		if !helperServiceHasActiveIPv4(svc) {
			continue
		}
		if helperVirtualService(svc) {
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

func helperServiceHasActiveIPv4(svc string) bool {
	out, err := exec.Command(networkSetupBin, "-getinfo", svc).Output()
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

func helperVirtualService(svc string) bool {
	lower := strings.ToLower(svc)
	return strings.Contains(lower, "bluetooth") ||
		strings.Contains(lower, "bridge") ||
		strings.Contains(lower, "vpn") ||
		strings.Contains(lower, "utun")
}
