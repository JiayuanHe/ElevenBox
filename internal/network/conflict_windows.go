//go:build windows

package network

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func identify(h windows.Handle, pid int) (proxyProcess, error) {
	var started, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &started, &exit, &kernel, &user); err != nil {
		return proxyProcess{}, err
	}
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return proxyProcess{}, err
	}
	path := windows.UTF16ToString(buf[:n])
	return proxyProcess{pid: pid, name: path[strings.LastIndexByte(path, '\\')+1:], path: path, started: started.Nanoseconds()}, nil
}

func detectProxies(selfPath string) ([]proxyProcess, string) {
	var found []proxyProcess
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err == nil {
		defer windows.CloseHandle(snapshot)
		var e windows.ProcessEntry32
		e.Size = uint32(unsafe.Sizeof(e))
		for err = windows.Process32First(snapshot, &e); err == nil; err = windows.Process32Next(snapshot, &e) {
			if !proxyCore(windows.UTF16ToString(e.ExeFile[:])) {
				continue
			}
			h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID)
			if err != nil {
				continue
			}
			p, err := identify(h, int(e.ProcessID))
			windows.CloseHandle(h)
			if err == nil && candidate(p, int(e.ParentProcessID), selfPath) {
				found = append(found, p)
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command",
		`Get-NetAdapter | Where-Object { $_.Status -eq 'Up' -and ($_.InterfaceDescription -match 'Wintun|sing-tun' -or $_.Name -match 'singbox_tun|Clash|Mihomo') -and $_.Name -notlike 'eb-tun-*' } | Select-Object -First 1 -ExpandProperty Name`)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, _ := cmd.Output()
	return found, strings.TrimSpace(string(out))
}

func askConflict(_ context.Context, msg string, hasProcess bool) (conflictChoice, error) {
	flags := uint32(windows.MB_ICONWARNING | windows.MB_SETFOREGROUND)
	if hasProcess {
		msg += "\n\n是：关闭所列进程并开启 TUN\n否：保留进程并尝试开启 TUN\n取消：暂不开启"
		flags |= windows.MB_YESNOCANCEL | windows.MB_DEFBUTTON3
	} else {
		msg += "\n\n无法确认网卡归属。是否保留现有进程并尝试开启 TUN？"
		flags |= windows.MB_YESNO | windows.MB_DEFBUTTON2
	}
	text, err := windows.UTF16PtrFromString(msg)
	if err != nil {
		return cancelTUN, err
	}
	answer, err := windows.MessageBox(0, text, syscall.StringToUTF16Ptr("检测到可能的 TUN 冲突"), flags)
	if err != nil {
		return cancelTUN, err
	}
	const (
		idYes = 6
		idNo  = 7
	)
	switch answer {
	case idYes:
		if hasProcess {
			return stopProxies, nil
		}
		return keepProxies, nil
	case idNo:
		if hasProcess {
			return keepProxies, nil
		}
	}
	return cancelTUN, nil
}

func stopVerified(p proxyProcess) error {
	if !candidate(p, 0, "") {
		return errors.New("无效的代理进程")
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(p.pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	current, err := identify(h, p.pid)
	if err != nil {
		return err
	}
	if current != p {
		return errors.New("进程已变化，请重新确认")
	}
	if err = windows.TerminateProcess(h, 1); err != nil {
		return err
	}
	result, err := windows.WaitForSingleObject(h, 3000)
	if err != nil {
		return err
	}
	if result != windows.WAIT_OBJECT_0 {
		return errors.New("进程退出超时")
	}
	return nil
}
