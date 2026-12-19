//go:build windows

package helper

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"elevenbox/internal/core/embedded"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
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
	dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return `C:\Program Files\ElevenBoxHelper`
	}
	return filepath.Join(dir, "ElevenBoxHelper")
}

func pipeName(token string) string {
	return fmt.Sprintf(`\\.\pipe\ElevenBoxHelper-%x`, sha256.Sum256([]byte(token)))
}

func dialHelper(ctx context.Context, token string) (net.Conn, error) {
	return winio.DialPipeAccess(ctx, pipeName(token), windows.GENERIC_READ|windows.FILE_WRITE_DATA)
}

func dirSDDL(sid string) string {
	return "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FRFX;;;" + sid + ")"
}
func protectDir(dir, sid string) error {
	sd, err := windows.SecurityDescriptorFromString(dirSDDL(sid))
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}

// Only the service's embedded core is staged here, never a GUI-supplied file.
func trustedCore() (string, error) {
	path := filepath.Join(helperBaseDir(), "elevenbox-tun.exe")
	gz, err := gzip.NewReader(bytes.NewReader(embedded.WindowsCore))
	if err != nil {
		return "", err
	}
	defer gz.Close()
	f, err := os.CreateTemp(helperBaseDir(), "core-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, gz)
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

func helperBinPath() string {
	return filepath.Join(helperBaseDir(), "elevenbox-helper.exe")
}

func helperTokenPath() string {
	return filepath.Join(helperBaseDir(), "helper.token")
}

func isHelperInstalled() bool {
	// Query SCM with minimal rights so stale files from legacy installs don't look like a running service.
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(m)
	h, err := windows.OpenService(m, syscall.StringToUTF16Ptr(ServiceName), windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	windows.CloseServiceHandle(h)
	return true
}

func configureHelperCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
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

	rawSID, err := os.ReadFile(filepath.Join(helperBaseDir(), "owner.sid"))
	if err != nil {
		return err
	}
	owner, err := windows.StringToSid(string(rawSID))
	if err != nil {
		return err
	}
	ln, err := winio.ListenPipe(pipeName(token), &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;0x0012008b;;;" + owner.String() + ")"})
	if err != nil {
		return err
	}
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
	if len(os.Args) != 3 {
		return errors.New("missing installer SID")
	}
	owner, err := windows.StringToSid(os.Args[2])
	if err != nil {
		return err
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}

	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接 Windows 服务管理器失败: %w", err)
	}
	defer m.Disconnect()

	if err := removeService(m); err != nil {
		return err
	}

	dir := helperBaseDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建 Helper 目录失败: %w", err)
	}

	if err := protectDir(dir, owner.String()); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "owner.sid"), []byte(owner.String()), 0600); err != nil {
		return err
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
	if err := os.WriteFile(helperTokenPath(), []byte(token), 0o600); err != nil {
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

func removeService(m *mgr.Mgr) error {
	existing, err := m.OpenService(ServiceName)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	if err != nil {
		return err
	}
	defer existing.Close()
	_, _ = existing.Control(svc.Stop)
	if err := waitServiceStopped(existing, 8*time.Second); err != nil {
		return err
	}
	return existing.Delete()
}

// UninstallLocal stops and removes the ElevenBoxHelper Windows Service (requires elevated privileges).
func UninstallLocal() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if err := removeService(m); err != nil {
		return err
	}
	_ = os.Remove(helperTokenPath())
	_ = os.Remove(filepath.Join(helperBaseDir(), "owner.sid"))
	_ = os.Remove(filepath.Join(helperBaseDir(), "elevenbox-tun.exe"))
	_ = os.Remove(filepath.Join(helperBaseDir(), "rulesets", "geoip-cn.srs"))
	_ = os.Remove(filepath.Join(helperBaseDir(), "rulesets", "geosite-cn.srs"))
	_ = os.Remove(filepath.Join(helperBaseDir(), "rulesets"))
	_ = os.Remove(helperBinPath())
	_ = os.Remove(helperBaseDir())
	return nil
}

// InstallElevated prompts UAC (if not already admin) to install & start the Helper service, then waits until ready.
func InstallElevated() error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	if err := runElevatedFlag("--helper-install " + user.User.Sid.String()); err != nil {
		return err
	}
	return NewClient().WaitReady(10 * time.Second)
}

// UninstallElevated prompts UAC (if not already admin) to uninstall the Helper service.
func UninstallElevated() error {
	if err := runElevatedFlag("--helper-uninstall"); err != nil {
		return err
	}
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if !isHelperInstalled() && !NewClient().IsAvailable() {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("卸载服务超时")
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

func waitServiceStopped(s *mgr.Service, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := s.Query()
		if err != nil {
			return err
		}
		if st.State == svc.Stopped {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("等待旧版服务退出超时")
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
