package network

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"
)

// The helper compiles its own random TUN address. Read the kernel's actual
// selection instead of comparing it with the desktop's independently compiled JSON.
type TUNRoute struct {
	Name    string
	index   int
	address string
}

var ErrOtherTunnel = errors.New("其他 VPN 或 TUN 正在接管公网路由")

func routeInterface(output string) (string, error) {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "interface:" {
			return fields[1], nil
		}
	}
	return "", errors.New("macOS 未返回路由接口")
}

func darwinRoute(destination string) (TUNRoute, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/sbin/route", "-n", "get", destination).Output()
	if err != nil {
		return TUNRoute{}, fmt.Errorf("读取 macOS 公网路由失败，请检查网络连接: %w", err)
	}
	name, err := routeInterface(string(out))
	if err != nil {
		return TUNRoute{}, err
	}
	r := TUNRoute{Name: name}
	if !strings.HasPrefix(name, "utun") {
		return r, nil
	}
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return TUNRoute{}, err
	}
	r.index = iface.Index
	addrs, err := iface.Addrs()
	if err != nil {
		return TUNRoute{}, err
	}
	for _, addr := range addrs {
		if isTUNAddress(addr.String()) {
			r.address = addr.String()
			break
		}
	}
	return r, nil
}

func isTUNAddress(cidr string) bool {
	ip, network, err := net.ParseCIDR(cidr)
	if err != nil || ip.To4() == nil {
		return false
	}
	ip = ip.To4()
	ones, _ := network.Mask.Size()
	return ones == 30 && ip[0] == 172 && ip[1] == 23 && ip[2] >= 10 && ip[2] <= 209 && ip[3] == 1
}

// sing-tun uses split routes on macOS, so querying "default" alone is misleading.
// These lookups cover both halves of IPv4 without sending packets to either IP.
func inspectTUNRoutes(lookup func(string) (TUNRoute, error), preflight bool) (TUNRoute, error) {
	var first TUNRoute
	for _, target := range []string{"104.16.0.1", "142.250.0.1"} {
		r, err := lookup(target)
		if err != nil {
			return TUNRoute{}, err
		}
		if strings.HasPrefix(r.Name, "utun") && r.address == "" {
			return TUNRoute{}, fmt.Errorf("%w（%s），请先断开其他 VPN 后重试", ErrOtherTunnel, r.Name)
		}
		if preflight {
			continue
		}
		if r.address == "" || (first.Name != "" && first != r) {
			return TUNRoute{}, fmt.Errorf("TUN 未完整接管 macOS 公网路由（当前接口 %s），请检查 VPN 冲突后重连", r.Name)
		}
		first = r
	}
	return first, nil
}

func CheckDarwinTUNConflict() error {
	_, err := inspectTUNRoutes(darwinRoute, true)
	return err
}

func WaitDarwinTUNRoute() (*TUNRoute, error) {
	return waitTUNRoute(darwinRoute, 300*time.Millisecond)
}

func waitTUNRoute(lookup func(string) (TUNRoute, error), interval time.Duration) (*TUNRoute, error) {
	var err error
	for i := 0; i < 5; i++ {
		if i > 0 {
			time.Sleep(interval)
		}
		var route TUNRoute
		route, err = inspectTUNRoutes(lookup, false)
		if err == nil {
			return &route, nil
		}
		if errors.Is(err, ErrOtherTunnel) {
			break
		}
	}
	return nil, err
}

// Retry only a missing takeover after the old core has fully released its routes.
// Never replace a competing VPN's routes or mask a core/configuration error.
func StartDarwinTUN(start, stop func() error, warn func(string)) (*TUNRoute, error) {
	return startVerifiedTUN(start, stop, WaitDarwinTUNRoute, CheckDarwinTUNConflict, warn)
}

func startVerifiedTUN(start, stop func() error, verify func() (*TUNRoute, error), preflight func() error, warn func(string)) (*TUNRoute, error) {
	for attempt := 0; ; attempt++ {
		if err := start(); err != nil {
			return nil, err
		}
		route, err := verify()
		if err == nil {
			return route, nil
		}
		if stopErr := stop(); stopErr != nil {
			return nil, errors.Join(err, stopErr)
		}
		if attempt != 0 || errors.Is(err, ErrOtherTunnel) {
			return nil, err
		}
		if conflict := preflight(); conflict != nil {
			return nil, conflict
		}
		warn(err.Error() + "，正在重建 TUN 路由")
	}
}
