package network

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A name match is a warning, not proof of TUN ownership. Never target a
// virtual adapter, a controller service, or a PID provided by the UI.
type proxyProcess struct {
	pid        int
	name, path string
	started    int64
	uid        uint32
}

func proxyCore(name string) bool {
	switch strings.TrimSuffix(strings.ToLower(name), ".exe") {
	case "sing-box", "mihomo", "clash", "clash-meta", "xray", "v2ray":
		return true
	}
	return false
}

func candidate(p proxyProcess, parent int, selfPath string) bool {
	return p.pid > 1 && p.pid != os.Getpid() && parent != os.Getpid() &&
		proxyCore(p.name) && p.started > 0 &&
		(p.path == "" || selfPath == "" || !strings.EqualFold(filepath.Clean(p.path), filepath.Clean(selfPath)))
}

type conflictChoice int

const (
	cancelTUN conflictChoice = iota
	keepProxies
	stopProxies
)

var ErrTUNCancelled = errors.New("已取消开启 TUN，未关闭其他代理")

func CheckTUNConflicts(ctx context.Context, selfPath string, interactive bool) error {
	if !interactive {
		return nil
	} // no dialogs or automatic third-party termination on login
	procs, adapter := detectProxies(selfPath)
	if len(procs) == 0 && adapter == "" {
		return nil
	}
	var lines []string
	if adapter != "" {
		lines = append(lines, "活跃虚拟网卡："+adapter+"（不会禁用）")
	}
	for _, p := range procs {
		label := fmt.Sprintf("%s  (PID %d)", p.name, p.pid)
		if p.path != "" && p.path != p.name {
			label += "\n" + p.path
		}
		lines = append(lines, label)
	}
	msg := "以下项目可能与 TUN 冲突，也可能仅在使用系统代理。关闭所列进程会中断它们的连接。\n\n" + strings.Join(lines, "\n\n")
	choice, err := askConflict(ctx, msg, len(procs) > 0)
	if err != nil {
		return err
	}
	return resolveConflicts(choice, procs, stopVerified)
}

func resolveConflicts(choice conflictChoice, procs []proxyProcess, stop func(proxyProcess) error) error {
	switch choice {
	case keepProxies:
		return nil
	case stopProxies:
		for _, p := range procs {
			if err := stop(p); err != nil {
				return fmt.Errorf("未能关闭 %s (PID %d)：%w。请退出对应客户端，或选择保留进程继续尝试", p.name, p.pid, err)
			}
		}
		if len(procs) > 0 {
			time.Sleep(350 * time.Millisecond)
		}
		return nil
	default:
		return ErrTUNCancelled
	}
}
