package network

import (
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"elevenbox/internal/model"
)

// Guard manages system proxy settings, connectivity health checks, and emergency network recovery.
type Guard struct {
	mu               sync.Mutex
	ownedProxyServer string
}

func NewGuard() *Guard {
	return &Guard{}
}

// EnableSystemProxy configures OS HTTP/HTTPS proxy pointing to the local mixed port.
func (g *Guard) EnableSystemProxy(port int) error {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	if err := setSystemProxy(true, addr); err != nil {
		return err
	}
	g.mu.Lock()
	g.ownedProxyServer = addr
	g.mu.Unlock()
	return nil
}

// DisableSystemProxy clears OS proxy settings only if they still point to ElevenBox.
func (g *Guard) DisableSystemProxy() error {
	_, err := g.DisableSystemProxySafe()
	return err
}

// DisableSystemProxySafe clears OS proxy settings only when owned by ElevenBox and reports
// whether a proxy entry was actually turned off (false means untouched or already off).
func (g *Guard) DisableSystemProxySafe() (bool, error) {
	g.mu.Lock()
	owned := g.ownedProxyServer
	g.ownedProxyServer = ""
	g.mu.Unlock()

	if owned == "" {
		return false, nil
	}
	return disableSystemProxyIfOwned(owned)
}

// CheckConnectivity verifies that the local proxy port is actually forwarding traffic
// and that the machine has not lost internet access (critical for TUN anti-disconnect protection).
func (g *Guard) CheckConnectivity(mixedPort int) error {
	proxyURL, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", mixedPort))
	if err != nil {
		return err
	}

	client := &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		},
		Timeout: 5 * time.Second,
	}

	// Probe lightweight 204 endpoints sequentially until one succeeds.
	probes := []string{
		"http://cp.cloudflare.com/generate_204",
		"http://www.gstatic.com/generate_204",
		"http://connect.rom.miui.com/generate_204",
	}

	var lastErr error
	for _, target := range probes {
		resp, err := client.Get(target)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 400 {
				return nil
			}
			lastErr = fmt.Errorf("探测 %s 返回状态 %d", target, resp.StatusCode)
		} else {
			lastErr = err
		}
	}
	return fmt.Errorf("连通性自检未通过: %w", lastErr)
}

// EmergencyRecover resets system proxy and flushes OS DNS cache so users are never stuck offline.
func (g *Guard) EmergencyRecover() model.EmergencyResult {
	var actions []string
	var firstErr error

	if err := forceDisableSystemProxy(); err != nil {
		firstErr = err
		actions = append(actions, fmt.Sprintf("关闭系统代理失败: %v", err))
	} else {
		g.mu.Lock()
		g.ownedProxyServer = ""
		g.mu.Unlock()
		actions = append(actions, "已强制关闭系统代理并恢复直连")
	}

	if err := flushDNSCache(); err != nil {
		actions = append(actions, fmt.Sprintf("刷新 DNS 缓存提示: %v", err))
	} else {
		actions = append(actions, "已刷新系统 DNS 缓存")
	}

	if firstErr != nil {
		return model.EmergencyResult{
			Success: false,
			Actions: actions,
			Message: "网络急救已执行，但部分步骤需要管理员权限",
		}
	}

	return model.EmergencyResult{
		Success: true,
		Actions: actions,
		Message: "网络状态已恢复正常（代理已清除、DNS 已刷新）",
	}
}
