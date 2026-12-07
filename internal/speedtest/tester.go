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

// TestLatencyFast starts ONE sing-box process for all nodes and concurrently measures real proxy
// HTTP 204 keep-alive RTT across every node in ~1-2 seconds.
func TestLatencyFast(corePath string, tempDir string, nodes []model.Node) []model.Node {
	if len(nodes) == 0 {
		return []model.Node{}
	}
	if !coreExists(corePath) {
		return TestAll(nodes)
	}

	results := make([]model.Node, len(nodes))
	copy(results, nodes)

	ports, cleanup, err := startBatchCore(corePath, tempDir, results)
	if err != nil {
		return TestAll(nodes)
	}
	defer cleanup()

	measureLatenciesConcurrent(results, ports)
	return results
}

// TestAllWithSpeed starts ONE sing-box process for all nodes:
// 1) concurrently measures real proxy RTT (~1-2s for all nodes),
// 2) measures steady-state download bandwidth (skipping TCP slow-start warm-up) for reachable nodes.
func TestAllWithSpeed(corePath string, tempDir string, nodes []model.Node) []model.Node {
	if len(nodes) == 0 {
		return []model.Node{}
	}
	if !coreExists(corePath) {
		return TestAll(nodes)
	}

	results := make([]model.Node, len(nodes))
	copy(results, nodes)

	ports, cleanup, err := startBatchCore(corePath, tempDir, results)
	if err != nil {
		return TestAll(nodes)
	}
	defer cleanup()

	// Step 1: fast concurrent URL latency check
	measureLatenciesConcurrent(results, ports)

	// Step 2: collect reachable nodes for steady-state bandwidth measurement
	reachableIdx := make([]int, 0, len(results))
	for i := range results {
		if results[i].LatencyMs <= 0 {
			results[i].SpeedBps = -1
			continue
		}
		reachableIdx = append(reachableIdx, i)
	}

	// Use single worker for small sets (<= 4 nodes) for zero broadband contention;
	// use 2 workers for larger groups to cut total wait time in half.
	workers := 1
	if len(reachableIdx) > 4 {
		workers = 2
	}

	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, idx := range reachableIdx {
		port := ports[results[idx].ID]
		if port <= 0 {
			results[idx].SpeedBps = -1
			continue
		}
		wg.Add(1)
		go func(i int, p int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i].SpeedBps = measureStreamBandwidth(p)
		}(idx, port)
	}
	wg.Wait()

	return results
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

func startBatchCore(corePath string, tempDir string, nodes []model.Node) (map[string]int, func(), error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		ports, cleanup, err := startBatchCoreOnce(corePath, tempDir, nodes)
		if err == nil {
			return ports, cleanup, nil
		}
		lastErr = err
		time.Sleep(150 * time.Millisecond)
	}
	return nil, nil, lastErr
}

func startBatchCoreOnce(corePath string, tempDir string, nodes []model.Node) (map[string]int, func(), error) {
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

	cmd := exec.Command(corePath, "run", "-c", cfgFile)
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
		c, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", lastPort), 120*time.Millisecond)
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

func measureLatenciesConcurrent(nodes []model.Node, ports map[string]int) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)

	for i := range nodes {
		port := ports[nodes[i].ID]
		if port <= 0 {
			nodes[i].LatencyMs = -1
			continue
		}
		wg.Add(1)
		go func(idx int, p int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			nodes[idx].LatencyMs = probeHTTPLatency(p)
		}(i, port)
	}
	wg.Wait()
}

func probeHTTPLatency(port int) int {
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
	return probeHTTPLatencyTargets(client, defaultLatencyProbes)
}

func probeHTTPLatencyTargets(client *http.Client, probes []string) int {
	doOnce := func(target string, timeout time.Duration) (int, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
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
func measureStreamBandwidth(port int) int64 {
	proxyURL, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	tr := &http.Transport{
		Proxy:                 http.ProxyURL(proxyURL),
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   2000 * time.Millisecond,
		ResponseHeaderTimeout: 2000 * time.Millisecond,
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{Transport: tr}
	return measureStreamBandwidthTargets(client, defaultBandwidthTargets)
}

func measureStreamBandwidthTargets(client *http.Client, targets []string) int64 {
	const (
		warmupDuration   = 600 * time.Millisecond
		warmupMaxBytes   = int64(512 * 1024)       // fast nodes finish warm-up as soon as 512 KB arrives
		steadyDuration   = 2000 * time.Millisecond // steady-state sampling window after TCP slow-start
		steadyMaxBytes   = int64(12 * 1024 * 1024) // early-stop cap for very fast lines (saves time & quota)
		totalReqDeadline = 4500 * time.Millisecond
	)

	buf := make([]byte, 64*1024)

	for _, target := range targets {
		ctx, cancel := context.WithTimeout(context.Background(), totalReqDeadline)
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
