//go:build !darwin

package helper

func applySystemProxyHelper(SysProxyApplyRequest) error {
	return errSysProxyHelperUnsupported
}

func restoreSystemProxyHelper(SysProxyRestoreRequest) error {
	return errSysProxyHelperUnsupported
}

func forceClearSystemProxyHelper() error {
	return errSysProxyHelperUnsupported
}
