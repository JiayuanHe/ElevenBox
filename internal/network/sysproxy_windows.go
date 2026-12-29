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
	wininetDLL         = syscall.NewLazyDLL("wininet.dll")
	internetSetOptionW = wininetDLL.NewProc("InternetSetOptionW")
)

type proxySnapshot struct {
	Enabled  *uint32
	Server   *string
	Override *string
}

func captureProxy() (proxySnapshot, error) {
	var snap proxySnapshot
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return snap, err
	}
	defer k.Close()
	val, _, err := k.GetIntegerValue("ProxyEnable")
	if err == nil {
		v := uint32(val)
		snap.Enabled = &v
	} else if err != registry.ErrNotExist {
		return snap, err
	}
	for name, target := range map[string]**string{"ProxyServer": &snap.Server, "ProxyOverride": &snap.Override} {
		v, _, err := k.GetStringValue(name)
		if err == nil {
			*target = &v
		} else if err != registry.ErrNotExist {
			return snap, err
		}
	}
	return snap, nil
}

func updateProxy(fn func(registry.Key) error) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	err = fn(k)
	internetSetOptionW.Call(0, internetOptionSettingsChg, 0, 0)
	internetSetOptionW.Call(0, internetOptionRefresh, 0, 0)
	return err
}

func (proxySnapshot) apply(server string) error {
	return updateProxy(func(k registry.Key) error {
		if err := k.SetStringValue("ProxyServer", server); err != nil {
			return err
		}
		if err := k.SetStringValue("ProxyOverride", defaultBypassList); err != nil {
			return err
		}
		return k.SetDWordValue("ProxyEnable", 1)
	})
}

func forceDisableSystemProxy() error {
	return updateProxy(func(k registry.Key) error { return k.SetDWordValue("ProxyEnable", 0) })
}

func deleteIfPresent(k registry.Key, name string) error {
	err := k.DeleteValue(name)
	if err == registry.ErrNotExist {
		return nil
	}
	return err
}

func (before proxySnapshot) restore(expected string) (bool, error) {
	changed := false
	err := updateProxy(func(k registry.Key) error {
		current, _, err := k.GetStringValue("ProxyServer")
		if err == registry.ErrNotExist {
			return nil
		}
		if err != nil {
			return err
		}
		if !proxyServerMatches(current, expected) {
			return nil
		}
		changed = true
		override, _, err := k.GetStringValue("ProxyOverride")
		if err != nil && err != registry.ErrNotExist {
			return err
		}
		if override == defaultBypassList {
			if before.Override == nil {
				err = deleteIfPresent(k, "ProxyOverride")
			} else {
				err = k.SetStringValue("ProxyOverride", *before.Override)
			}
			if err != nil {
				return err
			}
		}
		enabled, _, err := k.GetIntegerValue("ProxyEnable")
		if err != nil && err != registry.ErrNotExist {
			return err
		}
		// Preserve an explicit disable by the user while ElevenBox was active.
		if enabled == 1 {
			if before.Enabled == nil {
				err = deleteIfPresent(k, "ProxyEnable")
			} else {
				err = k.SetDWordValue("ProxyEnable", *before.Enabled)
			}
			if err != nil {
				return err
			}
		}
		if before.Server == nil {
			return deleteIfPresent(k, "ProxyServer")
		}
		return k.SetStringValue("ProxyServer", *before.Server)
	})
	return changed, err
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
	matched := false
	for _, part := range strings.Split(c, ";") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 || strings.TrimSpace(kv[0]) == "" || strings.TrimSpace(kv[1]) != e {
			return false
		}
		matched = true
	}
	return matched
}

func resetStaleElevenBoxDNS() []string { return nil }

func flushDNSCache() error {
	cmd := exec.Command("ipconfig", "/flushdns")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}
