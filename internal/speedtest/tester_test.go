package speedtest

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestProbeHTTPLatencyTargetsTakesMinimumAfterWarmup(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		switch n {
		case 1:
			// Simulate slow initial TLS/proxy warm-up
			time.Sleep(120 * time.Millisecond)
		case 2:
			// Simulate one jitter spike
			time.Sleep(60 * time.Millisecond)
		default:
			// Clean steady RTT
			time.Sleep(15 * time.Millisecond)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	ms := probeHTTPLatencyTargets(srv.Client(), []string{srv.URL})
	if ms <= 0 || ms >= 90 {
		t.Fatalf("expected steady minimum latency (< 90ms) after warm-up, got %d ms", ms)
	}
	if atomic.LoadInt32(&calls) != 3 {
		t.Fatalf("expected 1 warm-up + 2 sample requests (3 total), got %d", calls)
	}
}

func TestMeasureStreamBandwidthTargetsSteadyStateAndFallback(t *testing.T) {
	chunk := make([]byte, 64*1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		// Stream ~4 MB paced gently so steady-state window clearly runs
		for i := 0; i < 64; i++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
			time.Sleep(5 * time.Millisecond)
		}
	}))
	defer srv.Close()

	bps := measureStreamBandwidthTargets(srv.Client(), []string{srv.URL + "/fail", srv.URL + "/fast"})
	if bps < 512*1024 {
		t.Fatalf("expected steady bandwidth >= 512 KB/s from fallback target, got %d B/s", bps)
	}
}
