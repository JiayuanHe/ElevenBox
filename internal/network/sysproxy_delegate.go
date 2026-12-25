package network

import (
	"strings"
	"sync"
)

// SysProxyHelper is the optional privileged macOS helper used to apply or restore
// system proxy settings without prompting for a password on every call.
type SysProxyHelper interface {
	Available() bool
	Installed() bool
	Install() error
	Apply(host string, port int, bypass []string) error
	Restore(services []SysProxyServiceSnapshot) error
	ForceClear() error
}

// SysProxyServiceSnapshot is the structured restore payload sent to the helper.
// Nil HTTP/HTTPS/SOCKS pointers and RestoreBypass=false mean that field must be left unchanged.
type SysProxyServiceSnapshot struct {
	Service       string
	HTTP          *SysProxyEndpointSnapshot
	HTTPS         *SysProxyEndpointSnapshot
	SOCKS         *SysProxyEndpointSnapshot
	Bypass        []string
	RestoreBypass bool
}

type SysProxyEndpointSnapshot struct {
	Enabled bool
	Host    string
	Port    int
}

var (
	sysProxyHelperMu sync.RWMutex
	sysProxyHelper   SysProxyHelper
)

func SetSysProxyHelper(h SysProxyHelper) {
	sysProxyHelperMu.Lock()
	sysProxyHelper = h
	sysProxyHelperMu.Unlock()
}

func currentSysProxyHelper() SysProxyHelper {
	sysProxyHelperMu.RLock()
	defer sysProxyHelperMu.RUnlock()
	return sysProxyHelper
}

func isAuthCancelled(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "user canceled") ||
		strings.Contains(lower, "user cancelled") ||
		strings.Contains(lower, "-128") ||
		strings.Contains(msg, "已取消") ||
		strings.Contains(msg, "取消了系统授权") ||
		strings.Contains(msg, "取消了管理员授权")
}

func isApplyAuthAbort(err error) bool {
	if err == nil {
		return false
	}
	if isAuthCancelled(err) {
		return true
	}
	return errorsIsPermission(err)
}
