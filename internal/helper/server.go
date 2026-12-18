package helper

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// Server supervises the privileged sing-box child process and serves an authenticated local HTTP API.
type Server struct {
	token string

	mu         sync.Mutex
	cmd        *exec.Cmd
	exitDone   chan struct{}
	running    bool
	tun        bool
	pid        int
	startedAt  time.Time
	lastError  string
	logs       []LogItem
	nextSeq    int64
}

// NewServer constructs a helper server authenticated with the given bearer token.
func NewServer(token string) *Server {
	return &Server{
		token: token,
		logs:  make([]LogItem, 0, 256),
	}
}

// Handler returns the authenticated HTTP mux for the helper API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/ping", s.handlePing)
	mux.HandleFunc("/v1/start", s.handleStart)
	mux.HandleFunc("/v1/stop", s.handleStop)
	mux.HandleFunc("/v1/status", s.handleStatus)
	mux.HandleFunc("/v1/logs", s.handleLogs)
	mux.HandleFunc("/v1/cleanup", s.handleCleanup)
	return s.authMiddleware(mux)
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Reject any browser-originated requests to mitigate CORS / DNS-rebinding attacks.
		if r.Header.Get("Origin") != "" {
			writeJSONError(w, http.StatusForbidden, "origin header not allowed")
			return
		}
		got := r.Header.Get(TokenHeader)
		if s.token == "" || len(got) != len(s.token) || subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	running := s.running
	tun := s.tun
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, PingResponse{
		OK:      true,
		Version: ProtocolVersion,
		PID:     os.Getpid(),
		Running: running,
		TUN:     tun,
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	var uptime int64
	if s.running && !s.startedAt.IsZero() {
		uptime = int64(time.Since(s.startedAt).Seconds())
	}
	resp := StatusResponse{
		Running:       s.running,
		TUN:           s.tun,
		PID:           s.pid,
		UptimeSeconds: uptime,
		LastError:     s.lastError,
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var since int64
	if raw := r.URL.Query().Get("since"); raw != "" {
		if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil && parsed > 0 {
			since = parsed
		}
	}

	s.mu.Lock()
	items := make([]LogItem, 0, len(s.logs))
	for _, it := range s.logs {
		if it.Seq > since {
			items = append(items, it)
		}
	}
	lastSeq := s.nextSeq
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, LogsResponse{
		Items:   items,
		LastSeq: lastSeq,
	})
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req StartRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if err := ValidateCoreAndConfig(req.CorePath, req.ConfigPath); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	pid, err := s.StartCore(req.CorePath, req.ConfigPath, req.TUN)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, StartResponse{OK: true, PID: pid})
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.StopCore()
	writeJSON(w, http.StatusOK, StopResponse{OK: true})
}

func (s *Server) handleCleanup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req CleanupRequest
	_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req)
	s.StopCore()
	if strings.TrimSpace(req.CorePath) != "" {
		cleanupOrphanedCore(req.CorePath)
	}
	writeJSON(w, http.StatusOK, StopResponse{OK: true})
}

// StartCore stops any active core child and starts sing-box with the validated paths.
func (s *Server) StartCore(corePath, configPath string, isTun bool) (int, error) {
	s.StopCore()
	cleanupOrphanedCore(corePath)

	cmd := exec.Command(corePath, "run", "-c", configPath)
	configureHelperCmd(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return 0, err
	}

	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("启动 sing-box 内核失败: %w", err)
	}

	exitDone := make(chan struct{})
	pid := cmd.Process.Pid

	s.mu.Lock()
	s.cmd = cmd
	s.exitDone = exitDone
	s.running = true
	s.tun = isTun
	s.pid = pid
	s.startedAt = time.Now()
	s.lastError = ""
	s.appendLogLocked("info", fmt.Sprintf("Helper 已拉起 sing-box (PID: %d, TUN: %v)", pid, isTun))
	s.mu.Unlock()

	go s.streamOutput(stdout)
	go s.streamOutput(stderr)

	earlyExit := make(chan error, 1)
	go func(c *exec.Cmd, done chan struct{}) {
		waitErr := c.Wait()
		close(done)

		s.mu.Lock()
		if s.running && s.cmd == c {
			s.running = false
			s.cmd = nil
			s.pid = 0
			detail := s.lastErrorLineLocked()
			if detail != "" {
				s.lastError = detail
			} else if waitErr != nil {
				s.lastError = waitErr.Error()
			} else {
				s.lastError = "sing-box 进程提前结束"
			}
			s.appendLogLocked("error", fmt.Sprintf("sing-box 意外退出: %s", s.lastError))
		}
		s.mu.Unlock()

		select {
		case earlyExit <- waitErr:
		default:
		}
	}(cmd, exitDone)

	observeWait := 650 * time.Millisecond
	if isTun {
		observeWait = 1200 * time.Millisecond
	}
	select {
	case exitErr := <-earlyExit:
		time.Sleep(80 * time.Millisecond)
		s.mu.Lock()
		detail := s.lastErrorLineLocked()
		s.mu.Unlock()
		if detail != "" {
			return 0, fmt.Errorf("sing-box 启动失败：%s", detail)
		}
		if exitErr != nil {
			return 0, fmt.Errorf("sing-box 启动后立即退出: %v", exitErr)
		}
		return 0, errors.New("sing-box 启动后立即退出")
	case <-time.After(observeWait):
		return pid, nil
	}
}

// StopCore terminates the managed sing-box child process cleanly.
func (s *Server) StopCore() {
	s.mu.Lock()
	if !s.running || s.cmd == nil {
		s.running = false
		s.cmd = nil
		s.pid = 0
		s.tun = false
		s.mu.Unlock()
		return
	}
	cmd := s.cmd
	done := s.exitDone
	wasTun := s.tun
	s.running = false
	s.cmd = nil
	s.pid = 0
	s.tun = false
	s.exitDone = nil
	s.appendLogLocked("info", "Helper 正在停止 sing-box 内核")
	s.mu.Unlock()

	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	if wasTun {
		time.Sleep(450 * time.Millisecond)
	} else {
		time.Sleep(120 * time.Millisecond)
	}
}

func (s *Server) streamOutput(reader io.Reader) {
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
		s.mu.Lock()
		s.appendLogLocked(level, line)
		s.mu.Unlock()
	}
}

func (s *Server) appendLogLocked(level, msg string) {
	cleaned := strings.TrimSpace(ansiRegexp.ReplaceAllString(msg, ""))
	if cleaned == "" {
		return
	}
	s.nextSeq++
	s.logs = append(s.logs, LogItem{
		Seq:     s.nextSeq,
		Level:   level,
		Message: cleaned,
	})
	if len(s.logs) > 300 {
		s.logs = s.logs[len(s.logs)-300:]
	}
}

func (s *Server) lastErrorLineLocked() string {
	for i := len(s.logs) - 1; i >= 0; i-- {
		it := s.logs[i]
		if it.Level == "error" || strings.Contains(strings.ToLower(it.Message), "fatal") {
			return it.Message
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, ErrorResponse{Error: msg})
}
