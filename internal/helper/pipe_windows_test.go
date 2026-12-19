package helper

import (
	"context"
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestLocalNamedPipe(t *testing.T) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sid := u.User.Sid.String()
	token := t.TempDir()
	ln, err := winio.ListenPipe(pipeName(token), &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;" + sid + ")"})
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: NewServer(token).Handler()}
	go srv.Serve(ln)
	defer srv.Close()
	client := NewClientWithEndpoint("http://localhost", token)
	client.overrideClient = &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return dialHelper(ctx, token) }}}
	if _, err = client.Ping(); err != nil {
		t.Fatal(err)
	}
	if _, err = windows.SecurityDescriptorFromString(dirSDDL(sid)); err != nil {
		t.Fatal(err)
	}
}
