//go:build !darwin

package helper

// CoreSHA256 is empty on non-macOS builds. Ping compatibility skips hash checks
// unless both sides publish a non-empty digest.
var CoreSHA256 string
