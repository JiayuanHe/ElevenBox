//go:build !windows

package network

import (
	"net"
	"os/exec"
	"runtime"
	"strings"
)

func setSystemProxy(enable bool, server string) error {
	switch runtime.GOOS {
	case "darwin":
		host, port, _ := net.SplitHostPort(server)
		services := []string{"Wi-Fi", "Ethernet"}
		for _, svc := range services {
			if enable {
				_ = exec.Command("networksetup", "-setwebproxy", svc, host, port).Run()
				_ = exec.Command("networksetup", "-setsecurewebproxy", svc, host, port).Run()
				_ = exec.Command("networksetup", "-setwebproxystate", svc, "on").Run()
				_ = exec.Command("networksetup", "-setsecurewebproxystate", svc, "on").Run()
			} else {
				_ = exec.Command("networksetup", "-setwebproxystate", svc, "off").Run()
				_ = exec.Command("networksetup", "-setsecurewebproxystate", svc, "off").Run()
			}
		}
		return nil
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

func flushDNSCache() error {
	if runtime.GOOS == "darwin" {
		return exec.Command("dscacheutil", "-flushcache").Run()
	}
	return nil
}
