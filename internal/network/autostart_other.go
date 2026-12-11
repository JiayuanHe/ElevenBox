//go:build !windows && !darwin

package network

func SetAutoStart(_ bool) error {
	return nil
}
