package network

import (
	"golang.org/x/sys/unix"
	"os"
	"testing"
)

func TestRejectReusedPID(t *testing.T) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	p := processInfo(*k)
	if p.pid != os.Getpid() || p.started <= 0 {
		t.Fatalf("invalid process identity: %+v", p)
	}
	p.started--
	if same, err := stillSame(p); err != nil || same {
		t.Fatalf("stale PID accepted: %v %v", same, err)
	}
}
