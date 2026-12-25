//go:build darwin

package helper

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	darwinHelperDir   = "/Library/PrivilegedHelperTools/com.elevenbox.helper"
	darwinHelperBin   = "/Library/PrivilegedHelperTools/com.elevenbox.helper/elevenbox-helper"
	darwinHelperToken = "/Library/PrivilegedHelperTools/com.elevenbox.helper/helper.token"
	darwinPlistPath   = "/Library/LaunchDaemons/com.elevenbox.helper.plist"
)

func helperTokenPath() string {
	return darwinHelperToken
}

var CoreSHA256 string // populated by build-mac.sh after signing the bundled core

func helperBaseDir() string { return darwinHelperDir }
func dialHelper(ctx context.Context, _ string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", DarwinSocketPath)
}

func trustedCore() (string, error) {
	path := filepath.Join(darwinHelperDir, "elevenbox-tun")
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != CoreSHA256 {
		return "", errors.New("内核校验失败，请重新安装 TUN 服务")
	}
	return path, nil
}

func isHelperInstalled() bool {
	if _, err := os.Stat(darwinPlistPath); err != nil {
		return false
	}
	info, err := os.Stat(darwinHelperBin)
	if err != nil {
		return false
	}
	return info.Mode()&0o111 != 0
}

func configureHelperCmd(_ *exec.Cmd) {}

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
	defer ln.Close()
	info, err := os.Stat(darwinHelperToken)
	if err != nil {
		return err
	}
	if err = os.Chown(DarwinSocketPath, int(info.Sys().(*syscall.Stat_t).Uid), -1); err != nil {
		return err
	}
	if err := os.Chmod(DarwinSocketPath, 0o600); err != nil {
		_ = ln.Close()
		return err
	}

	allowedUID := uint32(info.Sys().(*syscall.Stat_t).Uid)
	srv := NewServer(token)
	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	ln = &peerCredListener{Listener: ln, allowedUID: allowedUID}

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
	uid := os.Getuid()
	if uid == 0 {
		info, err := os.Stat("/dev/console")
		if err != nil {
			return "", err
		}
		uid = int(info.Sys().(*syscall.Stat_t).Uid)
	}
	if uid <= 0 {
		return "", errors.New("未找到登录用户")
	}
	core := filepath.Join(filepath.Dir(exePath), "..", "Resources", "core", "sing-box")
	if digest, err := hex.DecodeString(CoreSHA256); err != nil || len(digest) != 32 {
		return "", errors.New("缺少已验证的内核，请使用正式应用包")
	}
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
		"set -e", "umask 077",
		fmt.Sprintf("launchctl bootout system %s >/dev/null 2>&1 || launchctl unload -w %s >/dev/null 2>&1 || true", shellSingleQuote(darwinPlistPath), shellSingleQuote(darwinPlistPath)),
		fmt.Sprintf("mkdir -p %s", shellSingleQuote(darwinHelperDir)),
		fmt.Sprintf("chown root:wheel %s && chmod 755 %s", shellSingleQuote(darwinHelperDir), shellSingleQuote(darwinHelperDir)),
		fmt.Sprintf("cp -f %s %s", shellSingleQuote(exePath), shellSingleQuote(darwinHelperBin)),
		fmt.Sprintf("chown root:wheel %s && chmod 755 %s", shellSingleQuote(darwinHelperBin), shellSingleQuote(darwinHelperBin)),
		fmt.Sprintf("install -o root -g wheel -m 755 %s %s/elevenbox-tun", shellSingleQuote(core), shellSingleQuote(darwinHelperDir)),
		fmt.Sprintf("test \"$(/usr/bin/shasum -a 256 %s/elevenbox-tun | cut -d ' ' -f 1)\" = %s", shellSingleQuote(darwinHelperDir), shellSingleQuote(CoreSHA256)),
		fmt.Sprintf("rm -f %s && printf '%%s' %s > %s", shellSingleQuote(darwinHelperToken), shellSingleQuote(token), shellSingleQuote(darwinHelperToken)),
		fmt.Sprintf("chmod 400 %s && chown %d %s", shellSingleQuote(darwinHelperToken), uid, shellSingleQuote(darwinHelperToken)),
		fmt.Sprintf("cat <<'EOF' > %s\n%sEOF", shellSingleQuote(darwinPlistPath), plistContent),
		fmt.Sprintf("chown root:wheel %s && chmod 644 %s", shellSingleQuote(darwinPlistPath), shellSingleQuote(darwinPlistPath)),
		fmt.Sprintf("launchctl bootstrap system %s >/dev/null 2>&1 || launchctl load -w %s", shellSingleQuote(darwinPlistPath), shellSingleQuote(darwinPlistPath)),
	}, "\n")
	return script, nil
}

func buildUninstallShellScript() string {
	return strings.Join([]string{
		fmt.Sprintf("launchctl bootout system %s >/dev/null 2>&1 || launchctl unload -w %s >/dev/null 2>&1 || true", shellSingleQuote(darwinPlistPath), shellSingleQuote(darwinPlistPath)),
		fmt.Sprintf("rm -f %s %s", shellSingleQuote(darwinPlistPath), shellSingleQuote(DarwinSocketPath)),
		fmt.Sprintf("rm -rf %s", shellSingleQuote(darwinHelperDir)),
		fmt.Sprintf("rm -f %s", shellSingleQuote(DarwinSocketPath)),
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

type peerCredListener struct {
	net.Listener
	allowedUID uint32
}

func (l *peerCredListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if err := authorizeUnixPeer(conn, l.allowedUID); err != nil {
			_ = conn.Close()
			continue
		}
		return conn, nil
	}
}

func authorizeUnixPeer(conn net.Conn, allowedUID uint32) error {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return errors.New("helper peer is not a unix socket")
	}
	raw, err := unixConn.SyscallConn()
	if err != nil {
		return err
	}
	var cred *unix.Xucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	}); err != nil {
		return err
	}
	if credErr != nil {
		return credErr
	}
	if cred == nil {
		return errors.New("missing peer credentials")
	}
	if cred.Uid != 0 && cred.Uid != allowedUID {
		return errors.New("helper peer uid rejected")
	}
	return nil
}
