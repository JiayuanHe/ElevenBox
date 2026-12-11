//go:build !windows && !darwin

package network

// ListRunningProcesses returns an empty slice on non-Windows platforms.
func ListRunningProcesses() []string {
	return []string{}
}
