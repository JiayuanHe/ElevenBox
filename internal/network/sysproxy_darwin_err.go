package network

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

var errNetworkSetupPermission = errors.New("networksetup requires admin privileges")

type networkSetupErr struct {
	msg        string
	cause      error
	permission bool
}

func (e *networkSetupErr) Error() string { return e.msg }
func (e *networkSetupErr) Unwrap() error { return e.cause }
func (e *networkSetupErr) Is(target error) bool {
	return e.permission && target == errNetworkSetupPermission
}

func compactCommandOutput(output []byte) string {
	cleaned := strings.Join(strings.Fields(string(output)), " ")
	if cleaned == "" {
		return ""
	}
	runes := []rune(cleaned)
	if len(runes) > 220 {
		return string(runes[:217]) + "..."
	}
	return cleaned
}

func isNetworkSetupPermissionError(exitCode int, output []byte) bool {
	if exitCode == 14 {
		return true
	}
	lower := strings.ToLower(string(output))
	return strings.Contains(lower, "requires admin privileges") ||
		strings.Contains(lower, "permission") ||
		strings.Contains(lower, "authorization")
}

func formatNetworkSetupError(args []string, output []byte, err error) error {
	if err == nil {
		return nil
	}
	exitCode := -1
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		exitCode = exitErr.ExitCode()
	}
	return formatNetworkSetupErrorWithCode(args, exitCode, output, err)
}

func formatNetworkSetupErrorWithCode(args []string, exitCode int, output []byte, err error) error {
	if err == nil {
		return nil
	}
	detail := compactCommandOutput(output)
	if isNetworkSetupPermissionError(exitCode, output) {
		var msg string
		if detail != "" {
			msg = fmt.Sprintf("修改 macOS 系统代理需要管理员权限（建议开启 TUN 全局模式或使用管理员账户）：%s（%v）", detail, err)
		} else {
			msg = fmt.Sprintf("修改 macOS 系统代理需要管理员权限（建议开启 TUN 全局模式或使用管理员账户）（%v）", err)
		}
		return &networkSetupErr{msg: msg, cause: err, permission: true}
	}

	cmdSummary := ""
	if len(args) > 0 {
		cmdSummary = args[0]
		if len(args) > 1 && strings.TrimSpace(args[1]) != "" {
			cmdSummary += " " + args[1]
		}
	}
	prefix := "执行 networksetup 失败"
	if cmdSummary != "" {
		prefix = fmt.Sprintf("执行 networksetup %s 失败", cmdSummary)
	}
	if detail != "" {
		return fmt.Errorf("%s: %s（%v）", prefix, detail, err)
	}
	return fmt.Errorf("%s: %v", prefix, err)
}

// shellQuotePOSIX wraps s in single quotes safe for POSIX /bin/sh.
func shellQuotePOSIX(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// escapeAppleScriptString escapes a string for inclusion inside AppleScript double quotes.
var appleScriptEscaper = strings.NewReplacer(
	`\`, `\\`,
	`"`, `\"`,
	"\r", `\r`,
	"\n", `\n`,
)

func escapeAppleScriptLiteral(s string) string {
	return appleScriptEscaper.Replace(s)
}

// buildNetworkSetupShellCommand joins multiple networksetup invocations into a single
// strictly POSIX-quoted shell command using the absolute /usr/sbin/networksetup path.
func buildNetworkSetupShellCommand(commands [][]string) string {
	var parts []string
	for _, args := range commands {
		if len(args) == 0 {
			continue
		}
		tokens := make([]string, 0, len(args)+1)
		tokens = append(tokens, "/usr/sbin/networksetup")
		for _, a := range args {
			tokens = append(tokens, shellQuotePOSIX(a))
		}
		parts = append(parts, strings.Join(tokens, " "))
	}
	return strings.Join(parts, " && ")
}

// buildAdminOsascriptCommand produces a single AppleScript expression that triggers
// macOS native administrator authentication (password / Touch ID) once for all commands.
func buildAdminOsascriptCommand(commands [][]string) string {
	shellCmd := buildNetworkSetupShellCommand(commands)
	if shellCmd == "" {
		return ""
	}
	return fmt.Sprintf(`do shell script "%s" with administrator privileges`, escapeAppleScriptLiteral(shellCmd))
}

func formatAdminOsascriptError(output []byte, err error) error {
	if err == nil {
		return nil
	}
	detail := compactCommandOutput(output)
	lower := strings.ToLower(detail + " " + err.Error())
	if strings.Contains(lower, "user canceled") || strings.Contains(lower, "-128") {
		return errors.New("已取消管理员授权，系统代理未启用")
	}
	if detail != "" {
		return fmt.Errorf("管理员授权执行系统代理设置失败: %s（%v）", detail, err)
	}
	return fmt.Errorf("管理员授权执行系统代理设置失败: %v", err)
}
