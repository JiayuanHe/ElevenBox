//go:build windows

package helper

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

var (
	shell32DLL    = syscall.NewLazyDLL("shell32.dll")
	shellExecuteW = shell32DLL.NewProc("ShellExecuteW")
)

func helperBaseDir() string {
	programData := strings.TrimSpace(os.Getenv("ProgramData"))
	if programData == "" {
		programData = `C:\ProgramData`
	}
	return filepath.Join(programData, "ElevenBox")
}

func helperBinPath() string {
	return filepath.Join(helperBaseDir(), "elevenbox-helper.exe")
}

func helperTokenPath() string {
	return filepath.Join(helperBaseDir(), "helper.token")
}

func helperAddrPath() string {
	return filepath.Join(helperBaseDir(), "helper.addr")
}

func isHelperInstalled() bool {
	if _, err := os.Stat(helperTokenPath()); err != nil {
		return false
	}
	if _, err := os.Stat(helperBinPath()); err != nil {
		return false
	}
	return true
}

func configureHelperCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
	}
}

func cleanupOrphanedCore(corePath string) {
	if strings.TrimSpace(corePath) == "" {
		return
	}
	absTarget, err := filepath.Abs(corePath)
	if err != nil {
		absTarget = corePath
	}
	baseName := strings.TrimSuffix(filepath.Base(absTarget), filepath.Ext(absTarget))
	if baseName == "" {
		return
	}

	escapedPath := strings.ReplaceAll(absTarget, `'`, `''`)
	escapedName := strings.ReplaceAll(baseName, `'`, `''`)
	psCmd := `$procs = Get-Process -Name '` + escapedName + `' -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq '` + escapedPath + `' }; ` +
		`if ($procs) { $procs | Stop-Process -Force -ErrorAction SilentlyContinue; Write-Output "KILLED" }`

	cmd := exec.Command("powershell", "-NoProfile", "-Command", psCmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.Output(); err == nil && strings.Contains(string(out), "KILLED") {
		time.Sleep(250 * time.Millisecond)
	}
}

type windowsServiceHandler struct {
	srv      *Server
	httpSrv  *http.Server
	listener net.Listener
}

func (h *windowsServiceHandler) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown
	changes <- svc.Status{State: svc.StartPending}

	errCh := make(chan error, 1)
	go func() {
		errCh <- h.httpSrv.Serve(h.listener)
	}()

	changes <- svc.Status{State: svc.Running, Accepts: accepted}

	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				changes <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				h.srv.StopCore()
				_ = h.httpSrv.Close()
				return false, 0
			}
		case err := <-errCh:
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				h.srv.StopCore()
				return false, 1
			}
			return false, 0
		}
	}
}

// RunService executes the Helper HTTP daemon, under Windows SCM when invoked as a service.
func RunService() error {
	tokBytes, err := os.ReadFile(helperTokenPath())
	if err != nil {
		return fmt.Errorf("failed to read helper token: %w", err)
	}
	token := strings.TrimSpace(string(tokBytes))
	if token == "" {
		return errors.New("helper token is empty")
	}

	ln, err := net.Listen("tcp", DefaultWindowsAddr)
	if err != nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return fmt.Errorf("failed to listen on loopback: %w", err)
		}
	}
	_ = os.MkdirAll(helperBaseDir(), 0o755)
	_ = os.WriteFile(helperAddrPath(), []byte(ln.Addr().String()), 0o644)

	srv := NewServer(token)
	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	isSvc, err := svc.IsWindowsService()
	if err == nil && isSvc {
		return svc.Run(ServiceName, &windowsServiceHandler{
			srv:      srv,
			httpSrv:  httpSrv,
			listener: ln,
		})
	}

	return httpSrv.Serve(ln)
}

// InstallLocal installs or upgrades the ElevenBoxHelper Windows Service (requires elevated privileges).
func InstallLocal() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}

	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接 Windows 服务管理器失败: %w", err)
	}
	defer m.Disconnect()

	// Stop and remove any previous service registration so binary replacement never fails on file locks
	if existing, openErr := m.OpenService(ServiceName); openErr == nil {
		_, _ = existing.Control(svc.Stop)
		waitServiceStopped(existing, 6*time.Second)
		_ = existing.Delete()
		_ = existing.Close()
		time.Sleep(400 * time.Millisecond)
	}

	dir := helperBaseDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建 Helper 目录失败: %w", err)
	}

	dstBin := helperBinPath()
	if err := copyFileAtomic(exePath, dstBin); err != nil {
		return fmt.Errorf("部署 Helper 可执行文件失败: %w", err)
	}

	var rawTok [32]byte
	if _, err := rand.Read(rawTok[:]); err != nil {
		return err
	}
	token := hex.EncodeToString(rawTok[:])
	if err := os.WriteFile(helperTokenPath(), []byte(token), 0o644); err != nil {
		return fmt.Errorf("写入 Helper 密钥失败: %w", err)
	}

	s, err := m.CreateService(ServiceName, dstBin, mgr.Config{
		DisplayName: ServiceDisplayName,
		Description: "Allows ElevenBox to run sing-box TUN mode without UAC prompts.",
		StartType:   mgr.StartAutomatic,
	}, "--helper-service")
	if err != nil {
		return fmt.Errorf("创建 Windows 服务失败: %w", err)
	}
	defer s.Close()

	if err := s.Start(); err != nil {
		return fmt.Errorf("启动 Windows 服务失败: %w", err)
	}
	return nil
}

// UninstallLocal stops and removes the ElevenBoxHelper Windows Service (requires elevated privileges).
func UninstallLocal() error {
	if m, err := mgr.Connect(); err == nil {
		defer m.Disconnect()
		if s, openErr := m.OpenService(ServiceName); openErr == nil {
			_, _ = s.Control(svc.Stop)
			waitServiceStopped(s, 6*time.Second)
			_ = s.Delete()
			_ = s.Close()
			time.Sleep(300 * time.Millisecond)
		}
	}

	_ = os.Remove(helperTokenPath())
	_ = os.Remove(helperAddrPath())
	_ = os.Remove(helperBinPath())
	_ = os.Remove(helperBaseDir())
	return nil
}

// InstallElevated prompts UAC (if not already admin) to install & start the Helper service, then waits until ready.
func InstallElevated() error {
	if err := runElevatedFlag("--helper-install"); err != nil {
		return err
	}
	return NewClient().WaitReady(10 * time.Second)
}

// UninstallElevated prompts UAC (if not already admin) to uninstall the Helper service.
func UninstallElevated() error {
	return runElevatedFlag("--helper-uninstall")
}

func runElevatedFlag(flag string) error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}

	verb, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := syscall.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	params, err := syscall.UTF16PtrFromString(flag)
	if err != nil {
		return err
	}
	ret, _, callErr := shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(params)),
		0,
		0, // SW_HIDE
	)
	if ret <= 32 {
		return callErr
	}
	return nil
}

func waitServiceStopped(s *mgr.Service, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := s.Query()
		if err != nil || st.State == svc.Stopped {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Remove(dst)
	return os.Rename(tmp, dst)
}
