package main

import (
	"elevenbox/internal/helper"
	"elevenbox/internal/network"
)

type helperSysProxy struct {
	client *helper.Client
}

func (h helperSysProxy) Available() bool {
	return h.client != nil && h.client.IsAvailable()
}

func (h helperSysProxy) Installed() bool {
	return h.client != nil && h.client.IsInstalled()
}

func (h helperSysProxy) Install() error {
	return helper.InstallElevated()
}

func (h helperSysProxy) Apply(host string, port int, bypass []string) error {
	if h.client == nil {
		return errHelperClientMissing
	}
	return h.client.ApplySystemProxy(helper.SysProxyApplyRequest{Host: host, Port: port, Bypass: bypass})
}

func (h helperSysProxy) Restore(services []network.SysProxyServiceSnapshot) error {
	if h.client == nil {
		return errHelperClientMissing
	}
	req := helper.SysProxyRestoreRequest{Services: make([]helper.SysProxyServiceState, 0, len(services))}
	for _, svc := range services {
		item := helper.SysProxyServiceState{
			Service:       svc.Service,
			RestoreBypass: svc.RestoreBypass,
		}
		if svc.HTTP != nil {
			item.HTTP = &helper.SysProxyEndpoint{Enabled: svc.HTTP.Enabled, Host: svc.HTTP.Host, Port: svc.HTTP.Port}
		}
		if svc.HTTPS != nil {
			item.HTTPS = &helper.SysProxyEndpoint{Enabled: svc.HTTPS.Enabled, Host: svc.HTTPS.Host, Port: svc.HTTPS.Port}
		}
		if svc.SOCKS != nil {
			item.SOCKS = &helper.SysProxyEndpoint{Enabled: svc.SOCKS.Enabled, Host: svc.SOCKS.Host, Port: svc.SOCKS.Port}
		}
		if svc.RestoreBypass {
			item.Bypass = append([]string(nil), svc.Bypass...)
		}
		req.Services = append(req.Services, item)
	}
	return h.client.RestoreSystemProxy(req)
}

func (h helperSysProxy) ForceClear() error {
	if h.client == nil {
		return errHelperClientMissing
	}
	return h.client.ForceClearSystemProxy()
}

var errHelperClientMissing = helperClientMissingError{}

type helperClientMissingError struct{}

func (helperClientMissingError) Error() string { return "Helper 客户端未初始化" }
