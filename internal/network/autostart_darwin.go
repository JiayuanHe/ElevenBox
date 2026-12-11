//go:build darwin

package network

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const darwinLaunchAgentLabel = "com.elevenbox.desktop"

// SetAutoStart enables or disables macOS LaunchAgent login startup for the current user.
func SetAutoStart(enable bool) error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	launchAgentsDir := filepath.Join(homeDir, "Library", "LaunchAgents")
	plistPath := filepath.Join(launchAgentsDir, darwinLaunchAgentLabel+".plist")

	if !enable {
		if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil {
		exePath = resolved
	}
	if abs, absErr := filepath.Abs(exePath); absErr == nil {
		exePath = abs
	}

	if err := os.MkdirAll(launchAgentsDir, 0o755); err != nil {
		return err
	}

	var escapedExe strings.Builder
	if err := xml.EscapeText(&escapedExe, []byte(exePath)); err != nil {
		return err
	}

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>--autostart</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<false/>
	<key>ProcessType</key>
	<string>Interactive</string>
</dict>
</plist>
`, darwinLaunchAgentLabel, escapedExe.String())

	return os.WriteFile(plistPath, []byte(plist), 0o644)
}
