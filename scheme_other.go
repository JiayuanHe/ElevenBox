//go:build !windows

package main

import (
	"errors"
	"os"
	"runtime"
	"strings"
)

func setScheme(name string, enabled bool) error {
	if name == "elevenbox" || !enabled {
		return nil
	}
	return errors.New("请使用系统默认应用设置，或复制订阅链接后手动导入")
}
func schemeStatus() SchemeAssociationStatus {
	exe, _ := os.Executable()
	return SchemeAssociationStatus{ElevenboxRegistered: runtime.GOOS == "darwin" && strings.Contains(exe, ".app/Contents/MacOS/"), Supported: runtime.GOOS == "darwin", NeedsSystemSettings: true, Detail: "应用包声明 elevenbox://。第三方协议由系统管理，请使用系统默认应用选择器或复制链接手动导入。"}
}
