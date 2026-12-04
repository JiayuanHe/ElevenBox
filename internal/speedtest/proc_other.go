//go:build !windows

package speedtest

import "os/exec"

func hideProbeWindow(_ *exec.Cmd) {}
