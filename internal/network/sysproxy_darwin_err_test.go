package network

import (
	"errors"
	"strings"
	"testing"
)

func TestFormatNetworkSetupError_Nil(t *testing.T) {
	if err := formatNetworkSetupError([]string{"-setwebproxy", "Wi-Fi"}, nil, nil); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestFormatNetworkSetupErrorWithCode_Exit14(t *testing.T) {
	baseErr := errors.New("exit status 14")
	err := formatNetworkSetupErrorWithCode(
		[]string{"-setwebproxy", "Wi-Fi", "127.0.0.1", "7890"},
		14,
		[]byte("** Error: Command requires admin privileges.\n"),
		baseErr,
	)
	msg := err.Error()
	if !strings.Contains(msg, "修改 macOS 系统代理需要管理员权限（建议开启 TUN 全局模式或使用管理员账户）") {
		t.Fatalf("expected friendly permission hint, got %q", msg)
	}
	if !strings.Contains(msg, "requires admin privileges") || !strings.Contains(msg, "exit status 14") {
		t.Fatalf("expected original context preserved, got %q", msg)
	}
}

func TestFormatNetworkSetupErrorWithCode_Exit14NoOutput(t *testing.T) {
	err := formatNetworkSetupErrorWithCode([]string{"-setwebproxystate", "Wi-Fi", "on"}, 14, nil, errors.New("exit status 14"))
	msg := err.Error()
	if !strings.Contains(msg, "修改 macOS 系统代理需要管理员权限") || !strings.Contains(msg, "exit status 14") {
		t.Fatalf("unexpected message: %q", msg)
	}
}

func TestFormatNetworkSetupErrorWithCode_PermissionKeywords(t *testing.T) {
	for _, out := range []string{
		"Error: permission denied",
		"Authorization failed for network preferences",
	} {
		err := formatNetworkSetupErrorWithCode([]string{"-setproxybypassdomains", "Wi-Fi"}, 1, []byte(out), errors.New("exit status 1"))
		if !strings.Contains(err.Error(), "修改 macOS 系统代理需要管理员权限") {
			t.Fatalf("expected permission hint for %q, got %q", out, err.Error())
		}
	}
}

func TestFormatNetworkSetupErrorWithCode_OtherError(t *testing.T) {
	err := formatNetworkSetupErrorWithCode(
		[]string{"-setwebproxy", "USB LAN", "127.0.0.1", "7890"},
		4,
		[]byte("USB LAN is not a recognized\n\tnetwork service.\n"),
		errors.New("exit status 4"),
	)
	msg := err.Error()
	if !strings.Contains(msg, "-setwebproxy USB LAN") {
		t.Fatalf("expected command summary, got %q", msg)
	}
	if strings.Contains(msg, "\n") || strings.Contains(msg, "\t") {
		t.Fatalf("expected compacted single-line output, got %q", msg)
	}
	if !strings.Contains(msg, "is not a recognized network service.") || !strings.Contains(msg, "exit status 4") {
		t.Fatalf("expected stderr summary and base error, got %q", msg)
	}
}

func TestCompactCommandOutput_TruncatesLongText(t *testing.T) {
	long := strings.Repeat("a", 300)
	got := compactCommandOutput([]byte(long))
	if len([]rune(got)) != 220 || !strings.HasSuffix(got, "...") {
		t.Fatalf("expected 220-rune truncated text with ellipsis, got len=%d suffix=%q", len([]rune(got)), got[len(got)-5:])
	}
}

func TestFormatNetworkSetupErrorWithCode_PermissionSentinel(t *testing.T) {
	err := formatNetworkSetupErrorWithCode([]string{"-setwebproxy", "Wi-Fi"}, 14, nil, errors.New("exit status 14"))
	if !errors.Is(err, errNetworkSetupPermission) {
		t.Fatalf("expected errors.Is(err, errNetworkSetupPermission) to be true, got %v", err)
	}
	other := formatNetworkSetupErrorWithCode([]string{"-setwebproxy", "Wi-Fi"}, 4, []byte("invalid service"), errors.New("exit status 4"))
	if errors.Is(other, errNetworkSetupPermission) {
		t.Fatalf("expected non-permission error not to match sentinel, got %v", other)
	}
}

func TestShellQuotePOSIX(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"Wi-Fi", "'Wi-Fi'"},
		{"iPhone's USB", `'iPhone'\''s USB'`},
		{`USB "LAN" \ Dock`, `'USB "LAN" \ Dock'`},
		{"$(id); rm -rf /", "'$(id); rm -rf /'"},
	}
	for _, tc := range cases {
		if got := shellQuotePOSIX(tc.in); got != tc.want {
			t.Fatalf("shellQuotePOSIX(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEscapeAppleScriptLiteral(t *testing.T) {
	in := `a\b "c"` + "\nline2\r"
	want := `a\\b \"c\"\nline2\r`
	if got := escapeAppleScriptLiteral(in); got != want {
		t.Fatalf("escapeAppleScriptLiteral(%q) = %q, want %q", in, got, want)
	}
}

func TestBuildAdminOsascriptCommand(t *testing.T) {
	if got := buildAdminOsascriptCommand(nil); got != "" {
		t.Fatalf("expected empty script for nil commands, got %q", got)
	}
	cmds := [][]string{
		{"-setwebproxy", "Wi-Fi", "127.0.0.1", "7890"},
		{"-setsecurewebproxy", "iPhone's USB", "127.0.0.1", "7890"},
		{"-setsocksfirewallproxy", `USB "LAN" \ Dock`, "127.0.0.1", "7890"},
		{"-setproxybypassdomains", "Wi-Fi", "localhost", "*.local"},
	}
	got := buildAdminOsascriptCommand(cmds)
	if !strings.HasPrefix(got, `do shell script "`) || !strings.HasSuffix(got, `" with administrator privileges`) {
		t.Fatalf("unexpected osascript wrapper: %q", got)
	}
	for _, expected := range []string{
		`/usr/sbin/networksetup '-setwebproxy' 'Wi-Fi' '127.0.0.1' '7890'`,
		`/usr/sbin/networksetup '-setsecurewebproxy' 'iPhone'\\''s USB' '127.0.0.1' '7890'`,
		`/usr/sbin/networksetup '-setsocksfirewallproxy' 'USB \"LAN\" \\ Dock' '127.0.0.1' '7890'`,
		`/usr/sbin/networksetup '-setproxybypassdomains' 'Wi-Fi' 'localhost' '*.local'`,
		` && `,
	} {
		if !strings.Contains(got, expected) {
			t.Fatalf("expected %q in osascript command %q", expected, got)
		}
	}
}

func TestFormatAdminOsascriptError(t *testing.T) {
	if err := formatAdminOsascriptError(nil, nil); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	for _, out := range []string{
		"execution error: User canceled. (-128)",
		"error: (-128)",
	} {
		err := formatAdminOsascriptError([]byte(out), errors.New("exit status 1"))
		if err.Error() != "已取消管理员授权，系统代理未启用" {
			t.Fatalf("expected cancel message for %q, got %q", out, err.Error())
		}
	}
	other := formatAdminOsascriptError([]byte("some osascript error\n"), errors.New("exit status 1"))
	if !strings.Contains(other.Error(), "管理员授权执行系统代理设置失败") || !strings.Contains(other.Error(), "some osascript error") {
		t.Fatalf("unexpected non-cancel error: %q", other.Error())
	}
}
