package network

import "testing"

func TestParseNetworkSetupDNSServers(t *testing.T) {
	if got := parseNetworkSetupDNSServers("There aren't any DNS Servers set on Wi-Fi.\n"); len(got) != 0 {
		t.Fatalf("empty DNS parse = %v", got)
	}
	got := parseNetworkSetupDNSServers("172.23.18.1\n8.8.8.8\n")
	if len(got) != 2 || got[0] != "172.23.18.1" || got[1] != "8.8.8.8" {
		t.Fatalf("parsed DNS = %v", got)
	}
}

func TestDNSServersNeedElevenBoxReset(t *testing.T) {
	if !dnsServersNeedElevenBoxReset([]string{"172.23.10.1"}) {
		t.Fatal("172.23.* DNS must trigger reset")
	}
	if !dnsServersNeedElevenBoxReset([]string{"fdfe:dcba:9876:abcd::1"}) {
		t.Fatal("ElevenBox ULA DNS must trigger reset")
	}
	if dnsServersNeedElevenBoxReset([]string{"1.1.1.1", "8.8.8.8"}) {
		t.Fatal("public DNS must not trigger reset")
	}
}
