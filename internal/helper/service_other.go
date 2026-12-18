//go:build !windows && !darwin

package helper

import (
	"errors"
	"os/exec"
)

func helperTokenPath() string {
	return ""
}

func helperAddrPath() string {
	return ""
}

func isHelperInstalled() bool {
	return false
}

func configureHelperCmd(_ *exec.Cmd) {}

func cleanupOrphanedCore(_ string) {}

func RunService() error {
	return errors.New("helper service is unsupported on this platform")
}

func InstallLocal() error {
	return errors.New("helper service is unsupported on this platform")
}

func UninstallLocal() error {
	return errors.New("helper service is unsupported on this platform")
}

func InstallElevated() error {
	return errors.New("helper service is unsupported on this platform")
}

func UninstallElevated() error {
	return errors.New("helper service is unsupported on this platform")
}
