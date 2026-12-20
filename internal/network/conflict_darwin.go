//go:build darwin

package network

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/unix"
)

func processInfo(k unix.KinfoProc) proxyProcess {
	return proxyProcess{pid: int(k.Proc.P_pid), name: unix.ByteSliceToString(k.Proc.P_comm[:]), started: k.Proc.P_starttime.Nano(), uid: k.Eproc.Ucred.Uid}
}

func detectProxies(selfPath string) ([]proxyProcess, string) {
	list, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, ""
	}
	var found []proxyProcess
	for _, k := range list {
		p := processInfo(k)
		if k.Proc.P_stat == 5 || !candidate(p, int(k.Eproc.Ppid), selfPath) {
			continue
		} // zombie
		if p.uid != 0 && p.uid != uint32(os.Getuid()) {
			continue
		}
		// comm is the executable only. Keep spaces in bundle paths and never display arguments.
		out, err := exec.Command("/bin/ps", "-ww", "-p", strconv.Itoa(p.pid), "-o", "comm=").Output()
		if err != nil {
			continue
		}
		p.path = strings.TrimSpace(string(out))
		if candidate(p, int(k.Eproc.Ppid), selfPath) && !strings.Contains(p.path, "/ElevenBox.app/Contents/") {
			found = append(found, p)
		}
	}
	return found, ""
}

func askConflict(ctx context.Context, msg string, _ bool) (conflictChoice, error) {
	const keep = "保留进程并尝试开启"
	const stop = "关闭所列进程并开启"
	const cancel = "取消"
	answer, err := wailsRuntime.MessageDialog(ctx, wailsRuntime.MessageDialogOptions{
		Type: wailsRuntime.WarningDialog, Title: "检测到其他代理进程", Message: msg + "\n\n如进程由后台服务自动重启，请在对应软件中关闭 TUN 或停用其自启动。", Buttons: []string{keep, cancel, stop}, DefaultButton: keep, CancelButton: cancel})
	if err != nil {
		return cancelTUN, err
	}
	switch answer {
	case keep:
		return keepProxies, nil
	case stop:
		return stopProxies, nil
	}
	return cancelTUN, nil
}

func stillSame(p proxyProcess) (bool, error) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", p.pid)
	if errors.Is(err, unix.ESRCH) || errors.Is(err, unix.EIO) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	now := processInfo(*k)
	if k.Proc.P_stat == 5 || now.pid == 0 || now.started != p.started {
		return false, nil
	}
	if now.pid != p.pid || now.name != p.name || now.uid != p.uid || !candidate(now, int(k.Eproc.Ppid), "") {
		return false, errors.New("进程身份已改变，请重新确认")
	}
	return true, nil
}

func stopVerified(p proxyProcess) error {
	if ok, err := stillSame(p); err != nil || !ok {
		return err
	}
	err := unix.Kill(p.pid, unix.SIGTERM)
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	if errors.Is(err, unix.EPERM) && p.uid == 0 {
		// Repeat the identity check after the password prompt, before signalling.
		// Only a numeric PID and a quoted, verified ps record enter the script.
		pid := strconv.Itoa(p.pid)
		snapshot, readErr := exec.Command("/usr/bin/env", "LC_ALL=C", "/bin/ps", "-ww", "-p", pid, "-o", "uid=,lstart=,comm=").Output()
		if readErr != nil {
			return readErr
		}
		if ok, checkErr := stillSame(p); checkErr != nil || !ok {
			return checkErr
		}
		check := "LC_ALL=C /bin/ps -ww -p " + pid + " -o uid=,lstart=,comm="
		script := fmt.Sprintf("test \"$(%s)\" = %s && /bin/kill -TERM %s", check, shellSingleQuote(strings.TrimRight(string(snapshot), "\n")), pid)
		err = exec.Command("/usr/bin/osascript", "-e", `do shell script "`+escapeAppleScriptString(script)+`" with administrator privileges`).Run()
	}
	if err != nil {
		return err
	}
	for i := 0; i < 30; i++ {
		time.Sleep(100 * time.Millisecond)
		if ok, err := stillSame(p); err != nil || !ok {
			return err
		}
	}
	return errors.New("进程未响应退出请求")
}
