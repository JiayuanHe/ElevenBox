//go:build darwin

package helper

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	darwinHelperDir   = "/Library/Application Support/ElevenBox"
	darwinHelperBin   = "/Library/Application Support/ElevenBox/elevenbox-helper"
	darwinHelperToken = "/Library/Application Support/ElevenBox/helper.token"
	darwinPlistPath   = "/Library/LaunchDaemons/com.elevenbox.helper.plist"
)

func helperTokenPath() string {
	return darwinHelperToken
}

func helperAddrPath() string {
	return ""
}

func isHelperInstalled() bool {
	if _, err := os.Stat(darwinPlistPath); err != nil {
		return false
	}
	if _, err := os.Stat(darwinHelperToken); err != nil {
		return false
	}
	return true
}

func configureHelperCmd(_ *exec.Cmd) {}

func cleanupOrphanedCore(corePath string) {
	out, err := exec.Command("ps", "-axo", "pid=,args=").Output()
	if err != nil {
		return
	}

	absTarget := ""
	if strings.TrimSpace(corePath) != "" {
		if abs, err := filepath.Abs(corePath); err == nil {
			absTarget = abs
		} else {
			absTarget = corePath
		}
	}

	selfPID := os.Getpid()
	var killedPIDs []int
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 1 || pid == selfPID {
			continue
		}
		cmdPath := fields[1]
		fullArgs := strings.Join(fields[1:], " ")

		matchesOwnPath := absTarget != "" && cmdPath == absTarget
		matchesRuntimeCfg := filepath.Base(cmdPath) == "sing-box" &&
			strings.Contains(fullArgs, "runtime-sing-box.json") &&
			strings.Contains(fullArgs, ".elevenbox")
		if !matchesOwnPath && !matchesRuntimeCfg {
			continue
		}
		if err := syscall.Kill(pid, syscall.SIGTERM); err == nil {
			killedPIDs = append(killedPIDs, pid)
		}
	}
	if len(killedPIDs) == 0 {
		return
	}
	time.Sleep(250 * time.Millisecond)
	for _, pid := range killedPIDs {
		if err := syscall.Kill(pid, 0); err == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

// RunService runs the LaunchDaemon unix-socket HTTP server as root.
func RunService() error {
	tokBytes, err := os.ReadFile(darwinHelperToken)
	if err != nil {
		return fmt.Errorf("failed to read helper token: %w", err)
	}
	token := strings.TrimSpace(string(tokBytes))
	if token == "" {
		return errors.New("helper token is empty")
	}

	_ = os.Remove(DarwinSocketPath)
	ln, err := net.Listen("unix", DarwinSocketPath)
	if err != nil {
		return fmt.Errorf("failed to listen on unix socket: %w", err)
	}
	if err := os.Chmod(DarwinSocketPath, 0o666); err != nil {
		_ = ln.Close()
		return err
	}

	srv := NewServer(token)
	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		srv.StopCore()
		_ = httpSrv.Close()
		_ = os.Remove(DarwinSocketPath)
	}()

	err = httpSrv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// InstallLocal installs or upgrades the LaunchDaemon directly when already running as root.
func InstallLocal() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil {
		exePath = resolved
	}
	script, err := buildInstallShellScript(exePath)
	if err != nil {
		return err
	}
	out, err := exec.Command("/bin/sh", "-c", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// UninstallLocal removes the LaunchDaemon directly when running as root.
func UninstallLocal() error {
	script := buildUninstallShellScript()
	out, err := exec.Command("/bin/sh", "-c", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// InstallElevated prompts macOS administrator authorization once to install the LaunchDaemon Helper.
func InstallElevated() error {
	if os.Geteuid() == 0 {
		if err := InstallLocal(); err != nil {
			return err
		}
		return NewClient().WaitReady(10 * time.Second)
	}
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil {
		exePath = resolved
	}
	script, err := buildInstallShellScript(exePath)
	if err != nil {
		return err
	}
	if err := runAppleScriptAdmin(script); err != nil {
		return err
	}
	return NewClient().WaitReady(10 * time.Second)
}

// UninstallElevated prompts macOS administrator authorization to remove the LaunchDaemon Helper.
func UninstallElevated() error {
	if os.Geteuid() == 0 {
		return UninstallLocal()
	}
	return runAppleScriptAdmin(buildUninstallShellScript())
}

func buildInstallShellScript(exePath string) (string, error) {
	var rawTok [32]byte
	if _, err := rand.Read(rawTok[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(rawTok[:])

	plistContent := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.elevenbox.helper</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>--helper-service</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
</dict>
</plist>
`, darwinHelperBin)

	script := strings.Join([]string{
		"set -e",
		fmt.Sprintf("launchctl bootout system %s >/dev/null 2>&1 || launchctl unload -w %s >/dev/null 2>&1 || true", shellSingleQuote(darwinPlistPath), shellSingleQuote(darwinPlistPath)),
		fmt.Sprintf("mkdir -p %s", shellSingleQuote(darwinHelperDir)),
		fmt.Sprintf("chown root:wheel %s && chmod 755 %s", shellSingleQuote(darwinHelperDir), shellSingleQuote(darwinHelperDir)),
		fmt.Sprintf("cp -f %s %s", shellSingleQuote(exePath), shellSingleQuote(darwinHelperBin)),
		fmt.Sprintf("chown root:wheel %s && chmod 755 %s", shellSingleQuote(darwinHelperBin), shellSingleQuote(darwinHelperBin)),
		fmt.Sprintf("printf '%%s' %s > %s", shellSingleQuote(token), shellSingleQuote(darwinHelperToken)),
		fmt.Sprintf("chown root:wheel %s && chmod 644 %s", shellSingleQuote(darwinHelperToken), shellSingleQuote(darwinHelperToken)),
		fmt.Sprintf("cat <<'EOF' > %s\n%sEOF", shellSingleQuote(darwinPlistPath), plistContent),
		fmt.Sprintf("chown root:wheel %s && chmod 644 %s", shellSingleQuote(darwinPlistPath), shellSingleQuote(darwinPlistPath)),
		fmt.Sprintf("launchctl bootstrap system %s >/dev/null 2>&1 || launchctl load -w %s", shellSingleQuote(darwinPlistPath), shellSingleQuote(darwinPlistPath)),
	}, "\n")
	return script, nil
}

func buildUninstallShellScript() string {
	return strings.Join([]string{
		fmt.Sprintf("launchctl bootout system %s >/dev/null 2>&1 || launchctl unload -w %s >/dev/null 2>&1 || true", shellSingleQuote(darwinPlistPath), shellSingleQuote(darwinPlistPath)),
		fmt.Sprintf("rm -f %s %s %s %s", shellSingleQuote(darwinPlistPath), shellSingleQuote(darwinHelperToken), shellSingleQuote(darwinHelperBin), shellSingleQuote(DarwinSocketPath)),
		fmt.Sprintf("rmdir %s >/dev/null 2>&1 || true", shellSingleQuote(darwinHelperDir)),
	}, "\n")
}

func runAppleScriptAdmin(shellCmd string) error {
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
