package config

import (
	"errors"
	"strings"
)

const tunIPv6FallbackLog = "检测到宿主 IPv6 不可用或 TUN IPv6 初始化/路由失败，已自动降级为仅 IPv4 地址重试一次，避免断网"

// IsIPv6TUNFailure reports whether a TUN start error is caused by host IPv6 being unavailable.
func IsIPv6TUNFailure(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	ipv6Hints := []string{
		"ipv6",
		"inet6",
		"af_inet6",
		"address family not supported",
		"protocol not supported",
		"ipv6 is disabled",
		"ipv6 disabled",
		"no ipv6",
	}
	hasIPv6 := false
	for _, hint := range ipv6Hints {
		if strings.Contains(s, hint) {
			hasIPv6 = true
			break
		}
	}
	if !hasIPv6 {
		return false
	}
	tunHints := []string{"tun", "route", "interface", "wintun", "utun", "configure", "address"}
	for _, hint := range tunHints {
		if strings.Contains(s, hint) {
			return true
		}
	}
	return strings.Contains(s, "protocol not supported") || strings.Contains(s, "address family not supported")
}

// RetryTUNStart starts dual-stack TUN first and retries once with IPv4-only addresses after an IPv6 TUN failure.
func RetryTUNStart(start func(forceIPv4Only bool) error, log func(string)) error {
	if start == nil {
		return errors.New("missing TUN start function")
	}
	err := start(false)
	if err == nil || !IsIPv6TUNFailure(err) {
		return err
	}
	if log != nil {
		log(tunIPv6FallbackLog + "：" + err.Error())
	}
	return start(true)
}

// TUNIPv6FallbackLog is the diagnostic line written before the IPv4-only retry.
func TUNIPv6FallbackLog() string {
	return tunIPv6FallbackLog
}
