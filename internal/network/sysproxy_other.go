//go:build !windows && !darwin

package network

import (
	"net"
	"os/exec"
	"runtime"
	"strings"
)

func setSystemProxy(enable bool, server string) error {
	switch runtime.GOOS {
	case "linux":
		if enable {
			host, port, _ := net.SplitHostPort(server)
			_ = exec.Command("gsettings", "set", "org.gnome.system.proxy", "mode", "manual").Run()
			_ = exec.Command("gsettings", "set", "org.gnome.system.proxy.http", "host", host).Run()
			_ = exec.Command("gsettings", "set", "org.gnome.system.proxy.http", "port", port).Run()
			_ = exec.Command("gsettings", "set", "org.gnome.system.proxy.https", "host", host).Run()
			_ = exec.Command("gsettings", "set", "org.gnome.system.proxy.https", "port", port).Run()
		} else {
			_ = exec.Command("gsettings", "set", "org.gnome.system.proxy", "mode", "none").Run()
		}
		return nil
	default:
		_ = strings.TrimSpace(server)
		return nil
	}
}

func forceDisableSystemProxy() error {
	return setSystemProxy(false, "")
}

type proxySnapshot struct{}

func captureProxy() (proxySnapshot, error)    { return proxySnapshot{}, nil }
func (proxySnapshot) apply(addr string) error { return setSystemProxy(true, addr) }
func (proxySnapshot) restore(_ string) (bool, error) {
	err := setSystemProxy(false, "")
	return err == nil, err
}

func resetStaleElevenBoxDNS() []string { return nil }

func flushDNSCache() error {
	return nil
}
