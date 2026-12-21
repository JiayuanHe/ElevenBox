package speedtest

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"elevenbox/internal/config"
	"elevenbox/internal/model"
)

var (
	defaultLatencyProbes = []string{
		"https://cp.cloudflare.com/generate_204",
		"https://www.gstatic.com/generate_204",
	}
	defaultBandwidthTargets = []string{
		"https://speed.cloudflare.com/__down?bytes=26214400",
		"https://cachefly.cachefly.net/10mb.test",
		"https://proof.ovh.net/files/10Mb.dat",
	}
)

// TestAll measures TCP handshake latency concurrently for all nodes (fallback when core is unavailable).
func TestAll(nodes []model.Node) []model.Node {
	results := make([]model.Node, len(nodes))
	copy(results, nodes)

	sem := make(chan struct{}, 16)
	var wg sync.WaitGroup

	for i := range results {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx].LatencyMs = MeasureNode(results[idx])
		}(i)
	}
	wg.Wait()
	return results
}

// TestLatencyFast is used for unattended failover and auto-selection.
func TestLatencyFast(corePath, tempDir string, nodes []model.Node) []model.Node {
	return legacyBatch(corePath, tempDir, nodes, false)
}
func TestAllWithSpeed(corePath, tempDir string, nodes []model.Node) []model.Node {
	return legacyBatch(corePath, tempDir, nodes, true)
}
func legacyBatch(corePath, tempDir string, nodes []model.Node, speed bool) []model.Node {
	out := append([]model.Node{}, nodes...)
	if len(out) == 0 {
		return out
	}
	if err := RunBatch(context.Background(), corePath, tempDir, out, speed, func(model.Node) {}); err != nil {
		return TestAll(nodes)
	}
	return out
}

// RunBatch reports a node once, after its final measurement. Both passes join
// their workers before the temporary core and its private config are removed.
func RunBatch(ctx context.Context, corePath, tempDir string, nodes []model.Node, speed bool, report func(model.Node)) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !coreExists(corePath) {
		return fmt.Errorf("未找到测速内核")
	}
	ports, cleanup, err := startBatchCore(ctx, corePath, tempDir, nodes)
	if err != nil {
		return fmt.Errorf("测速内核启动失败")
	}
	defer cleanup()
	parallel(ctx, len(nodes), 16, func(i int) {
		n := &nodes[i]
		n.LatencyMs = -1
		if p := ports[n.ID]; p > 0 {
			n.LatencyMs = probeHTTPLatency(ctx, p)
		}
		if speed && n.LatencyMs <= 0 {
			n.SpeedBps = -1
		}
		if ctx.Err() == nil && (!speed || n.LatencyMs <= 0) {
			report(*n)
		}
	})
	if speed {
		workers := 1
		if len(nodes) > 4 {
			workers = 2
		}
		parallel(ctx, len(nodes), workers, func(i int) {
			n := &nodes[i]
			if n.LatencyMs <= 0 {
				return
			}
			n.SpeedBps = measureStreamBandwidth(ctx, ports[n.ID])
			if ctx.Err() == nil {
				report(*n)
			}
		})
	}
	return ctx.Err()
}

func parallel(ctx context.Context, count, limit int, work func(int)) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, limit)
	defer wg.Wait()
	for i := 0; i < count; i++ {
		select {
		case <-ctx.Done():
			return
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if ctx.Err() == nil {
				work(i)
			}
		}()
	}
}

// TestSingleNode measures real proxy latency and steady-state download bandwidth for one node.
func TestSingleNode(corePath string, tempDir string, node model.Node) model.Node {
	res := TestAllWithSpeed(corePath, tempDir, []model.Node{node})
	if len(res) == 0 {
		return node
	}
	return res[0]
}

// MeasureNode performs a TCP dial latency test to the node endpoint.
func MeasureNode(node model.Node) int {
	addr := net.JoinHostPort(node.Server, fmt.Sprintf("%d", node.Port))
	start := time.Now()
	conn, err := net.DialTimeout("tcp", addr, 2500*time.Millisecond)
	if err != nil {
		return -1
	}
	_ = conn.Close()
	ms := int(time.Since(start).Milliseconds())
	if ms < 1 {
		ms = 1
	}
	return ms
}

// PickBestNode prefers a reachable node with highest speed and lowest latency.
func PickBestNode(nodes []model.Node) string {
	bestID := ""
	bestScore := -1.0

	for _, n := range nodes {
		if n.LatencyMs <= 0 {
			continue
		}
		score := 10000.0 / float64(n.LatencyMs+10)
		if n.SpeedBps > 0 {
			mbps := float64(n.SpeedBps) / (1024 * 1024)
			score += 1000.0 + mbps*120.0
		}
		if score > bestScore {
			bestScore = score
			bestID = n.ID
		}
	}
	return bestID
}

func coreExists(corePath string) bool {
	if corePath == "" {
		return false
	}
	_, err := os.Stat(corePath)
	return err == nil
}

func startBatchCore(ctx context.Context, corePath string, tempDir string, nodes []model.Node) (map[string]int, func(), error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		ports, cleanup, err := startBatchCoreOnce(ctx, corePath, tempDir, nodes)
		if err == nil {
			return ports, cleanup, nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	return nil, nil, lastErr
}

func startBatchCoreOnce(ctx context.Context, corePath string, tempDir string, nodes []model.Node) (map[string]int, func(), error) {
	ports := make(map[string]int, len(nodes))
	listeners := make([]net.Listener, 0, len(nodes))
	for _, n := range nodes {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			continue
		}
		addr := ln.Addr().(*net.TCPAddr)
		ports[n.ID] = addr.Port
		listeners = append(listeners, ln)
	}
	for _, ln := range listeners {
		_ = ln.Close()
	}

	cfgBytes, err := config.CompileSpeedTestBatch(nodes, ports)
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return nil, nil, err
	}
	cfgFile := filepath.Join(tempDir, fmt.Sprintf("batch-speed-%d.json", time.Now().UnixNano()))
	if err := os.WriteFile(cfgFile, cfgBytes, 0o600); err != nil {
		return nil, nil, err
	}

	cmd := exec.CommandContext(ctx, corePath, "run", "-c", cfgFile)
	hideProbeWindow(cmd)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(cfgFile)
		return nil, nil, err
	}

	cleanup := func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		_ = os.Remove(cfgFile)
	}

	// Wait until the LAST assigned port is listening so all inbounds are ready before probing.
	lastPort := 0
	for i := len(nodes) - 1; i >= 0; i-- {
		if p := ports[nodes[i].ID]; p > 0 {
			lastPort = p
			break
		}
	}
	ready := false
	deadline := time.Now().Add(3500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			break
		}
		c, dialErr := (&net.Dialer{Timeout: 120 * time.Millisecond}).DialContext(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", lastPort))
		if dialErr == nil {
			_ = c.Close()
			ready = true
			break
		}
		time.Sleep(35 * time.Millisecond)
	}
	if !ready {
		cleanup()
		return nil, nil, fmt.Errorf("测速内核启动超时")
	}

	return ports, cleanup, nil
}

func probeHTTPLatency(ctx context.Context, port int) int {
	proxyURL, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	tr := &http.Transport{
		Proxy:                 http.ProxyURL(proxyURL),
		DisableKeepAlives:     false,
		MaxIdleConnsPerHost:   2,
		TLSHandshakeTimeout:   2200 * time.Millisecond,
		ResponseHeaderTimeout: 2200 * time.Millisecond,
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{Transport: tr}
	return probeHTTPLatencyTargetsContext(ctx, client, defaultLatencyProbes)
}

func probeHTTPLatencyTargets(client *http.Client, probes []string) int {
	return probeHTTPLatencyTargetsContext(context.Background(), client, probes)
}
func probeHTTPLatencyTargetsContext(parent context.Context, client *http.Client, probes []string) int {
	doOnce := func(target string, timeout time.Duration) (int, bool) {
		ctx, cancel := context.WithTimeout(parent, timeout)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return -1, false
		}
		req.Header.Set("Connection", "keep-alive")
		start := time.Now()
		resp, err := client.Do(req)
		if err != nil {
			return -1, false
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 400 {
			return -1, false
		}
		ms := int(time.Since(start).Milliseconds())
		if ms < 1 {
			ms = 1
		}
		return ms, true
	}

	for _, target := range probes {
		// 1st request warms up proxy tunnel + TLS session
		firstMs, ok := doOnce(target, 2500*time.Millisecond)
		if !ok {
			continue
		}

		// Measure 2 consecutive keep-alive RTT samples over the reused tunnel and take the minimum
		// to eliminate single-packet jitter spikes.
		best := -1
		for round := 0; round < 2; round++ {
			ms, okSample := doOnce(target, 1800*time.Millisecond)
			if okSample && ms > 0 {
				if best < 0 || ms < best {
					best = ms
				}
			}
		}
		if best > 0 {
			return best
		}
		return firstMs
	}
	return -1
}

// measureStreamBandwidth streams from global Anycast CDNs, skips TCP slow-start warm-up,
// and measures steady-state download throughput (bytes/sec).
func measureStreamBandwidth(ctx context.Context, port int) int64 {
	proxyURL, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	tr := &http.Transport{
		Proxy:                 http.ProxyURL(proxyURL),
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   2000 * time.Millisecond,
		ResponseHeaderTimeout: 2000 * time.Millisecond,
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{Transport: tr}
	return measureStreamBandwidthTargetsContext(ctx, client, defaultBandwidthTargets)
}

func measureStreamBandwidthTargets(client *http.Client, targets []string) int64 {
	return measureStreamBandwidthTargetsContext(context.Background(), client, targets)
}
func measureStreamBandwidthTargetsContext(parent context.Context, client *http.Client, targets []string) int64 {
	const (
		warmupDuration   = 600 * time.Millisecond
		warmupMaxBytes   = int64(512 * 1024)       // fast nodes finish warm-up as soon as 512 KB arrives
		steadyDuration   = 2000 * time.Millisecond // steady-state sampling window after TCP slow-start
		steadyMaxBytes   = int64(12 * 1024 * 1024) // early-stop cap for very fast lines (saves time & quota)
		totalReqDeadline = 4500 * time.Millisecond
	)

	buf := make([]byte, 64*1024)

	for _, target := range targets {
		ctx, cancel := context.WithTimeout(parent, totalReqDeadline)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("User-Agent", "ElevenBox-SpeedTest/1.0")

		resp, err := client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			cancel()
			continue
		}

		dlStart := time.Now()
		var totalBytes int64
		warmedUp := false
		var steadyStart time.Time
		var steadyBytes int64

		for {
			n, rErr := resp.Body.Read(buf)
			if n > 0 {
				totalBytes += int64(n)
				if !warmedUp {
					if time.Since(dlStart) >= warmupDuration || totalBytes >= warmupMaxBytes {
						warmedUp = true
						steadyStart = time.Now()
					}
				} else {
					steadyBytes += int64(n)
				}
			}

			if rErr != nil {
				break
			}
			if warmedUp && (steadyBytes >= steadyMaxBytes || time.Since(steadyStart) >= steadyDuration) {
				break
			}
		}

		totalElapsed := time.Since(dlStart).Seconds()
		steadyElapsed := 0.0
		if warmedUp {
			steadyElapsed = time.Since(steadyStart).Seconds()
		}
		_ = resp.Body.Close()
		cancel()

		// Prefer steady-state throughput (post TCP slow-start) whenever we have sufficient data.
		if warmedUp && steadyBytes >= 32*1024 && steadyElapsed > 0.005 {
			return int64(float64(steadyBytes) / steadyElapsed)
		}
		// Fallback for slower nodes that didn't reach the warm-up threshold before deadline.
		if totalBytes >= 8*1024 && totalElapsed > 0.005 {
			return int64(float64(totalBytes) / totalElapsed)
		}
	}
	return -1
}
