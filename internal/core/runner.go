package core

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"elevenbox/internal/helper"
	"elevenbox/internal/model"
)

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// StartOptions configures how Runner launches sing-box (direct child or privileged Helper).
type StartOptions struct {
	CorePath       string
	ConfigJSON     []byte
	ClashAPIPort   int
	ClashAPISecret string
	IsTun          bool
	HelperRequest  *helper.StartRequest
	LoadedNodeTags []string
}

// Runner manages the lifecycle of the sing-box core process and reads telemetry via Clash API.
type Runner struct {
	mu             sync.RWMutex
	cmd            *exec.Cmd
	exitDone       chan struct{}
	running        bool
	tunSession     bool
	viaHelper      bool
	helperStopCh   chan struct{}
	helperClient   *helper.Client
	startedAt      time.Time
	baseDir        string
	clashAPIPort   int
	clashAPISecret string
	loadedNodeTags map[string]struct{}
	logs           []model.LogEntry
	onUnexpected   func(err error)

	lastUpTotal   int64
	lastDownTotal int64
	lastSampleAt  time.Time
	upSpeed       int64
	downSpeed     int64
}

// SetHelperClient attaches the privileged Helper IPC client used for admin-free TUN launches.
func (r *Runner) SetHelperClient(c *helper.Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.helperClient = c
}

// NewRunner creates a sing-box core manager.
func NewRunner(baseDir string) *Runner {
	return &Runner{
		baseDir: baseDir,
		logs:    make([]model.LogEntry, 0, 200),
	}
}

// SetBaseDir updates the runtime working directory used for config and embedded core extraction.
func (r *Runner) SetBaseDir(dir string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.baseDir = dir
}

// SetUnexpectedExitHandler registers a callback invoked if sing-box crashes while expected to run.
func (r *Runner) SetUnexpectedExitHandler(fn func(err error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onUnexpected = fn
}

// ResolveCorePath searches for sing-box executable in custom path, local folder, bundled embedded core, and PATH.
func (r *Runner) ResolveCorePath(customPath string) (string, bool) {
	binName := "sing-box"
	if runtime.GOOS == "windows" {
		binName = "sing-box.exe"
	}

	// 1. Respect explicit custom core path if provided and valid
	if strings.TrimSpace(customPath) != "" {
		if st, err := os.Stat(customPath); err == nil && !st.IsDir() {
			if abs, err := filepath.Abs(customPath); err == nil {
				return abs, true
			}
			return customPath, true
		}
	}

	// 2. Check alongside executable, macOS .app bundle Resources, or local working folder
	candidates := []string{}
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candidates = append(candidates,
			filepath.Join(exeDir, "core", binName),
			filepath.Join(exeDir, binName),
			filepath.Join(exeDir, "..", "Resources", "core", binName),
			filepath.Join(exeDir, "..", "Resources", binName),
		)
	}
	candidates = append(candidates,
		filepath.Join("core", binName),
		filepath.Join(r.baseDir, "core", binName),
	)

	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			if abs, err := filepath.Abs(c); err == nil {
				return abs, true
			}
			return c, true
		}
	}

	// 3. Auto-extract bundled sing-box binary embedded inside ElevenBox.exe
	if embeddedPath, ok := ensureEmbeddedCore(r.baseDir); ok {
		return embeddedPath, true
	}

	// 4. Fallback to system PATH
	if p, err := exec.LookPath(binName); err == nil {
		return p, true
	}

	return filepath.Join("core", binName), false
}

// Start writes the compiled sing-box config and launches the core process.
func (r *Runner) Start(customCorePath string, configJSON []byte, clashAPIPort int, isTun bool) error {
	return r.StartWithOptions(StartOptions{
		CorePath:     customCorePath,
		ConfigJSON:   configJSON,
		ClashAPIPort: clashAPIPort,
		IsTun:        isTun,
	})
}

// StartWithOptions writes the compiled sing-box config and launches the core process directly
// or via the privileged Helper service for admin-free TUN mode.
func (r *Runner) StartWithOptions(opts StartOptions) error {
	// Ensure any previous sing-box process has fully exited and released ports & Wintun adapter
	_ = r.Stop()

	r.mu.Lock()
	var corePath string
	if opts.HelperRequest == nil {
		var ok bool
		corePath, ok = r.ResolveCorePath(opts.CorePath)
		if !ok {
			r.mu.Unlock()
			return fmt.Errorf("未找到 sing-box 内核文件，请下载并放置到 %s", corePath)
		}
	}
	baseDir := r.baseDir
	helperClient := r.helperClient
	r.mu.Unlock()

	tagSet := make(map[string]struct{}, len(opts.LoadedNodeTags))
	for _, t := range opts.LoadedNodeTags {
		if t != "" {
			tagSet[t] = struct{}{}
		}
	}

	cfgPath := filepath.Join(baseDir, "runtime-sing-box.json")
	if opts.HelperRequest == nil {
		if err := os.WriteFile(cfgPath, opts.ConfigJSON, 0o600); err != nil {
			return fmt.Errorf("写入运行时配置失败: %w", err)
		}
	}

	if opts.HelperRequest != nil {
		if helperClient == nil {
			return errors.New("TUN 后台护航服务客户端未初始化")
		}
		pid, err := helperClient.Start(*opts.HelperRequest)
		if err != nil {
			return err
		}
		stopCh := make(chan struct{})
		r.mu.Lock()
		r.cmd = nil
		r.exitDone = nil
		r.running = true
		r.viaHelper = true
		r.helperStopCh = stopCh
		r.tunSession = opts.IsTun
		r.startedAt = time.Now()
		r.clashAPIPort = opts.ClashAPIPort
		r.clashAPISecret = opts.ClashAPISecret
		r.loadedNodeTags = tagSet
		r.lastUpTotal = 0
		r.lastDownTotal = 0
		r.upSpeed = 0
		r.downSpeed = 0
		r.lastSampleAt = time.Now()
		r.appendLogLocked("info", "core", fmt.Sprintf("sing-box 已通过免提权服务启动 (PID: %d, TUN: %v)", pid, opts.IsTun))
		r.mu.Unlock()

		var sinceSeq int64
		if logsResp, logErr := helperClient.Logs(0); logErr == nil {
			sinceSeq = logsResp.LastSeq
		}
		go r.watchHelper(helperClient, stopCh, sinceSeq, pid)
		return nil
	}

	// Clean up any orphaned ElevenBox sing-box process left behind from a prior crash/force-kill
	cleanupStaleOwnCore(corePath)

	r.mu.Lock()
	cmd := exec.Command(corePath, "run", "-c", cfgPath)
	configureCommandWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		r.mu.Unlock()
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		r.mu.Unlock()
		return err
	}

	if err := cmd.Start(); err != nil {
		r.mu.Unlock()
		return fmt.Errorf("启动 sing-box 内核失败: %w", err)
	}

	exitDone := make(chan struct{})
	r.cmd = cmd
	r.exitDone = exitDone
	r.running = true
	r.viaHelper = false
	r.helperStopCh = nil
	r.tunSession = opts.IsTun
	r.startedAt = time.Now()
	r.clashAPIPort = opts.ClashAPIPort
	r.clashAPISecret = opts.ClashAPISecret
	r.loadedNodeTags = tagSet
	r.lastUpTotal = 0
	r.lastDownTotal = 0
	r.upSpeed = 0
	r.downSpeed = 0
	r.lastSampleAt = time.Now()
	r.appendLogLocked("info", "core", fmt.Sprintf("sing-box 已启动 (PID: %d, TUN: %v)", cmd.Process.Pid, opts.IsTun))
	r.mu.Unlock()

	go r.streamOutput("core", stdout)
	go r.streamOutput("core", stderr)

	earlyExit := make(chan error, 1)

	// Watch process exit
	go func(c *exec.Cmd, done chan struct{}) {
		waitErr := c.Wait()
		close(done)

		r.mu.Lock()
		wasRunning := r.running && r.cmd == c
		if wasRunning {
			r.running = false
			r.cmd = nil
			r.upSpeed = 0
			r.downSpeed = 0
			r.appendLogLocked("error", "guard", fmt.Sprintf("sing-box 意外退出: %v", waitErr))
		}
		handler := r.onUnexpected
		r.mu.Unlock()

		select {
		case earlyExit <- waitErr:
		default:
		}

		if wasRunning && handler != nil {
			if waitErr == nil {
				waitErr = errors.New("sing-box 进程提前结束")
			}
			handler(waitErr)
		}
	}(cmd, exitDone)

	// Observe brief startup window so immediate FATAL errors (port/TUN/config) are returned with real reason
	observeWait := 650 * time.Millisecond
	if opts.IsTun {
		observeWait = 1200 * time.Millisecond
	}
	select {
	case exitErr := <-earlyExit:
		time.Sleep(80 * time.Millisecond) // let stderr pipe flush last FATAL line
		detail := r.LastErrorLine()
		if detail != "" {
			return fmt.Errorf("sing-box 启动失败：%s", detail)
		}
		return fmt.Errorf("sing-box 启动后立即退出: %v", exitErr)
	case <-time.After(observeWait):
		return nil
	}
}

func (r *Runner) watchHelper(client *helper.Client, stopCh chan struct{}, lastSeq int64, pid int) {
	failures := 0
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			if logsResp, err := client.Logs(lastSeq); err == nil {
				if len(logsResp.Items) > 0 {
					r.mu.Lock()
					for _, it := range logsResp.Items {
						r.appendLogLocked(it.Level, "core", it.Message)
					}
					r.mu.Unlock()
				}
				if logsResp.LastSeq > lastSeq {
					lastSeq = logsResp.LastSeq
				}
			}

			st, err := client.Status()
			if err != nil {
				failures++
				if failures < 3 {
					continue
				}
				st.LastError = "TUN 服务连接中断，请检查后台服务"
			} else {
				failures = 0
			}
			if err != nil || !st.Running || st.PID != pid {
				r.mu.Lock()
				wasRunning := r.running && r.viaHelper && r.helperStopCh == stopCh
				if wasRunning {
					r.running = false
					r.viaHelper = false
					r.helperStopCh = nil
					r.upSpeed = 0
					r.downSpeed = 0
					msg := st.LastError
					if msg == "" {
						msg = "Helper 托管的 sing-box 进程提前结束"
					}
					r.appendLogLocked("error", "guard", fmt.Sprintf("sing-box 意外退出: %s", msg))
				}
				handler := r.onUnexpected
				r.mu.Unlock()

				if wasRunning && handler != nil {
					errMsg := st.LastError
					if errMsg == "" {
						errMsg = "sing-box 进程意外退出"
					}
					handler(errors.New(errMsg))
				}
				return
			}
		}
	}
}

// CleanupOrphans terminates any orphaned ElevenBox sing-box processes (used by emergency recovery).
func (r *Runner) CleanupOrphans(customCorePath string) {
	if corePath, ok := r.ResolveCorePath(customCorePath); ok {
		cleanupStaleOwnCore(corePath)
		r.mu.RLock()
		hc := r.helperClient
		r.mu.RUnlock()
		if hc != nil && hc.IsAvailable() {
			_ = hc.Stop()
		}
	}
}

// Stop terminates the running sing-box process and waits until it has completely exited.
func (r *Runner) Stop() error {
	r.mu.Lock()
	if !r.running || (r.cmd == nil && !r.viaHelper) {
		r.running = false
		r.cmd = nil
		r.viaHelper = false
		r.helperStopCh = nil
		r.upSpeed = 0
		r.downSpeed = 0
		r.mu.Unlock()
		return nil
	}
	cmd := r.cmd
	done := r.exitDone
	wasTun := r.tunSession
	wasHelper := r.viaHelper
	stopCh := r.helperStopCh
	hc := r.helperClient
	r.running = false
	r.tunSession = false
	r.viaHelper = false
	r.helperStopCh = nil
	r.cmd = nil
	r.exitDone = nil
	r.upSpeed = 0
	r.downSpeed = 0
	r.appendLogLocked("info", "core", "正在停止 sing-box 内核")
	r.mu.Unlock()

	if wasHelper {
		if stopCh != nil {
			close(stopCh)
		}
		if hc != nil {
			return hc.Stop()
		}
		return nil
	}

	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	// Give Windows Wintun driver a short grace window to destroy the virtual interface cleanly
	if wasTun {
		time.Sleep(450 * time.Millisecond)
	} else {
		time.Sleep(120 * time.Millisecond)
	}
	return nil
}

// LastErrorLine returns the most recent error/fatal line emitted by sing-box.
func (r *Runner) LastErrorLine() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := len(r.logs) - 1; i >= 0; i-- {
		if r.logs[i].Source == "core" && (r.logs[i].Level == "error" || strings.Contains(strings.ToLower(r.logs[i].Message), "fatal")) {
			return r.logs[i].Message
		}
	}
	return ""
}

// IsRunning returns whether sing-box is currently active.
func (r *Runner) IsRunning() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.running
}

// UptimeSeconds returns elapsed seconds since the current core session started.
func (r *Runner) UptimeSeconds() int64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !r.running {
		return 0
	}
	return int64(time.Since(r.startedAt).Seconds())
}

// AddLog records a structured application log entry.
func (r *Runner) AddLog(level, source, msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.appendLogLocked(level, source, msg)
}

func (r *Runner) appendLogLocked(level, source, msg string) {
	cleaned := strings.TrimSpace(ansiRegexp.ReplaceAllString(msg, ""))
	entry := model.LogEntry{
		Time:    time.Now().Format("15:04:05"),
		Level:   level,
		Source:  source,
		Message: cleaned,
	}
	if entry.Message == "" {
		return
	}
	r.logs = append(r.logs, entry)
	if len(r.logs) > 300 {
		r.logs = r.logs[len(r.logs)-300:]
	}
}

// GetLogs returns recent log lines.
func (r *Runner) GetLogs() []model.LogEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]model.LogEntry, len(r.logs))
	copy(out, r.logs)
	return out
}

func (r *Runner) streamOutput(source string, reader io.Reader) {
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := scanner.Text()
		level := "info"
		lower := strings.ToLower(line)
		if strings.Contains(lower, "error") || strings.Contains(lower, "fatal") {
			level = "error"
		} else if strings.Contains(lower, "warn") {
			level = "warn"
		}
		r.AddLog(level, source, line)
	}
}

type clashConnectionsResp struct {
	DownloadTotal int64 `json:"downloadTotal"`
	UploadTotal   int64 `json:"uploadTotal"`
	Connections   []struct {
		ID       string `json:"id"`
		Metadata struct {
			Network         string `json:"network"`
			Host            string `json:"host"`
			DestinationIP   string `json:"destinationIP"`
			DestinationPort string `json:"destinationPort"`
		} `json:"metadata"`
		Upload   int64    `json:"upload"`
		Download int64    `json:"download"`
		Start    string   `json:"start"`
		Chains   []string `json:"chains"`
		Rule     string   `json:"rule"`
	} `json:"connections"`
}

// PollTelemetry fetches live traffic and active connections from sing-box Clash API.
func (r *Runner) PollTelemetry() (upSpeed, downSpeed, upTotal, downTotal int64, conns []model.ConnectionInfo) {
	upSpeed, downSpeed, upTotal, downTotal, _, _, conns = r.PollTelemetryWithDelta()
	return
}

// HasLoadedNodeTag reports whether the currently running sing-box selector contains the given outbound tag.
func (r *Runner) HasLoadedNodeTag(tag string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !r.running || r.loadedNodeTags == nil {
		return false
	}
	_, ok := r.loadedNodeTags[tag]
	return ok
}

// SwitchProxy hot-switches the active outbound inside a sing-box selector group via Clash API.
func (r *Runner) SwitchProxy(groupTag, outboundTag string) error {
	payload, err := json.Marshal(map[string]string{"name": outboundTag})
	if err != nil {
		return err
	}
	resp, err := r.doClashAPIRequest(http.MethodPut, "/proxies/"+url.PathEscape(groupTag), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Clash API 切换节点失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	var current struct{ Now string }
	if err := r.readClash("/proxies/"+url.PathEscape(groupTag), &current); err != nil {
		return err
	}
	if current.Now != outboundTag {
		return errors.New("内核未切换到目标节点")
	}
	return nil
}

// SwitchMode hot-switches clash_mode ("rule" / "global" / "direct") via Clash API without restarting sing-box.
func (r *Runner) SwitchMode(mode string) error {
	payload, err := json.Marshal(map[string]string{"mode": mode})
	if err != nil {
		return err
	}
	resp, err := r.doClashAPIRequest(http.MethodPatch, "/configs", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Clash API 切换分流模式失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	var current struct{ Mode string }
	if err := r.readClash("/configs", &current); err != nil {
		return err
	}
	if !strings.EqualFold(current.Mode, mode) {
		return errors.New("内核未切换到目标分流模式")
	}
	return nil
}

func (r *Runner) readClash(path string, v any) error {
	resp, err := r.doClashAPIRequest(http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Clash API 状态读取失败 (%d)", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

func (r *Runner) doClashAPIRequest(method, path string, body io.Reader) (*http.Response, error) {
	r.mu.RLock()
	running := r.running
	port := r.clashAPIPort
	secret := r.clashAPISecret
	r.mu.RUnlock()

	if !running || port <= 0 {
		return nil, errors.New("Clash API 未运行")
	}

	req, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", port, path), body)
	if err != nil {
		return nil, err
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 1200 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return client.Do(req)
}

// PollTelemetryWithDelta returns live traffic, exact incremental bytes since the previous poll, and active connections.
func (r *Runner) PollTelemetryWithDelta() (upSpeed, downSpeed, upTotal, downTotal, deltaUp, deltaDown int64, conns []model.ConnectionInfo) {
	resp, err := r.doClashAPIRequest(http.MethodGet, "/connections", nil)
	if err != nil {
		r.mu.RLock()
		defer r.mu.RUnlock()
		return r.upSpeed, r.downSpeed, r.lastUpTotal, r.lastDownTotal, 0, 0, []model.ConnectionInfo{}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		r.mu.RLock()
		defer r.mu.RUnlock()
		return r.upSpeed, r.downSpeed, r.lastUpTotal, r.lastDownTotal, 0, 0, []model.ConnectionInfo{}
	}

	var payload clashConnectionsResp
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, 0, 0, 0, 0, 0, []model.ConnectionInfo{}
	}

	now := time.Now()
	r.mu.Lock()
	elapsed := now.Sub(r.lastSampleAt).Seconds()
	if payload.UploadTotal >= r.lastUpTotal {
		deltaUp = payload.UploadTotal - r.lastUpTotal
	}
	if payload.DownloadTotal >= r.lastDownTotal {
		deltaDown = payload.DownloadTotal - r.lastDownTotal
	}
	if elapsed >= 0.2 {
		r.upSpeed = int64(float64(deltaUp) / elapsed)
		r.downSpeed = int64(float64(deltaDown) / elapsed)
		r.lastUpTotal = payload.UploadTotal
		r.lastDownTotal = payload.DownloadTotal
		r.lastSampleAt = now
	} else {
		deltaUp = 0
		deltaDown = 0
	}
	upSpeed = r.upSpeed
	downSpeed = r.downSpeed
	upTotal = payload.UploadTotal
	downTotal = payload.DownloadTotal
	r.mu.Unlock()

	conns = make([]model.ConnectionInfo, 0, len(payload.Connections))
	for _, c := range payload.Connections {
		host := c.Metadata.Host
		if host == "" {
			host = c.Metadata.DestinationIP
		}
		dest := c.Metadata.DestinationIP
		if c.Metadata.DestinationPort != "" {
			dest = dest + ":" + c.Metadata.DestinationPort
		}
		chain := "direct"
		if len(c.Chains) > 0 {
			chain = strings.Join(c.Chains, " → ")
		}
		conns = append(conns, model.ConnectionInfo{
			ID:          c.ID,
			Host:        host,
			Destination: dest,
			Network:     strings.ToUpper(c.Metadata.Network),
			Rule:        c.Rule,
			Chain:       chain,
			Upload:      c.Upload,
			Download:    c.Download,
			Start:       c.Start,
		})
	}
	return upSpeed, downSpeed, upTotal, downTotal, deltaUp, deltaDown, conns
}
