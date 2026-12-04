//go:build !windows

package network

func DetectConflictingProxy(_ string) string {
	return ""
}
