package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"elevenbox/internal/helper"
)

func TestCleanupOrphansStopsHelperDespiteProtocolMismatch(t *testing.T) {
	var stopCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(helper.TokenHeader) != "token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/ping":
			_ = json.NewEncoder(w).Encode(helper.PingResponse{OK: true, Version: helper.ProtocolVersion - 1})
		case "/v1/stop":
			stopCalls.Add(1)
			_ = json.NewEncoder(w).Encode(helper.StopResponse{OK: true})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runner := NewRunner(t.TempDir())
	runner.SetHelperClient(helper.NewClientWithEndpoint(srv.URL, "token"))
	runner.CleanupOrphans("")
	if stopCalls.Load() != 1 {
		t.Fatalf("CleanupOrphans stop calls = %d, want 1 even when protocol mismatches", stopCalls.Load())
	}
}
