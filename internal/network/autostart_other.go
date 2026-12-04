//go:build !windows

package network

func SetAutoStart(_ bool) error {
	return nil
}
