//go:build !windows

package core

import "os/exec"

func configureCommandWindow(_ *exec.Cmd) {}
