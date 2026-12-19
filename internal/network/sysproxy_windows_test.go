//go:build windows

package network

import "testing"

func TestProxyServerMatches(t *testing.T) {
	cases := []struct {
		current  string
		expected string
		want     bool
	}{
		{"127.0.0.1:7890", "127.0.0.1:7890", true},
		{" 127.0.0.1:7890 ", "127.0.0.1:7890", true},
		{"http=127.0.0.1:7890;https=127.0.0.1:7890", "127.0.0.1:7890", true},
		{"127.0.0.1:8888", "127.0.0.1:7890", false},
		{"http=127.0.0.1:8888;https=127.0.0.1:8888", "127.0.0.1:7890", false},
		{"http=127.0.0.1:7890;https=127.0.0.1:8888", "127.0.0.1:7890", false},
		{"http=127.0.0.1:8888;https=127.0.0.1:7890", "127.0.0.1:7890", false},
		{"", "127.0.0.1:7890", false},
	}
	for _, tc := range cases {
		if got := proxyServerMatches(tc.current, tc.expected); got != tc.want {
			t.Errorf("proxyServerMatches(%q, %q) = %v, want %v", tc.current, tc.expected, got, tc.want)
		}
	}
}
