package core

import (
	"bytes"
	"elevenbox/internal/config"
	"elevenbox/internal/model"
	"elevenbox/internal/storage"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"testing"
	"time"
)

// Exercise the actual shipped API with isolated loopback listeners and no OS proxy/TUN changes.
func TestBundledHotSwitch(t *testing.T) {
	dir := t.TempDir()
	bin, ok := ensureEmbeddedCore(dir)
	if !ok {
		t.Fatal("missing bundled core")
	}
	for _, initial := range []model.RoutingMode{"global", "direct", "rule"} {
		t.Run(string(initial), func(t *testing.T) {
			st := storage.DefaultState()
			st.Routing.Mode = initial
			st.Routing.RuleFinalAction = "direct"
			st.Settings.TunEnabled = false
			st.Nodes = []model.Node{{ID: "a", Protocol: "trojan", Server: "127.0.0.1", Port: 30001, Password: "test"}, {ID: "b", Protocol: "trojan", Server: "127.0.0.1", Port: 30002, Password: "test"}}
			var listeners []net.Listener
			for _, port := range []*int{&st.Settings.MixedPort, &st.Settings.ClashAPIPort} {
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				listeners = append(listeners, ln)
				*port = ln.Addr().(*net.TCPAddr).Port
			}
			for _, ln := range listeners {
				ln.Close()
			}
			const secret = "test-secret"
			raw, err := config.CompileSingBoxWithOptions(st, st.Nodes[0], config.CompileOptions{ClashAPISecret: secret})
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(bin, "run", "-c", "stdin")
			cmd.Dir = dir
			configureCommandWindow(cmd)
			cmd.Stdin = bytes.NewReader(raw)
			var output bytes.Buffer
			cmd.Stdout = &output
			cmd.Stderr = &output
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				cmd.Process.Kill()
				cmd.Wait()
				if t.Failed() {
					t.Log(output.String())
				}
			}()
			r := &Runner{running: true, clashAPIPort: st.Settings.ClashAPIPort, clashAPISecret: secret}
			deadline := time.Now().Add(6 * time.Second)
			var cfg struct{ Mode string }
			for {
				err = r.readClash("/configs", &cfg)
				if err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal(err)
				}
				time.Sleep(50 * time.Millisecond)
			}
			if cfg.Mode != string(initial) {
				t.Fatalf("started in %s", cfg.Mode)
			}
			res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/connections", st.Settings.ClashAPIPort))
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != 401 {
				t.Fatalf("unauthenticated status %d", res.StatusCode)
			}
			if err = r.SwitchProxy("proxy", "node-b"); err != nil {
				t.Fatal(err)
			}
			for _, mode := range []string{"rule", "global", "direct", "rule"} {
				if err = r.SwitchMode(mode); err != nil {
					t.Fatal(mode, err)
				}
			}
			if err = r.SwitchMode("missing"); err == nil {
				t.Fatal("accepted ignored mode change")
			}
		})
	}
}

func TestBundledServiceRouteHotSwitch(t *testing.T) {
	dir := t.TempDir()
	bin, ok := ensureEmbeddedCore(dir)
	if !ok {
		t.Fatal("missing bundled core")
	}
	st := storage.DefaultState()
	st.Settings.TunEnabled = false
	st.Nodes = []model.Node{
		{ID: "a", Protocol: "trojan", Server: "127.0.0.1", Port: 30001, Password: "test"},
		{ID: "b", Protocol: "trojan", Server: "127.0.0.1", Port: 30002, Password: "test"},
	}
	st.Routing.ServiceRoutes = []model.ServiceRouteRule{
		{ServiceID: "chatgpt", NodeID: "a", NodeName: "A", Enabled: true},
	}
	for _, port := range []*int{&st.Settings.MixedPort, &st.Settings.ClashAPIPort} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		*port = ln.Addr().(*net.TCPAddr).Port
		ln.Close()
	}
	const secret = "test-secret"
	raw, err := config.CompileSingBoxWithOptions(st, st.Nodes[0], config.CompileOptions{ClashAPISecret: secret})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"tag": "scene-chatgpt"`)) {
		t.Fatal("compiled config missing scene-chatgpt")
	}
	cmd := exec.Command(bin, "run", "-c", "stdin")
	cmd.Dir = dir
	configureCommandWindow(cmd)
	cmd.Stdin = bytes.NewReader(raw)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
		if t.Failed() {
			t.Log(output.String())
		}
	}()
	r := &Runner{running: true, clashAPIPort: st.Settings.ClashAPIPort, clashAPISecret: secret}
	deadline := time.Now().Add(6 * time.Second)
	var cfg struct{ Mode string }
	for {
		err = r.readClash("/configs", &cfg)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err = r.SwitchProxy("scene-chatgpt", "node-b"); err != nil {
		t.Fatal(err)
	}
	if err = r.SwitchProxy("scene-chatgpt", "proxy"); err != nil {
		t.Fatal(err)
	}
}
