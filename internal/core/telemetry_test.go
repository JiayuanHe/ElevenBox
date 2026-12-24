package core

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSingleTelemetryReaderAndLastGood(t *testing.T) {
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "Bearer test" {
			t.Error("lost API secret")
		}
		switch reads.Add(1) {
		case 1:
			fmt.Fprint(w, `{"uploadTotal":21,"downloadTotal":42,"connections":[{"id":"a","rule":"token=PRIVATE","metadata":{"host":"example.test","processPath":"C:\\Users\\PRIVATE\\browser.exe"}}]}`)
		case 2:
			fmt.Fprint(w, `not json`)
		case 3:
			http.Error(w, "PRIVATE", 500)
		case 4:
			fmt.Fprint(w, `{"uploadTotal":26,"downloadTotal":49,"connections":[]}`)
		}
	}))
	defer server.Close()
	r := &Runner{running: true, clashAPIPort: server.Listener.Addr().(*net.TCPAddr).Port, clashAPISecret: "test", lastSampleAt: time.Now()}
	s, u, d := r.Sample()
	if u != 21 || d != 42 || s.LastOK == "" || s.Error != "" || len(s.Connections) != 1 {
		t.Fatal(s, u, d)
	}
	for i := 0; i < 3; i++ {
		rows := r.Connections()
		if len(rows) != 1 || rows[0].Host != "example.test" || reads.Load() != 1 {
			t.Fatal("reader changed snapshot")
		}
		rows[0].Host = "mutated"
	}
	for i := 0; i < 2; i++ {
		bad, up, down := r.Sample()
		if up != 0 || down != 0 || bad.Error == "" || bad.LastOK != s.LastOK || bad.DownTotal != 42 {
			t.Fatal(bad)
		}
	}
	good, u, d := r.Sample()
	if u != 5 || d != 7 || good.Error != "" || len(r.Connections()) != 0 || len(r.Failed().Items) != 0 {
		t.Fatal(good, u, d)
	}
}
func TestLogBoundedAndPrivate(t *testing.T) {
	r := &Runner{running: true}
	r.AddLog("error", "core", "exchange failed for example.test. IN AAAA: i/o timeout")
	r.AddLog("info", "core", "dns: exchanged example.test. 60 IN A 192.0.2.1")
	r.AddLog("error", "app", "dial tcp other.test:80: connection refused")
	r.AddLog("error", "core", "dial tcp private.test:80: error X-Token: PRIVATE")
	r.AddLog("warn", "core", "rejected https://sub.test/token?key=PRIVATE")
	result := r.DNS()
	if len(result.Items) != 2 || !result.Available || !result.LimitedCoverage || result.Items[0].Answers[0] != "192.0.2.1" || result.Items[1].Qtype != "AAAA" || len(r.Failed().Items) != 1 {
		t.Fatal(result, r.Failed())
	}
	for i := 0; i < 210; i++ {
		r.AddLog("error", "core", fmt.Sprintf("dial tcp example%d.test:443: connection refused", i))
		r.AddLog("info", "core", fmt.Sprintf("dns: exchanged example%d.test. 60 IN A 192.0.2.1", i))
	}
	if len(r.Failed().Items) != 200 || r.Failed().Items[0].Host != "example209.test" || len(r.DNS().Items) != 200 {
		t.Fatal("ring ordering")
	}
	out, _ := json.Marshal([]any{r.Failed(), r.DNS(), r.GetLogs()})
	if strings.Contains(string(out), "PRIVATE") {
		t.Fatal("credentials in diagnostics")
	}
	r.ClearDiagnostics(true)
	r.ClearDiagnostics(false)
	if len(r.DNS().Items)+len(r.Failed().Items) != 0 {
		t.Fatal("clear failed")
	}
}

func TestFlowDeltasOnlyConsumeSharedSample(t *testing.T) {
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := reads.Add(1)
		fmt.Fprintf(w, `{"uploadTotal":%d,"downloadTotal":%d,"connections":[{"id":"a","upload":%d,"chains":["node-x","proxy"],"metadata":{"host":"Host.test"}},{"id":"b","download":%d,"chains":["direct"],"metadata":{"destinationIP":"192.0.2.1"}}]}`, 10*n, 20*n, 8*n, 15*n)
	}))
	defer server.Close()
	r := &Runner{running: true, clashAPIPort: server.Listener.Addr().(*net.TCPAddr).Port}
	for i := 0; i < 2; i++ {
		snapshot, up, down := r.Sample()
		r.Connections()
		r.Snapshot()
		if up != 10 || down != 20 || len(snapshot.Deltas) != 2 || snapshot.Deltas[0].Node != "x" || snapshot.Deltas[0].Domain != "host.test" || snapshot.Deltas[0].Upload != 8 || snapshot.Deltas[1].Route != "direct" || snapshot.Deltas[1].Download != 15 {
			t.Fatal(snapshot)
		}
	}
	if reads.Load() != 2 {
		t.Fatal("duplicate sample")
	}
}

func TestProcessPathParsing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"uploadTotal":10,"downloadTotal":20,"connections":[
			{"id":"c1","metadata":{"host":"a.test","processPath":"C:\\Program Files (x86)\\Foo\\foo.exe"}},
			{"id":"c2","metadata":{"host":"b.test","processPath":"C:\\Program Files (x86)\\Foo\\bar.exe (Administrator)"}},
			{"id":"c3","metadata":{"host":"c.test","processPath":"C:\\Users\\Alice\\chrome.exe (alice)"}},
			{"id":"c4","metadata":{"host":"d.test","processPath":"/Applications/My (App).app/Contents/MacOS/myapp (bob)"}}
		]}`)
	}))
	defer server.Close()
	r := &Runner{running: true, clashAPIPort: server.Listener.Addr().(*net.TCPAddr).Port, lastSampleAt: time.Now()}
	snap, _, _ := r.Sample()
	if len(snap.Connections) != 4 {
		t.Fatalf("expected 4 connections, got %d", len(snap.Connections))
	}
	want := []string{"foo.exe", "bar.exe", "chrome.exe", "myapp"}
	for i, w := range want {
		if got := snap.Connections[i].ProcessName; got != w {
			t.Fatalf("conn %d: expected ProcessName %q, got %q", i, w, got)
		}
	}
}
