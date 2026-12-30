package network

import (
	"errors"
	"testing"
)

func TestDarwinRouteIdentity(t *testing.T) {
	name, err := routeInterface("   route to: 104.16.0.1\n  interface: utun14\n flags: <UP>\n")
	if err != nil || name != "utun14" {
		t.Fatal(name, err)
	}
	if _, err := routeInterface("gateway: utun4"); err == nil {
		t.Fatal("gateway is not an interface")
	}
	for cidr, want := range map[string]bool{
		"172.23.10.1/30": true, "172.23.209.1/30": true, "172.23.210.1/30": false,
		"172.23.42.1/24": false, "172.23.42.2/30": false, "192.168.42.1/30": false, "fe80::1/64": false, "": false,
	} {
		if isTUNAddress(cidr) != want {
			t.Errorf("bad match %s", cidr)
		}
	}
}

func TestDarwinSplitRoutes(t *testing.T) {
	ours := TUNRoute{"utun4", 17, "172.23.42.1/30"}
	other := TUNRoute{Name: "utun5"}
	lan := TUNRoute{Name: "en0"}
	for _, tc := range []struct {
		name            string
		a, b            TUNRoute
		ready, conflict bool
	}{
		{"both ours", ours, ours, true, false},
		{"mixed port only", lan, lan, false, false},
		{"partial takeover", ours, lan, false, false},
		{"other vpn", other, other, false, true},
		{"another vpn takes half", ours, other, false, true},
		{"same name reused", ours, TUNRoute{"utun4", 18, ours.address}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lookup := func(ip string) (TUNRoute, error) {
				if ip == "104.16.0.1" {
					return tc.a, nil
				}
				return tc.b, nil
			}
			_, pre := inspectTUNRoutes(lookup, true)
			if errors.Is(pre, ErrOtherTunnel) != tc.conflict {
				t.Fatal("preflight", pre)
			}
			got, err := waitTUNRoute(lookup, 0)
			if (err == nil) != tc.ready || (got != nil && *got != ours) || errors.Is(err, ErrOtherTunnel) != tc.conflict {
				t.Fatal(got, err)
			}
		})
	}
	calls := 0
	got, err := waitTUNRoute(func(string) (TUNRoute, error) {
		calls++
		if calls <= 2 {
			return lan, nil
		}
		return ours, nil
	}, 0)
	if err != nil || *got != ours || calls < 4 {
		t.Fatal(got, err, calls)
	}
}

func TestTUNRetryAndCleanup(t *testing.T) {
	failure := errors.New("route missing")
	for _, tc := range []struct {
		name                                    string
		startErr, routeErr, stopErr, recheckErr error
		recover                                 bool
		starts, stops                           int
	}{
		{"rebuild once", nil, failure, nil, nil, true, 2, 1},
		{"stop after second failure", nil, failure, nil, nil, false, 2, 2},
		{"never replace another vpn", nil, ErrOtherTunnel, nil, nil, false, 1, 1},
		{"vpn appeared during cleanup", nil, failure, nil, ErrOtherTunnel, false, 1, 1},
		{"stop failed", nil, failure, failure, nil, false, 1, 1},
		{"core error", failure, nil, nil, nil, false, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			starts, stops := 0, 0
			got, err := startVerifiedTUN(func() error { starts++; return tc.startErr }, func() error { stops++; return tc.stopErr },
				func() (*TUNRoute, error) {
					if tc.recover && starts == 2 {
						return &TUNRoute{Name: "utun4"}, nil
					}
					return nil, tc.routeErr
				}, func() error { return tc.recheckErr }, func(string) {})
			if starts != tc.starts || stops != tc.stops || (err == nil) != tc.recover || (got != nil) != tc.recover {
				t.Fatal(starts, stops, got, err)
			}
		})
	}
}

func TestTUNConnectivityDoesNotUseHTTPProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1234")
	tun := connectivityTransport(7890, true)
	if tun.Proxy != nil || tun.DialContext == nil {
		t.Fatal("TUN probe must use the OS route")
	}
	proxy, err := connectivityTransport(7890, false).Proxy(nil)
	if err != nil || proxy.Host != "127.0.0.1:7890" {
		t.Fatal(proxy, err)
	}
}
