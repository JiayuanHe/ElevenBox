//go:build windows

package network

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const (
	autoStartRunKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValueKey = "ElevenBox"
)

// SetAutoStart enables or disables Windows startup launch for the current user.
func SetAutoStart(enable bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, autoStartRunKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if !enable {
		err := k.DeleteValue(autoStartValueKey)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if abs, err := filepath.Abs(exePath); err == nil {
		exePath = abs
	}

	cmdLine := fmt.Sprintf(`"%s" --autostart`, exePath)
	return k.SetStringValue(autoStartValueKey, cmdLine)
}
