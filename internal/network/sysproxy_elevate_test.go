package network

import (
	"errors"
	"testing"
)

type fakeSysProxyHelper struct {
	installCalls int
	installErr   error
	available    bool
	readyAfter   int
	probes       int
}

func (f *fakeSysProxyHelper) Available() bool {
	f.probes++
	if f.readyAfter > 0 && f.probes >= f.readyAfter {
		return true
	}
	return f.available
}
func (f *fakeSysProxyHelper) Installed() bool { return true }
func (f *fakeSysProxyHelper) Install() error {
	f.installCalls++
	return f.installErr
}
func (f *fakeSysProxyHelper) Apply(string, int, []string) error { return nil }
func (f *fakeSysProxyHelper) Restore([]SysProxyServiceSnapshot) error {
	return nil
}
func (f *fakeSysProxyHelper) ForceClear() error { return nil }

func TestElevateInstallWaitReadyFailureSkipsAdmin(t *testing.T) {
	helper := &fakeSysProxyHelper{installErr: errors.New("等待 Helper 服务就绪超时")}
	adminCalls := 0
	err := elevateAfterUserPermission(true, helper, func() error {
		adminCalls++
		return nil
	}, func() {})
	if err == nil {
		t.Fatal("expected not-ready error")
	}
	if helper.installCalls != 1 {
		t.Fatalf("install calls=%d", helper.installCalls)
	}
	if adminCalls != 0 {
		t.Fatalf("admin osascript must not run after helper install, calls=%d", adminCalls)
	}
	if !errors.Is(err, errHelperNotReady) {
		t.Fatalf("expected helper-not-ready error, got %v", err)
	}
}

func TestElevateInstallCancelSkipsAdmin(t *testing.T) {
	helper := &fakeSysProxyHelper{installErr: errors.New("已取消管理员授权")}
	adminCalls := 0
	err := elevateAfterUserPermission(true, helper, func() error {
		adminCalls++
		return nil
	}, func() {})
	if err == nil || !isAuthCancelled(err) {
		t.Fatalf("expected cancel error, got %v", err)
	}
	if adminCalls != 0 {
		t.Fatalf("cancel must not open a second admin prompt, calls=%d", adminCalls)
	}
}

func TestElevateRetriesReadyProbeOnce(t *testing.T) {
	helper := &fakeSysProxyHelper{installErr: errors.New("等待 Helper 服务就绪超时"), readyAfter: 2}
	adminCalls := 0
	err := elevateAfterUserPermission(true, helper, func() error {
		adminCalls++
		return nil
	}, func() {})
	if !errors.Is(err, errHelperReadyRetry) {
		t.Fatalf("slow helper should become ready on retry, got %v", err)
	}
	if adminCalls != 0 {
		t.Fatal("retry success must not fall back to admin")
	}
}
