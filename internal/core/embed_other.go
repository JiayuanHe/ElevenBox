//go:build !(windows && amd64)

package core

func ensureEmbeddedCore(_ string) (string, bool) {
	return "", false
}
