//go:build !windows && !darwin

package network

import (
	"errors"
	"os"
)

func IsAdmin() bool {
	return os.Geteuid() == 0
}

func RelaunchAsAdmin() error {
	return errors.New("请使用 sudo 或管理员权限重新运行 ElevenBox")
}
