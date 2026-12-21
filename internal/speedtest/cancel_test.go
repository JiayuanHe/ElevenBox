package speedtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCancelMeasurements(t *testing.T) {
	for _, speed := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() }))
		done := make(chan struct{})
		go func() {
			defer close(done)
			if speed {
				measureStreamBandwidthTargetsContext(ctx, srv.Client(), []string{srv.URL})
			} else {
				probeHTTPLatencyTargetsContext(ctx, srv.Client(), []string{srv.URL})
			}
		}()
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			cancel()
			t.Fatal("request never started")
		}
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("request still running")
		}
		srv.Close()
	}
}
func TestCancelStopsQueue(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	count := 0
	parallel(ctx, 100, 1, func(int) { count++; cancel() })
	if count != 1 {
		t.Fatal(count)
	}
}
