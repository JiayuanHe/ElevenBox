package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows/registry"
	"os"
	"strings"
)

const classes = `Software\Classes\`
const openCommand = `\shell\open\command`

func handler(scheme string) string {
	k, err := registry.OpenKey(registry.CURRENT_USER, classes+scheme+openCommand, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	value, _, _ := k.GetStringValue("")
	return value
}
func command() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return fmt.Sprintf(`"%s" "%%1"`, exe)
}
func ownsScheme(scheme string) bool {
	cmd := command()
	return cmd != "" && strings.EqualFold(handler(scheme), cmd)
}

func setScheme(scheme string, enabled bool) error {
	conflict := errors.New("协议已被其他程序注册，请在系统默认应用中选择，未覆盖原关联")
	root := classes + scheme
	if !enabled {
		if !ownsScheme(scheme) {
			return nil
		}
		for _, suffix := range []string{openCommand, `\shell\open`, `\shell`, ""} {
			if err := registry.DeleteKey(registry.CURRENT_USER, root+suffix); err != nil {
				return errors.New("无法撤销协议，请检查系统默认应用")
			}
		}
		return nil
	}
	if ownsScheme(scheme) {
		return nil
	}
	if scheme != "elevenbox" {
		if existing, err := registry.OpenKey(registry.CLASSES_ROOT, scheme, registry.READ); err == nil {
			existing.Close()
			return conflict
		}
	}
	fail := errors.New("注册协议失败，请检查当前用户权限")
	if command() == "" {
		return fail
	}
	k, exists, err := registry.CreateKey(registry.CURRENT_USER, root, registry.SET_VALUE)
	if err != nil {
		return fail
	}
	defer k.Close()
	if exists {
		return conflict
	}
	if k.SetStringValue("", "URL:ElevenBox "+scheme) != nil || k.SetStringValue("URL Protocol", "") != nil {
		return fail
	}
	child, _, err := registry.CreateKey(registry.CURRENT_USER, root+openCommand, registry.SET_VALUE)
	if err != nil {
		return fail
	}
	defer child.Close()
	if child.SetStringValue("", command()) != nil {
		return fail
	}
	return nil
}
func schemeStatus() SchemeAssociationStatus {
	return SchemeAssociationStatus{ElevenboxRegistered: ownsScheme("elevenbox"), ClashRegistered: ownsScheme("clash") && ownsScheme("clashmeta"), Supported: true, NeedsSystemSettings: true, Detail: "仅注册到当前用户。若已有其他处理程序，请前往 Windows 设置 → 应用 → 默认应用，按协议选择。"}
}
