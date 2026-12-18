//go:build darwin

package network

import "testing"

func TestParseNetworkSetupProxy(t *testing.T) {
	sample := `Enabled: Yes
Server: 127.0.0.1
Port: 7890
Authenticated Proxy Enabled: 0`
	enabled, server, port := parseNetworkSetupProxy(sample)
	if !enabled || server != "127.0.0.1" || port != "7890" {
		t.Fatalf("unexpected parse result: enabled=%v server=%q port=%q", enabled, server, port)
	}

	disabledSample := `Enabled: No
Server: 127.0.0.1
Port: 8888`
	enabled, server, port = parseNetworkSetupProxy(disabledSample)
	if enabled || server != "127.0.0.1" || port != "8888" {
		t.Fatalf("unexpected disabled parse result: enabled=%v server=%q port=%q", enabled, server, port)
	}
}
