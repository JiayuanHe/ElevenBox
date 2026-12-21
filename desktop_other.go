//go:build !windows

package main

// Other platforms use WebView visibility. No global keyboard interception.
func newDesktopDriver(*App) hotkeyDriver { return nil }
