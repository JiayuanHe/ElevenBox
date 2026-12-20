//go:build !windows && !darwin

package network

import "context"

func detectProxies(string) ([]proxyProcess, string)                     { return nil, "" }
func askConflict(context.Context, string, bool) (conflictChoice, error) { return cancelTUN, nil }
func stopVerified(proxyProcess) error                                   { return ErrTUNCancelled }
