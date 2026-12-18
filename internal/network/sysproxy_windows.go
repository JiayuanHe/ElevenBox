//go:build windows

package network

import (
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const (
	internetSettingsKey       = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	internetOptionSettingsChg = 39
	internetOptionRefresh     = 37
	defaultBypassList         = "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;192.168.*;<local>"
)

var (
	wininetDLL          = syscall.NewLazyDLL("wininet.dll")
	internetSetOptionW  = wininetDLL.NewProc("InternetSetOptionW")
)

func setSystemProxy(enable bool, server string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if enable {
		if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
			return err
		}
		if err := k.SetStringValue("ProxyServer", server); err != nil {
			return err
		}
		if err := k.SetStringValue("ProxyOverride", defaultBypassList); err != nil {
			return err
		}
	} else {
		if err := k.SetDWordValue("ProxyEnable", 0); err != nil {
			return err
		}
	}

	// Notify Windows and browsers immediately
	_, _, _ = internetSetOptionW.Call(0, internetOptionSettingsChg, 0, 0)
	_, _, _ = internetSetOptionW.Call(0, internetOptionRefresh, 0, 0)
	return nil
}

func forceDisableSystemProxy() error {
	return setSystemProxy(false, "")
}

// disableSystemProxyIfOwned clears Windows system proxy only when ProxyServer still matches
// the address ElevenBox set, avoiding clobbering third-party proxy/capture tools.
func disableSystemProxyIfOwned(expectedServer string) (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()

	enabled, _, err := k.GetIntegerValue("ProxyEnable")
	if err == nil && enabled == 0 {
		return false, nil
	}

	if strings.TrimSpace(expectedServer) != "" {
		currentServer, _, err := k.GetStringValue("ProxyServer")
		if err != nil || !proxyServerMatches(currentServer, expectedServer) {
			return false, nil
		}
	}

	if err := k.SetDWordValue("ProxyEnable", 0); err != nil {
		return false, err
	}

	_, _, _ = internetSetOptionW.Call(0, internetOptionSettingsChg, 0, 0)
	_, _, _ = internetSetOptionW.Call(0, internetOptionRefresh, 0, 0)
	return true, nil
}

func proxyServerMatches(current, expected string) bool {
	c := strings.TrimSpace(strings.ToLower(current))
	e := strings.TrimSpace(strings.ToLower(expected))
	if c == "" || e == "" {
		return false
	}
	if c == e {
		return true
	}
	// Handle protocol-prefixed format such as "http=127.0.0.1:7890;https=127.0.0.1:7890"
	for _, part := range strings.Split(c, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 && strings.TrimSpace(kv[1]) == e {
			return true
		}
	}
	return false
}

func flushDNSCache() error {
	cmd := exec.Command("ipconfig", "/flushdns")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}
