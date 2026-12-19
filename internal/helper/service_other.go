//go:build !windows && !darwin

package helper

import (
	"context"
	"errors"
	"net"
	"os/exec"
)

func helperTokenPath() string {
	return ""
}

func helperBaseDir() string {
	return ""
}

func isHelperInstalled() bool {
	return false
}

func configureHelperCmd(_ *exec.Cmd) {}

func trustedCore() (string, error)                         { return "", errors.New("unsupported") }
func dialHelper(context.Context, string) (net.Conn, error) { return nil, errors.New("unsupported") }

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
