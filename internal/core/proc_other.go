//go:build !windows && !darwin

package core

import "os/exec"

func configureCommandWindow(_ *exec.Cmd) {}

func cleanupStaleOwnCore(_, _ string) {}
