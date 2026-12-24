package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"elevenbox/internal/model"
)

func TestPortFreeAfterRetries(t *testing.T) {
	calls := 0
	if !portFreeAfterRetries(7890, func(port int) bool {
		calls++
		return calls == 4
	}, 3, time.Millisecond) {
		t.Fatal("expected port to become free on the third retry")
	}
	if calls != 4 {
		t.Fatalf("expected 1 probe plus 3 retries, got %d probes", calls)
	}

	calls = 0
	if portFreeAfterRetries(7890, func(int) bool {
		calls++
		return false
	}, 3, 0) {
		t.Fatal("expected port to remain occupied")
	}
	if calls != 4 {
		t.Fatalf("expected 1 probe plus 3 retries when still occupied, got %d probes", calls)
	}

	calls = 0
	if !portFreeAfterRetries(7890, func(int) bool {
		calls++
		return true
	}, 3, time.Hour) {
		t.Fatal("expected an initially free port to succeed")
	}
	if calls != 1 {
		t.Fatalf("expected no retries when the first probe succeeds, got %d probes", calls)
	}
}

func TestFindNearbyFreePortSkipsListAndFallback(t *testing.T) {
	got := findNearbyFreePortWith(7890, []int{7891, 7892}, func(port int) bool {
		return port == 7893
	}, func() (int, error) {
		return 0, errors.New("fallback should not be reached")
	})
	if got != 7893 {
		t.Fatalf("expected to skip all skipped ports and pick 7893, got %d", got)
	}

	fallbackCalls := 0
	got = findNearbyFreePortWith(7890, []int{44555}, func(int) bool {
		return false
	}, func() (int, error) {
		fallbackCalls++
		if fallbackCalls == 1 {
			return 44555, nil
		}
		return 44556, nil
	})
	if got != 44556 {
		t.Fatalf("expected fallback to avoid skipped port 44555 and pick 44556, got %d", got)
	}
	if fallbackCalls != 2 {
		t.Fatalf("expected fallback to be retried once, got %d calls", fallbackCalls)
	}

	got = findNearbyFreePortWith(7890, []int{44555}, func(int) bool {
		return false
	}, func() (int, error) {
		return 44555, nil
	})
	if got != 0 {
		t.Fatalf("expected no port when fallback only returns skipped ports, got %d", got)
	}
}

func TestRuntimeWarningsPortConflictMessage(t *testing.T) {
	warnings := runtimeWarnings(true, 7891, 7890, "", "", "")
	var conflict *model.ConfigWarning
	for i := range warnings {
		if warnings[i].Code == "PORT_CONFLICT" {
			conflict = &warnings[i]
		}
	}
	if conflict == nil {
		t.Fatal("expected PORT_CONFLICT warning when active port differs from configured port")
	}
	wantDetail := "原端口 7890 暂被占用，已临时切换至 7891（不影响正常使用）"
	if conflict.Detail != wantDetail {
		t.Fatalf("unexpected PORT_CONFLICT detail: got %q, want %q", conflict.Detail, wantDetail)
	}
	if conflict.Level != "warn" || conflict.Action != "open_logs" || !strings.Contains(conflict.Title, "端口") {
		t.Fatalf("unexpected PORT_CONFLICT metadata: %+v", *conflict)
	}
	if got := runtimeWarnings(true, 7890, 7890, "", "", ""); len(got) != 0 {
		t.Fatalf("expected no warning when ports match, got %+v", got)
	}
}
