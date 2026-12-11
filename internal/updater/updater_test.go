package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.1.0", "v0.1.0", 0},
		{"0.1.0", "v0.1.0", 0},
		{"v0.1.0", "v0.1.1", -1},
		{"v0.1.0", "v0.2.0", -1},
		{"v0.9.9", "v1.0.0", -1},
		{"v0.2.0", "v0.1.9", 1},
		{"v0.2.0-beta.1", "v0.2.0", -1},
		{"v0.2.0", "v0.2.0-rc.1", 1},
		{"v0.1.0-dev", "v0.1.0", -1},
		{"v1.2.10", "v1.2.2", 1},
	}

	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestSelectReleaseAssets(t *testing.T) {
	assets := []githubAsset{
		{Name: "ElevenBox-Windows-x64-Portable.zip", Size: 20_000_000, BrowserDownloadURL: "https://example.com/portable.zip"},
		{Name: "ElevenBox.exe", Size: 22_000_000, BrowserDownloadURL: "https://example.com/ElevenBox.exe"},
		{Name: "SHA256SUMS.txt", Size: 160, BrowserDownloadURL: "https://example.com/SHA256SUMS.txt"},
	}

	primary, checksum := selectReleaseAssets(assets, "windows", "amd64")
	if primary == nil || primary.Name != "ElevenBox.exe" {
		t.Fatalf("expected ElevenBox.exe as primary asset, got %+v", primary)
	}
	if checksum == nil || checksum.Name != "SHA256SUMS.txt" {
		t.Fatalf("expected SHA256SUMS.txt as checksum asset, got %+v", checksum)
	}

	// Fallback to portable zip when .exe is absent
	zipOnly := []githubAsset{assets[0]}
	primary, checksum = selectReleaseAssets(zipOnly, "windows", "amd64")
	if primary == nil || primary.Name != "ElevenBox-Windows-x64-Portable.zip" {
		t.Fatalf("expected zip fallback, got %+v", primary)
	}
	if checksum != nil {
		t.Fatalf("expected nil checksum, got %+v", checksum)
	}

	macAssets := []githubAsset{
		{Name: "ElevenBox.exe", Size: 22_000_000},
		{Name: "ElevenBox-macOS-arm64.dmg", Size: 21_000_000},
		{Name: "ElevenBox-macOS-arm64.zip", Size: 20_500_000},
		{Name: "ElevenBox-macOS-amd64.dmg", Size: 21_500_000},
		{Name: "ElevenBox-macOS-amd64.zip", Size: 21_000_000},
		{Name: "SHA256SUMS.txt", Size: 300},
	}
	macArm, macChecksum := selectReleaseAssets(macAssets, "darwin", "arm64")
	if macArm == nil || macArm.Name != "ElevenBox-macOS-arm64.zip" {
		t.Fatalf("expected ElevenBox-macOS-arm64.zip for darwin/arm64, got %+v", macArm)
	}
	if macChecksum == nil || macChecksum.Name != "SHA256SUMS.txt" {
		t.Fatalf("expected SHA256SUMS.txt for darwin/arm64, got %+v", macChecksum)
	}
	macIntel, _ := selectReleaseAssets(macAssets, "darwin", "amd64")
	if macIntel == nil || macIntel.Name != "ElevenBox-macOS-amd64.zip" {
		t.Fatalf("expected ElevenBox-macOS-amd64.zip for darwin/amd64, got %+v", macIntel)
	}
}

func TestAppBundlePathAndMachOValidation(t *testing.T) {
	got := appBundlePath("/Applications/ElevenBox.app/Contents/MacOS/ElevenBox")
	want := filepath.FromSlash("/Applications/ElevenBox.app")
	if got != want {
		t.Fatalf("appBundlePath mismatch: got %q, want %q", got, want)
	}
	if got := appBundlePath("/usr/local/bin/elevenbox"); got != "" {
		t.Fatalf("expected empty bundle path for non-bundle binary, got %q", got)
	}

	tmpDir := t.TempDir()
	zipPath := filepath.Join(tmpDir, "mac.zip")
	extractDir := filepath.Join(tmpDir, "extract")

	fakeMachO := make([]byte, minExecutableSizeBytes+1024)
	fakeMachO[0], fakeMachO[1], fakeMachO[2], fakeMachO[3] = 0xCF, 0xFA, 0xED, 0xFE

	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w, err := zw.Create("ElevenBox.app/Contents/MacOS/ElevenBox")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(fakeMachO); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zf.Close(); err != nil {
		t.Fatal(err)
	}

	appDir, err := extractAppBundleFromZip(zipPath, extractDir)
	if err != nil {
		t.Fatalf("extractAppBundleFromZip failed: %v", err)
	}
	binPath := filepath.Join(appDir, "Contents", "MacOS", "ElevenBox")
	if err := validateStagedExecutable(binPath, "darwin"); err != nil {
		t.Fatalf("expected Mach-O validation to pass, got: %v", err)
	}
}

func TestParseChecksumForFile(t *testing.T) {
	hash1 := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hash2 := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	content := hash1 + "  ElevenBox.exe\n" + hash2 + "  ElevenBox-Windows-x64-Portable.zip\n"

	if got := parseChecksumForFile(content, "ElevenBox.exe"); got != hash1 {
		t.Fatalf("expected %s, got %q", hash1, got)
	}
	if got := parseChecksumForFile(content, "ElevenBox-Windows-x64-Portable.zip"); got != hash2 {
		t.Fatalf("expected %s, got %q", hash2, got)
	}
	if got := parseChecksumForFile(hash1+"\n", "ElevenBox.exe"); got != hash1 {
		t.Fatalf("expected single raw hash %s, got %q", hash1, got)
	}
}

func TestCheckForUpdateAndDownloadStage(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows release asset end-to-end test runs on Windows")
	}
	// Build a valid fake Windows PE binary (> 1MB with "MZ" header)
	fakeExe := make([]byte, minExecutableSizeBytes+4096)
	fakeExe[0] = 'M'
	fakeExe[1] = 'Z'
	sum := sha256.Sum256(fakeExe)
	expectedHash := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/JiayuanHe/ElevenBox/releases/latest":
			rel := githubRelease{
				TagName:     "v0.2.0",
				Name:        "ElevenBox v0.2.0",
				Body:        "### 新特性\n- 支持 GitHub 在线更新",
				HTMLURL:     "https://github.com/JiayuanHe/ElevenBox/releases/tag/v0.2.0",
				PublishedAt: "2026-12-07T00:00:00Z",
				Assets: []githubAsset{
					{
						Name:               "ElevenBox.exe",
						Size:               int64(len(fakeExe)),
						BrowserDownloadURL: srv.URL + "/download/ElevenBox.exe",
					},
					{
						Name:               "SHA256SUMS.txt",
						Size:               100,
						BrowserDownloadURL: srv.URL + "/download/SHA256SUMS.txt",
					},
				},
			}
			_ = json.NewEncoder(w).Encode(rel)
		case "/download/ElevenBox.exe":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(fakeExe)
		case "/download/SHA256SUMS.txt":
			_, _ = w.Write([]byte(expectedHash + "  ElevenBox.exe\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	oldBase := apiBaseURL
	oldVer := CurrentVersion
	apiBaseURL = srv.URL
	CurrentVersion = "v0.1.0"
	defer func() {
		apiBaseURL = oldBase
		CurrentVersion = oldVer
	}()

	info, err := CheckForUpdate(context.Background(), 0)
	if err != nil {
		t.Fatalf("CheckForUpdate failed: %v", err)
	}
	if !info.HasUpdate || info.LatestVersion != "v0.2.0" {
		t.Fatalf("unexpected update info: %+v", info)
	}
	if info.SHA256 != expectedHash {
		t.Fatalf("expected SHA256 %s, got %s", expectedHash, info.SHA256)
	}

	// Stage & atomically swap in a temp directory
	tmpDir := t.TempDir()
	currentExe := filepath.Join(tmpDir, "ElevenBox.exe")
	if err := os.WriteFile(currentExe, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	staged, err := DownloadAndStage(context.Background(), currentExe, info, 0, nil)
	if err != nil {
		t.Fatalf("DownloadAndStage failed: %v", err)
	}
	if err := ApplyStagedBinary(currentExe, staged); err != nil {
		t.Fatalf("ApplyStagedBinary failed: %v", err)
	}

	gotBytes, err := os.ReadFile(currentExe)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotBytes, fakeExe) {
		t.Fatalf("swapped executable content mismatch")
	}
	if _, err := os.Stat(currentExe + ".old"); err != nil {
		t.Fatalf("expected backup .old file to exist: %v", err)
	}
}

func TestExtractExeFromZip(t *testing.T) {
	tmpDir := t.TempDir()
	zipPath := filepath.Join(tmpDir, "portable.zip")
	destPath := filepath.Join(tmpDir, "ElevenBox.exe.new")

	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w, err := zw.Create("ElevenBox.exe")
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("MZ-test-binary")
	if _, err := w.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zf.Close(); err != nil {
		t.Fatal(err)
	}

	if err := extractExeFromZip(zipPath, destPath); err != nil {
		t.Fatalf("extractExeFromZip failed: %v", err)
	}
	got, err := os.ReadFile(destPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("extracted payload mismatch: got %q", string(got))
	}
}
