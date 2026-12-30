package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"elevenbox/internal/model"
)

// Guard manages system proxy settings, connectivity health checks, and emergency network recovery.
type Guard struct {
	mu   sync.Mutex
	path string
}

type proxyJournal struct {
	Server string
	Before proxySnapshot
}

func NewGuard() *Guard {
	home, err := os.UserHomeDir()
	if err != nil {
		return &Guard{}
	}
	return &Guard{path: filepath.Join(home, ".elevenbox", "proxy-restore.json")}
}

// SetHelper injects the optional privileged helper used on macOS for passwordless
// system proxy apply/restore. Windows continues to use HKCU and ignores a nil helper.
func (g *Guard) SetHelper(h SysProxyHelper) {
	SetSysProxyHelper(h)
}

// Persist before modifying the OS so a crash cannot erase the original settings.
func (g *Guard) save(j proxyJournal) error {
	if g.path == "" {
		return errors.New("找不到代理备份目录")
	}
	dir := filepath.Dir(g.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".proxy-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(j)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), g.path)
}

func (g *Guard) EnableSystemProxy(port int) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, err := g.restore(); err != nil {
		return err
	}
	before, err := captureProxy()
	if err != nil {
		return err
	}
	j := proxyJournal{Server: fmt.Sprintf("127.0.0.1:%d", port), Before: before}
	if err := g.save(j); err != nil {
		return err
	}
	if err := applyCapturedProxy(before, j.Server); err != nil {
		if isApplyAuthAbort(err) {
			_ = os.Remove(g.path)
			return err
		}
		_, restoreErr := g.restore()
		return errors.Join(err, restoreErr)
	}
	return nil
}

func applyCapturedProxy(before proxySnapshot, server string) error {
	if applyProxyHook != nil {
		return applyProxyHook(before, server)
	}
	return before.apply(server)
}

var applyProxyHook func(proxySnapshot, string) error
var restoreProxyHook func() (bool, error)

func (g *Guard) DisableSystemProxy() error {
	_, err := g.DisableSystemProxySafe()
	return err
}

func (g *Guard) DisableSystemProxySafe() (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.restore()
}

func (g *Guard) restore() (bool, error) {
	raw, err := os.ReadFile(g.path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var j proxyJournal
	if err = json.Unmarshal(raw, &j); err != nil {
		return false, err
	}
	if j.Server == "" {
		return false, errors.New("系统代理备份无效")
	}
	if restoreProxyHook != nil {
		changed, err := restoreProxyHook()
		if err != nil {
			return changed, err
		}
		return changed, os.Remove(g.path)
	}
	changed, err := j.Before.restore(j.Server)
	if err != nil {
		return g.fallbackClear(changed, err)
	}
	return changed, os.Remove(g.path)
}

// fallbackClear 兜底：精确还原失败（如旧 helper 校验拒绝、原 bypass 无法回写）时，
// 不能让备份日志永久卡住并让每次启动/重试都失败，改为强制关闭系统代理并丢弃备份。
// 仅 macOS 启用；Windows 保持精确还原语义。
func (g *Guard) fallbackClear(changed bool, cause error) (bool, error) {
	if runtime.GOOS != "darwin" {
		return changed, cause
	}
	if err := forceDisableSystemProxy(); err != nil {
		return changed, errors.Join(cause, err)
	}
	if err := os.Remove(g.path); err != nil && !os.IsNotExist(err) {
		return true, err
	}
	return true, nil
}

// A macOS TUN probe must traverse the OS routing table. An explicit mixed
// proxy or HTTP_PROXY from the environment would bypass the TUN inbound.
func connectivityTransport(mixedPort int, viaTUN bool) *http.Transport {
	t := &http.Transport{DisableKeepAlives: true}
	if viaTUN {
		t.DialContext = func(ctx context.Context, _, address string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp4", address)
		}
	} else {
		t.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", mixedPort)})
	}
	return t
}

func (g *Guard) CheckConnectivity(mixedPort int, viaTUN bool) error {
	client := &http.Client{
		Transport: connectivityTransport(mixedPort, viaTUN),
		Timeout:   5 * time.Second,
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

	g.mu.Lock()
	defer g.mu.Unlock()
	if err := forceDisableSystemProxy(); err != nil {
		firstErr = err
		actions = append(actions, fmt.Sprintf("关闭系统代理失败: %v", err))
	} else {
		if err := os.Remove(g.path); err != nil && !os.IsNotExist(err) {
			firstErr = err
		}
		actions = append(actions, "已强制关闭系统代理并恢复直连")
	}

	if runtime.GOOS == "darwin" {
		actions = append(actions, resetStaleElevenBoxDNS()...)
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
