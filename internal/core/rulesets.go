package core

import (
	_ "embed"
	"os"
	"path/filepath"
	"sync"
)

//go:embed embedded/geosite-cn.srs
var embeddedGeositeCN []byte

//go:embed embedded/geoip-cn.srs
var embeddedGeoipCN []byte

var ruleSetMu sync.Mutex

// EnsureRuleSets extracts the bundled official geosite-cn.srs and geoip-cn.srs
// into baseDir/rulesets so offline CN bypass works out of the box with zero downloads.
func EnsureRuleSets(baseDir string) (geositePath string, geoipPath string) {
	ruleSetMu.Lock()
	defer ruleSetMu.Unlock()

	dir := filepath.Join(baseDir, "rulesets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", ""
	}

	geositePath = writeRuleSetIfNeeded(filepath.Join(dir, "geosite-cn.srs"), embeddedGeositeCN)
	geoipPath = writeRuleSetIfNeeded(filepath.Join(dir, "geoip-cn.srs"), embeddedGeoipCN)
	return geositePath, geoipPath
}

func writeRuleSetIfNeeded(path string, content []byte) string {
	if len(content) == 0 {
		return ""
	}
	if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Size() == int64(len(content)) {
		return path
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, content, 0o644); err != nil {
		return ""
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		if info, stErr := os.Stat(path); stErr == nil && info.Size() == int64(len(content)) {
			return path
		}
		return ""
	}
	return path
}
