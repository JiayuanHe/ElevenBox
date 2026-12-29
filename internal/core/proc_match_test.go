package core

import "testing"

func TestMatchHelperTunStdin(t *testing.T) {
	cases := []struct {
		args string
		want bool
	}{
		{"/Library/PrivilegedHelperTools/com.elevenbox.helper/elevenbox-tun run -c stdin", true},
		{"elevenbox-tun run -c stdin", true},
		{`C:\Program Files\ElevenBoxHelper\elevenbox-tun.exe run -c stdin`, true},
		{"/usr/local/bin/sing-box run -c /tmp/runtime-sing-box.json", false},
		{"elevenbox-tun run -c /tmp/runtime-sing-box.json", false},
		{"sing-box run -c stdin", false},
	}
	for _, tc := range cases {
		if got := matchHelperTunStdin(tc.args); got != tc.want {
			t.Fatalf("matchHelperTunStdin(%q) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestMatchOwnRuntimeCore(t *testing.T) {
	core := "/Applications/ElevenBox.app/Contents/Resources/core/sing-box"
	cfg := "/Users/demo/.elevenbox/runtime-sing-box.json"
	if !matchOwnRuntimeCore(core+" run -c "+cfg, core, cfg, nil) {
		t.Fatal("expected runtime core match")
	}
	if matchOwnRuntimeCore("elevenbox-tun run -c stdin", core, cfg, nil) {
		t.Fatal("helper stdin process must not match runtime json identity")
	}
}
