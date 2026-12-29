package core

import (
	"path/filepath"
	"strings"
)

func matchHelperTunStdin(args string) bool {
	args = strings.TrimSpace(args)
	if args == "" {
		return false
	}
	sep := " run -c "
	coreEnd := strings.LastIndex(args, sep)
	if coreEnd <= 0 {
		return false
	}
	coreArg := strings.TrimSpace(args[:coreEnd])
	configArg := strings.TrimSpace(args[coreEnd+len(sep):])
	if configArg != "stdin" {
		return false
	}
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(coreArg, "\\", "/")))
	return base == "elevenbox-tun" || base == "elevenbox-tun.exe"
}

func matchOwnRuntimeCore(args, expectedCore, expectedConfig string, normalize func(string) string) bool {
	args = strings.TrimSpace(args)
	if args == "" || expectedCore == "" || expectedConfig == "" {
		return false
	}
	if normalize == nil {
		normalize = func(path string) string { return path }
	}
	sep := " run -c "
	coreEnd := strings.LastIndex(args, sep)
	if coreEnd <= 0 {
		return false
	}
	coreArg := normalize(strings.TrimSpace(args[:coreEnd]))
	configArg := normalize(strings.TrimSpace(args[coreEnd+len(sep):]))
	return coreArg == expectedCore && configArg == expectedConfig
}
