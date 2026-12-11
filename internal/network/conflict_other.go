//go:build !windows && !darwin

package network

func DetectConflictingProxy(_ string) string {
	return ""
}
