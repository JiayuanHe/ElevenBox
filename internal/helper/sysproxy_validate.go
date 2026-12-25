package helper

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"unicode"
)

const maxSysProxyBypass = 64

var errSysProxyHelperUnsupported = errors.New("system proxy helper is not supported on this platform")

func validateSysProxyHost(host string) error {
	switch host {
	case "", "127.0.0.1", "::1":
		return nil
	default:
		return fmt.Errorf("invalid proxy host")
	}
}

func validateSysProxyPort(port int) error {
	if port == 0 || (port >= 1 && port <= 65535) {
		return nil
	}
	return fmt.Errorf("invalid proxy port")
}

func validateSysProxyServiceName(service string, allowed map[string]struct{}) error {
	if service == "" || strings.HasPrefix(service, "-") {
		return fmt.Errorf("invalid network service")
	}
	if strings.ContainsAny(service, "\x00\r\n") {
		return fmt.Errorf("invalid network service")
	}
	if allowed != nil {
		if _, ok := allowed[service]; !ok {
			return fmt.Errorf("unknown network service")
		}
	}
	return nil
}

func validateSysProxyBypass(entries []string) error {
	if len(entries) > maxSysProxyBypass {
		return fmt.Errorf("too many bypass entries")
	}
	for _, entry := range entries {
		if err := validateSysProxyBypassEntry(entry); err != nil {
			return err
		}
	}
	return nil
}

// validateSysProxyRestoreBypass 宽松校验：还原的是用户系统里原有的 bypass，
// 其格式不可控（如 "*"、"192.168.*"、".local"、"169.254/16"、含下划线等），
// 不能用严格的主机名规则拒绝，否则会导致“恢复系统代理失败 invalid bypass entry”。
// helper 以 exec 直接传参，不经过 shell，这里只拦截参数注入与控制字符。
func validateSysProxyRestoreBypass(entries []string) error {
	if len(entries) > 1024 {
		return fmt.Errorf("too many bypass entries")
	}
	for _, entry := range entries {
		if entry == "" || strings.HasPrefix(entry, "-") || len(entry) > 512 {
			return fmt.Errorf("invalid bypass entry")
		}
		for _, r := range entry {
			if r < 32 || r == 127 || unicode.IsSpace(r) {
				return fmt.Errorf("invalid bypass entry")
			}
		}
	}
	return nil
}

func validateSysProxyBypassEntry(entry string) error {
	if entry == "" {
		return fmt.Errorf("invalid bypass entry")
	}
	if strings.HasPrefix(entry, "-") {
		return fmt.Errorf("invalid bypass entry")
	}
	if entry == "Empty" {
		return nil
	}
	for _, r := range entry {
		if r < 32 || r == 127 || unicode.IsSpace(r) {
			return fmt.Errorf("invalid bypass entry")
		}
	}
	if strings.ContainsAny(entry, ";&|`$<>\\\"'") {
		return fmt.Errorf("invalid bypass entry")
	}
	if ip := net.ParseIP(entry); ip != nil {
		return nil
	}
	if _, _, err := net.ParseCIDR(entry); err == nil {
		return nil
	}
	if strings.HasPrefix(entry, "*.") {
		return validateSysProxyHostname(entry[2:])
	}
	return validateSysProxyHostname(entry)
}

func validateSysProxyHostname(host string) error {
	if host == "" || len(host) > 253 {
		return fmt.Errorf("invalid bypass entry")
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return fmt.Errorf("invalid bypass entry")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return fmt.Errorf("invalid bypass entry")
		}
		for i, r := range label {
			if r > unicode.MaxASCII {
				return fmt.Errorf("invalid bypass entry")
			}
			ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-'
			if !ok {
				return fmt.Errorf("invalid bypass entry")
			}
			if (i == 0 || i == len(label)-1) && r == '-' {
				return fmt.Errorf("invalid bypass entry")
			}
		}
	}
	return nil
}

func validateSysProxyApply(req SysProxyApplyRequest) error {
	if err := validateSysProxyHost(req.Host); err != nil {
		return err
	}
	if err := validateSysProxyPort(req.Port); err != nil {
		return err
	}
	if req.Host == "" || req.Port == 0 {
		if req.Host != "" || req.Port != 0 {
			return fmt.Errorf("invalid proxy endpoint")
		}
	}
	return validateSysProxyBypass(req.Bypass)
}

func validateSysProxyRestoreHost(host string) error {
	if host == "" {
		return nil
	}
	if strings.HasPrefix(host, "-") || len(host) > 253 {
		return fmt.Errorf("invalid proxy host")
	}
	for _, r := range host {
		if r < 32 || r == 127 || unicode.IsSpace(r) {
			return fmt.Errorf("invalid proxy host")
		}
	}
	if strings.ContainsAny(host, ";&|`$<>\\\"'") {
		return fmt.Errorf("invalid proxy host")
	}
	if ip := net.ParseIP(host); ip != nil {
		return nil
	}
	if err := validateSysProxyHostname(host); err != nil {
		return fmt.Errorf("invalid proxy host")
	}
	return nil
}

func validateSysProxyEndpoint(ep SysProxyEndpoint) error {
	if err := validateSysProxyRestoreHost(ep.Host); err != nil {
		return err
	}
	if err := validateSysProxyPort(ep.Port); err != nil {
		return err
	}
	if ep.Enabled && (ep.Host == "" || ep.Port == 0) {
		return fmt.Errorf("invalid proxy endpoint")
	}
	return nil
}

func sysProxyServiceHasRestoreTarget(svc SysProxyServiceState) bool {
	return svc.HTTP != nil || svc.HTTPS != nil || svc.SOCKS != nil || svc.RestoreBypass
}

func validateSysProxyRestore(req SysProxyRestoreRequest, allowed map[string]struct{}) error {
	if len(req.Services) == 0 {
		return fmt.Errorf("missing restore services")
	}
	if len(req.Services) > 64 {
		return fmt.Errorf("too many restore services")
	}
	seen := map[string]struct{}{}
	for _, svc := range req.Services {
		if err := validateSysProxyServiceName(svc.Service, allowed); err != nil {
			return err
		}
		if _, ok := seen[svc.Service]; ok {
			return fmt.Errorf("duplicate network service")
		}
		seen[svc.Service] = struct{}{}
		if !sysProxyServiceHasRestoreTarget(svc) {
			return fmt.Errorf("missing restore targets")
		}
		if svc.HTTP != nil {
			if err := validateSysProxyEndpoint(*svc.HTTP); err != nil {
				return err
			}
		}
		if svc.HTTPS != nil {
			if err := validateSysProxyEndpoint(*svc.HTTPS); err != nil {
				return err
			}
		}
		if svc.SOCKS != nil {
			if err := validateSysProxyEndpoint(*svc.SOCKS); err != nil {
				return err
			}
		}
		if svc.RestoreBypass {
			if err := validateSysProxyRestoreBypass(svc.Bypass); err != nil {
				return err
			}
		}
	}
	return nil
}
