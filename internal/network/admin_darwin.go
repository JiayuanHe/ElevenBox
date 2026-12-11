//go:build darwin

package network

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// IsAdmin returns true if the current process runs with root privileges (euid 0).
func IsAdmin() bool {
	return os.Geteuid() == 0
}

// RelaunchAsAdmin prompts macOS administrator authorization via osascript and restarts ElevenBox elevated,
// preserving the user's HOME directory so state/config remains under the user's ~/.elevenbox folder.
func RelaunchAsAdmin() error {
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

	homeDir, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(homeDir) == "" {
		homeDir = os.Getenv("HOME")
	}

	shellCmd := fmt.Sprintf(
		"HOME=%s nohup %s --wait-pid=%d --wait-restart >/dev/null 2>&1 &",
		shellSingleQuote(homeDir),
		shellSingleQuote(exePath),
		os.Getpid(),
	)
	appleScript := fmt.Sprintf(`do shell script "%s" with administrator privileges`, escapeAppleScriptString(shellCmd))

	out, err := exec.Command("osascript", "-e", appleScript).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func escapeAppleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}
