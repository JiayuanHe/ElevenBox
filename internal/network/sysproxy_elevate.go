package network

import (
	"errors"
	"fmt"
)

var errHelperReadyRetry = errors.New("helper ready")
var errHelperNotReady = errors.New("后台免密授权服务已完成系统授权，但尚未就绪。请稍后重试，或前往设置页修复重装")

func finishHelperInstall(installErr error, ready func() bool, pause func()) error {
	if ready != nil && ready() {
		return errHelperReadyRetry
	}
	if pause != nil {
		pause()
	}
	if ready != nil && ready() {
		return errHelperReadyRetry
	}
	if installErr != nil && isAuthCancelled(installErr) {
		return installErr
	}
	if installErr != nil {
		return fmt.Errorf("%w：%v", errHelperNotReady, installErr)
	}
	return errHelperNotReady
}

func elevateAfterUserPermission(allowInstall bool, helper SysProxyHelper, admin func() error, pause func()) error {
	if allowInstall && helper != nil {
		installErr := helper.Install()
		return finishHelperInstall(installErr, helper.Available, pause)
	}
	if admin == nil {
		return errors.New("缺少管理员授权回退")
	}
	return admin()
}
