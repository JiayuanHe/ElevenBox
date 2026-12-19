//go:build windows && amd64

package core

import (
	"bytes"
	"compress/gzip"
	"elevenbox/internal/core/embedded"
	"io"
	"os"
	"path/filepath"
	"sync"
)

var embeddedSingBoxGZ = embedded.WindowsCore

const embeddedCoreFileName = "sing-box-1.11.4.exe"

var extractMu sync.Mutex

// ensureEmbeddedCore extracts the bundled sing-box binary once into baseDir/core and returns its path.
func ensureEmbeddedCore(baseDir string) (string, bool) {
	if len(embeddedSingBoxGZ) == 0 {
		return "", false
	}

	extractMu.Lock()
	defer extractMu.Unlock()

	coreDir := filepath.Join(baseDir, "core")
	targetPath := filepath.Join(coreDir, embeddedCoreFileName)

	// Reuse already extracted binary if non-empty (> 10MB sanity check)
	if info, err := os.Stat(targetPath); err == nil && !info.IsDir() && info.Size() > 10*1024*1024 {
		return targetPath, true
	}

	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		return "", false
	}

	gz, err := gzip.NewReader(bytes.NewReader(embeddedSingBoxGZ))
	if err != nil {
		return "", false
	}
	defer gz.Close()

	tmpPath := targetPath + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", false
	}
	if _, err := io.Copy(f, gz); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return "", false
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", false
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		// In case another process raced and created targetPath
		if info, stErr := os.Stat(targetPath); stErr == nil && info.Size() > 10*1024*1024 {
			_ = os.Remove(tmpPath)
			return targetPath, true
		}
		_ = os.Remove(tmpPath)
		return "", false
	}

	return targetPath, true
}
