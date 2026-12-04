//go:build windows

package network

import (
	"os/exec"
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

func flushDNSCache() error {
	cmd := exec.Command("ipconfig", "/flushdns")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}
