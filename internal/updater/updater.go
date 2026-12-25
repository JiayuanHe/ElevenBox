package updater

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"elevenbox/internal/model"
)

// Build-time injectable version and repository coordinates.
// Override in CI via: -ldflags "-X elevenbox/internal/updater.CurrentVersion=v0.2.0"
var (
	CurrentVersion = "v0.5.10"
	RepoOwner      = "JiayuanHe"
	RepoName       = "ElevenBox"
	apiBaseURL     = "https://api.github.com"
)

const (
	minExecutableSizeBytes = 1024 * 1024 // 1 MB sanity threshold to avoid HTML error pages
	userAgentPrefix        = "ElevenBox/"
)

// ProgressCallback reports download/install progress updates.
type ProgressCallback func(status string, downloaded, total int64, message string)

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	HTMLURL     string        `json:"html_url"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	PublishedAt string        `json:"published_at"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
	ContentType        string `json:"content_type"`
}

// RepoSlug returns "owner/repo".
func RepoSlug() string {
	return RepoOwner + "/" + RepoName
}

// ReleasesPageURL returns the GitHub releases page URL for manual fallback.
func ReleasesPageURL() string {
	return fmt.Sprintf("https://github.com/%s/%s/releases", RepoOwner, RepoName)
}

// NormalizeVersion strips leading 'v'/'V' and whitespace.
func NormalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return v
}

// CompareVersions compares two semantic versions (e.g. "v0.1.0" vs "v0.2.0").
// Returns -1 if a < b, 0 if a == b, 1 if a > b.
func CompareVersions(a, b string) int {
	aBase, aPre := splitVersion(NormalizeVersion(a))
	bBase, bPre := splitVersion(NormalizeVersion(b))

	maxLen := len(aBase)
	if len(bBase) > maxLen {
		maxLen = len(bBase)
	}
	for i := 0; i < maxLen; i++ {
		var ai, bi int
		if i < len(aBase) {
			ai = aBase[i]
		}
		if i < len(bBase) {
			bi = bBase[i]
		}
		if ai < bi {
			return -1
		}
		if ai > bi {
			return 1
		}
	}

	// Same numeric core: release version > prerelease version (SemVer 2.0)
	if aPre == "" && bPre == "" {
		return 0
	}
	if aPre == "" {
		return 1
	}
	if bPre == "" {
		return -1
	}
	if aPre < bPre {
		return -1
	}
	if aPre > bPre {
		return 1
	}
	return 0
}

func splitVersion(v string) ([]int, string) {
	// Strip build metadata (+...)
	if idx := strings.Index(v, "+"); idx >= 0 {
		v = v[:idx]
	}
	var pre string
	if idx := strings.Index(v, "-"); idx >= 0 {
		pre = v[idx+1:]
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			n = 0
		}
		nums = append(nums, n)
	}
	return nums, pre
}

// CheckForUpdate queries GitHub Releases API for the latest release.
// If proxyPort > 0, it tries the local ElevenBox proxy first and falls back to direct connection.
func CheckForUpdate(ctx context.Context, proxyPort int) (model.UpdateInfo, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", strings.TrimRight(apiBaseURL, "/"), RepoOwner, RepoName)

	body, err := httpGetBytesWithFallback(ctx, endpoint, proxyPort, 15*time.Second)
	if err != nil {
		return model.UpdateInfo{
			CurrentVersion: CurrentVersion,
			ReleaseURL:     ReleasesPageURL(),
			CheckedAt:      time.Now().Format(time.RFC3339),
		}, err
	}

	var rel githubRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return model.UpdateInfo{}, fmt.Errorf("解析 GitHub Release 响应失败: %w", err)
	}

	latest := strings.TrimSpace(rel.TagName)
	if latest == "" {
		return model.UpdateInfo{}, errors.New("GitHub Release 未包含有效版本号")
	}

	asset, checksumAsset := selectReleaseAssets(rel.Assets, runtime.GOOS, runtime.GOARCH)
	hasUpdate := CompareVersions(CurrentVersion, latest) < 0

	releaseURL := rel.HTMLURL
	if releaseURL == "" {
		releaseURL = ReleasesPageURL()
	}

	info := model.UpdateInfo{
		CurrentVersion: CurrentVersion,
		LatestVersion:  latest,
		HasUpdate:      hasUpdate,
		ReleaseName:    rel.Name,
		ReleaseNotes:   strings.TrimSpace(rel.Body),
		ReleaseURL:     releaseURL,
		PublishedAt:    rel.PublishedAt,
		CheckedAt:      time.Now().Format(time.RFC3339),
	}

	if asset != nil {
		info.AssetName = asset.Name
		info.DownloadURL = asset.BrowserDownloadURL
		info.AssetSize = asset.Size
	}

	// Best-effort fetch of expected SHA-256 hash if release includes a checksum file
	if checksumAsset != nil && asset != nil {
		if sumBytes, sumErr := httpGetBytesWithFallback(ctx, checksumAsset.BrowserDownloadURL, proxyPort, 10*time.Second); sumErr == nil {
			info.SHA256 = parseChecksumForFile(string(sumBytes), asset.Name)
		}
	}

	return info, nil
}

// selectReleaseAssets picks the best executable (or portable zip) asset and optional SHA256 checksum asset.
func selectReleaseAssets(assets []githubAsset, goos, goarch string) (primary *githubAsset, checksum *githubAsset) {
	var exeCandidate *githubAsset
	var zipCandidate *githubAsset

	for i := range assets {
		a := &assets[i]
		lower := strings.ToLower(a.Name)

		if lower == "sha256sums.txt" || lower == "checksums.txt" || strings.HasSuffix(lower, ".sha256") || strings.HasSuffix(lower, ".sha256sum") {
			if checksum == nil || strings.Contains(lower, "sha256sums") {
				checksum = a
			}
			continue
		}

		if goos == "windows" {
			if strings.HasSuffix(lower, ".exe") {
				// Prefer exact ElevenBox.exe or matching architecture
				if lower == "elevenbox.exe" {
					exeCandidate = a
				} else if exeCandidate == nil || (goarch == "amd64" && (strings.Contains(lower, "amd64") || strings.Contains(lower, "x64"))) {
					exeCandidate = a
				}
			} else if strings.HasSuffix(lower, ".zip") && strings.Contains(lower, "windows") {
				if zipCandidate == nil || (goarch == "amd64" && (strings.Contains(lower, "x64") || strings.Contains(lower, "amd64"))) {
					zipCandidate = a
				}
			}
		} else if goos == "darwin" {
			if !strings.Contains(lower, "macos") && !strings.Contains(lower, "darwin") {
				continue
			}
			archMatch := matchesDarwinArch(lower, goarch)
			isUniversal := strings.Contains(lower, "universal")
			if !archMatch && !isUniversal {
				continue
			}
			if strings.HasSuffix(lower, ".zip") {
				if zipCandidate == nil || archMatch {
					zipCandidate = a
				}
			} else if strings.HasSuffix(lower, ".dmg") {
				if exeCandidate == nil || archMatch {
					exeCandidate = a
				}
			}
		} else {
			if strings.Contains(lower, goos) && (strings.Contains(lower, goarch) || goarch == "") {
				if exeCandidate == nil {
					exeCandidate = a
				}
			}
		}
	}

	if goos == "darwin" {
		// Prefer .zip on macOS so in-place .app replacement works automatically; fall back to .dmg for manual download.
		if zipCandidate != nil {
			return zipCandidate, checksum
		}
		return exeCandidate, checksum
	}

	if exeCandidate != nil {
		return exeCandidate, checksum
	}
	return zipCandidate, checksum
}

func matchesDarwinArch(lowerName, goarch string) bool {
	switch goarch {
	case "arm64":
		return strings.Contains(lowerName, "arm64") || strings.Contains(lowerName, "apple-silicon") || strings.Contains(lowerName, "aarch64")
	case "amd64":
		return strings.Contains(lowerName, "amd64") || strings.Contains(lowerName, "x64") || strings.Contains(lowerName, "x86_64") || strings.Contains(lowerName, "intel")
	case "":
		return true
	default:
		return strings.Contains(lowerName, goarch)
	}
}

func appBundlePath(exePath string) string {
	slashed := filepath.ToSlash(filepath.Clean(exePath))
	idx := strings.LastIndex(strings.ToLower(slashed), ".app/contents/macos/")
	if idx <= 0 {
		return ""
	}
	return filepath.FromSlash(slashed[:idx+4])
}

func resolveInstallTarget(exePath, goos string) string {
	if goos == "darwin" {
		if bundle := appBundlePath(exePath); bundle != "" {
			return bundle
		}
	}
	return exePath
}

// parseChecksumForFile parses standard sha256sum format ("<64-hex>  <filename>") or a single raw hash.
func parseChecksumForFile(content, filename string) string {
	target := strings.ToLower(filepath.Base(filename))
	lines := strings.Split(content, "\n")
	var singleHash string
	nonEmptyCount := 0

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		nonEmptyCount++
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		hash := strings.ToLower(fields[0])
		if !isValidSHA256(hash) {
			continue
		}
		if len(fields) == 1 {
			singleHash = hash
			continue
		}
		name := strings.ToLower(filepath.Base(strings.TrimPrefix(fields[1], "*")))
		if name == target {
			return hash
		}
	}
	if nonEmptyCount == 1 && singleHash != "" {
		return singleHash
	}
	return ""
}

func isValidSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func shortHash(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

// CheckWritableDir verifies that the directory containing the install target allows creating/renaming files.
func CheckWritableDir(exePath string) error {
	targetPath := resolveInstallTarget(exePath, runtime.GOOS)
	dir := filepath.Dir(targetPath)
	probe := filepath.Join(dir, fmt.Sprintf(".elevenbox-update-probe-%d", time.Now().UnixNano()))
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		if runtime.GOOS == "darwin" {
			return fmt.Errorf("当前应用所在目录不可写（%s），请将 ElevenBox.app 移至「应用程序」或可写目录后再更新，或前往 GitHub 手动下载", dir)
		}
		return fmt.Errorf("当前程序所在目录不可写（%s），请点击「以管理员重启」后再更新，或点击浏览器手动下载", dir)
	}
	_ = os.Remove(probe)
	return nil
}

// DownloadAndStage downloads the release asset, verifies its integrity, and stages the new binary or .app bundle
// at `<target>.new` ready for atomic swap.
func DownloadAndStage(ctx context.Context, exePath string, info model.UpdateInfo, proxyPort int, cb ProgressCallback) (string, error) {
	if info.DownloadURL == "" {
		return "", errors.New("该版本未提供适用于当前系统的可下载安装包，请前往 GitHub Release 页面手动查看")
	}

	if err := CheckWritableDir(exePath); err != nil {
		return "", err
	}

	targetPath := resolveInstallTarget(exePath, runtime.GOOS)
	downloadPath := targetPath + ".download"
	stagedPath := targetPath + ".new"
	extractDir := targetPath + ".extract"
	_ = os.RemoveAll(downloadPath)
	_ = os.RemoveAll(stagedPath)
	_ = os.RemoveAll(extractDir)

	if cb != nil {
		cb("downloading", 0, info.AssetSize, fmt.Sprintf("正在下载 %s...", info.AssetName))
	}

	if err := downloadFileWithFallback(ctx, info.DownloadURL, downloadPath, info.AssetSize, proxyPort, cb); err != nil {
		_ = os.Remove(downloadPath)
		return "", err
	}

	if cb != nil {
		cb("verifying", info.AssetSize, info.AssetSize, "正在校验安装包完整性...")
	}

	// Verify SHA-256 checksum against the downloaded asset if published
	if info.SHA256 != "" {
		actual, err := fileSHA256(downloadPath)
		if err != nil {
			_ = os.Remove(downloadPath)
			return "", fmt.Errorf("计算文件校验和失败: %w", err)
		}
		if !strings.EqualFold(actual, info.SHA256) {
			_ = os.Remove(downloadPath)
			return "", fmt.Errorf("安装包 SHA-256 校验失败（期望 %s，实际 %s），已中止更新", shortHash(info.SHA256), shortHash(actual))
		}
	}

	lowerAsset := strings.ToLower(info.AssetName)
	if runtime.GOOS == "darwin" && appBundlePath(exePath) != "" {
		if strings.HasSuffix(lowerAsset, ".dmg") {
			_ = os.Remove(downloadPath)
			return "", errors.New("该版本仅提供 .dmg 镜像，请点击前往 GitHub Release 页面手动下载并拖入「应用程序」")
		}
		if !strings.HasSuffix(lowerAsset, ".zip") {
			_ = os.Remove(downloadPath)
			return "", fmt.Errorf("暂不支持自动安装该 macOS 安装包格式: %s", info.AssetName)
		}
		extractedApp, err := extractAppBundleFromZip(downloadPath, extractDir)
		_ = os.Remove(downloadPath)
		if err != nil {
			_ = os.RemoveAll(extractDir)
			return "", err
		}
		binName := filepath.Base(exePath)
		candidateBin := filepath.Join(extractedApp, "Contents", "MacOS", binName)
		if _, stErr := os.Stat(candidateBin); stErr != nil {
			candidateBin = filepath.Join(extractedApp, "Contents", "MacOS", "ElevenBox")
		}
		if err := validateStagedExecutable(candidateBin, runtime.GOOS); err != nil {
			_ = os.RemoveAll(extractDir)
			return "", err
		}
		if err := os.Rename(extractedApp, stagedPath); err != nil {
			_ = os.RemoveAll(extractDir)
			return "", fmt.Errorf("准备新版本应用包失败: %w", err)
		}
		_ = os.RemoveAll(extractDir)
		return stagedPath, nil
	}

	// If asset is a ZIP archive, extract ElevenBox.exe into stagedPath; otherwise rename downloadPath -> stagedPath
	if strings.HasSuffix(lowerAsset, ".zip") {
		if err := extractExeFromZip(downloadPath, stagedPath); err != nil {
			_ = os.Remove(downloadPath)
			_ = os.Remove(stagedPath)
			return "", err
		}
		_ = os.Remove(downloadPath)
	} else {
		if err := os.Rename(downloadPath, stagedPath); err != nil {
			_ = os.Remove(downloadPath)
			return "", fmt.Errorf("准备更新文件失败: %w", err)
		}
	}

	if err := validateStagedExecutable(stagedPath, runtime.GOOS); err != nil {
		_ = os.Remove(stagedPath)
		return "", err
	}

	return stagedPath, nil
}

// validateStagedExecutable performs sanity checks (size and Windows PE "MZ" / macOS Mach-O magic header).
func validateStagedExecutable(path, goos string) error {
	stat, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("读取更新文件失败: %w", err)
	}
	if stat.Size() < minExecutableSizeBytes {
		return fmt.Errorf("下载文件体积异常偏小（%d 字节），可能被网络劫持或下载不完整", stat.Size())
	}
	switch goos {
	case "windows":
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		var header [2]byte
		if _, err := io.ReadFull(f, header[:]); err != nil {
			return fmt.Errorf("读取可执行文件头失败: %w", err)
		}
		if header[0] != 'M' || header[1] != 'Z' {
			return errors.New("下载的文件不是有效的 Windows 可执行程序（缺少 MZ 文件头），已中止更新")
		}
	case "darwin":
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		var magic [4]byte
		if _, err := io.ReadFull(f, magic[:]); err != nil {
			return fmt.Errorf("读取 macOS 可执行文件头失败: %w", err)
		}
		if !isValidMachOMagic(magic) {
			return errors.New("下载的文件不是有效的 macOS 可执行程序（缺少 Mach-O 文件头），已中止更新")
		}
	}
	return nil
}

func isValidMachOMagic(magic [4]byte) bool {
	val := uint32(magic[0])<<24 | uint32(magic[1])<<16 | uint32(magic[2])<<8 | uint32(magic[3])
	switch val {
	case 0xFEEDFACE, 0xCEFAEDFE, 0xFEEDFACF, 0xCFFAEDFE, 0xCAFEBABE, 0xBEBAFECA:
		return true
	default:
		return false
	}
}

// ApplyStagedBinary atomically swaps the current binary or .app bundle with stagedPath.
func ApplyStagedBinary(exePath, stagedPath string) error {
	targetPath := resolveInstallTarget(exePath, runtime.GOOS)
	backupPath := targetPath + ".old"
	_ = os.RemoveAll(backupPath)

	if err := os.Rename(targetPath, backupPath); err != nil {
		return fmt.Errorf("备份当前程序失败（可能权限不足或被安全软件锁定）: %w", err)
	}

	if err := os.Rename(stagedPath, targetPath); err != nil {
		// Rollback immediately so the user is never left without ElevenBox!
		_ = os.Rename(backupPath, targetPath)
		return fmt.Errorf("替换为新版本程序失败（已自动回滚）: %w", err)
	}

	return nil
}

// CleanupOldBinary removes leftover .old / .new / .download / .extract files or .app bundles from previous updates.
func CleanupOldBinary() {
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil {
		exePath = resolved
	}
	targetPath := resolveInstallTarget(exePath, runtime.GOOS)
	candidates := []string{
		targetPath + ".old",
		targetPath + ".new",
		targetPath + ".download",
		targetPath + ".extract",
	}
	for _, p := range candidates {
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		// Retry briefly in case the previous process just finished exiting
		for attempt := 0; attempt < 6; attempt++ {
			if err := os.RemoveAll(p); err == nil {
				break
			}
			time.Sleep(400 * time.Millisecond)
		}
	}
}

func extractAppBundleFromZip(zipPath, extractDir string) (string, error) {
	if err := os.RemoveAll(extractDir); err != nil {
		return "", fmt.Errorf("清理临时解压目录失败: %w", err)
	}
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return "", fmt.Errorf("创建临时解压目录失败: %w", err)
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("解压 macOS 更新包失败: %w", err)
	}
	defer zr.Close()

	cleanRoot := filepath.Clean(extractDir)
	for _, f := range zr.File {
		relPath := filepath.Clean(filepath.FromSlash(f.Name))
		if relPath == "." || strings.HasPrefix(relPath, "..") || filepath.IsAbs(relPath) {
			continue
		}
		if strings.HasPrefix(filepath.ToSlash(relPath), "__MACOSX/") || filepath.Base(relPath) == "__MACOSX" {
			continue
		}
		destPath := filepath.Join(cleanRoot, relPath)
		if !strings.HasPrefix(destPath, cleanRoot+string(filepath.Separator)) {
			return "", fmt.Errorf("压缩包包含非法路径: %s", f.Name)
		}

		mode := f.Mode()
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(destPath, 0o755); err != nil {
				return "", err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			return "", err
		}

		if mode&os.ModeSymlink != 0 {
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			linkBytes, readErr := io.ReadAll(io.LimitReader(rc, 4096))
			_ = rc.Close()
			if readErr != nil {
				return "", readErr
			}
			_ = os.Remove(destPath)
			if err := os.Symlink(string(linkBytes), destPath); err != nil {
				return "", fmt.Errorf("恢复符号链接失败: %w", err)
			}
			continue
		}

		perm := mode.Perm()
		if perm == 0 {
			perm = 0o644
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			_ = rc.Close()
			return "", err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
	}

	var foundApp string
	_ = filepath.WalkDir(cleanRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || !d.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".app") {
			if strings.EqualFold(d.Name(), "ElevenBox.app") {
				foundApp = path
				return filepath.SkipAll
			}
			if foundApp == "" {
				foundApp = path
			}
			return filepath.SkipDir
		}
		return nil
	})

	if foundApp == "" {
		return "", errors.New("更新压缩包中未找到 ElevenBox.app")
	}
	return foundApp, nil
}

func extractExeFromZip(zipPath, destExePath string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("解压更新压缩包失败: %w", err)
	}
	defer zr.Close()

	var target *zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := strings.ToLower(filepath.Base(f.Name))
		if base == "elevenbox.exe" {
			target = f
			break
		}
		if strings.HasSuffix(base, ".exe") && target == nil {
			target = f
		}
	}
	if target == nil {
		return errors.New("压缩包中未找到 ElevenBox.exe")
	}

	rc, err := target.Open()
	if err != nil {
		return fmt.Errorf("读取压缩包内程序失败: %w", err)
	}
	defer rc.Close()

	out, err := os.OpenFile(destExePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("写出更新文件失败: %w", err)
	}
	_, copyErr := io.Copy(out, rc)
	closeErr := out.Close()
	if copyErr != nil {
		return fmt.Errorf("解压更新文件失败: %w", copyErr)
	}
	if closeErr != nil {
		return closeErr
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func buildHTTPClients(proxyPort int, timeout time.Duration) []*http.Client {
	clients := make([]*http.Client, 0, 2)
	if proxyPort > 0 {
		if proxyURL, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", proxyPort)); err == nil {
			clients = append(clients, &http.Client{
				Timeout: timeout,
				Transport: &http.Transport{
					Proxy: http.ProxyURL(proxyURL),
				},
			})
		}
	}
	clients = append(clients, &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
		},
	})
	return clients
}

func httpGetBytesWithFallback(ctx context.Context, targetURL string, proxyPort int, timeout time.Duration) ([]byte, error) {
	clients := buildHTTPClients(proxyPort, timeout)
	var lastErr error

	for _, client := range clients {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", userAgentPrefix+CurrentVersion)

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusForbidden && strings.Contains(strings.ToLower(string(data)), "rate limit") {
			return nil, errors.New("GitHub API 请求频率受限（匿名每小时 60 次），请稍后再试或开启代理换出口 IP")
		}
		if resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("未在 GitHub 仓库 %s 中找到已发布的正式 Release", RepoSlug())
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("GitHub 返回异常状态码 %d", resp.StatusCode)
			continue
		}
		if readErr != nil {
			lastErr = readErr
			continue
		}
		return data, nil
	}

	return nil, fmt.Errorf("连接 GitHub 检查更新失败（可开启代理后重试）：%w", lastErr)
}

func downloadFileWithFallback(ctx context.Context, downloadURL, destPath string, expectedSize int64, proxyPort int, cb ProgressCallback) error {
	clients := buildHTTPClients(proxyPort, 10*time.Minute)
	var lastErr error

	for _, client := range clients {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", userAgentPrefix+CurrentVersion)
		req.Header.Set("Accept", "application/octet-stream")

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("下载安装包返回异常状态码 %d", resp.StatusCode)
			continue
		}

		total := resp.ContentLength
		if total <= 0 {
			total = expectedSize
		}

		out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			_ = resp.Body.Close()
			return fmt.Errorf("创建临时更新文件失败: %w", err)
		}

		var downloaded int64
		buf := make([]byte, 32*1024)
		lastEmit := time.Time{}
		var copyErr error

		for {
			n, readErr := resp.Body.Read(buf)
			if n > 0 {
				if _, wErr := out.Write(buf[:n]); wErr != nil {
					copyErr = wErr
					break
				}
				downloaded += int64(n)
				if cb != nil && (time.Since(lastEmit) >= 120*time.Millisecond || (total > 0 && downloaded >= total)) {
					lastEmit = time.Now()
					cb("downloading", downloaded, total, "正在从 GitHub 下载新版本...")
				}
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				copyErr = readErr
				break
			}
		}

		_ = resp.Body.Close()
		closeErr := out.Close()

		if copyErr != nil {
			lastErr = copyErr
			_ = os.Remove(destPath)
			continue
		}
		if closeErr != nil {
			lastErr = closeErr
			_ = os.Remove(destPath)
			continue
		}
		if cb != nil {
			cb("downloading", downloaded, total, "下载完成")
		}
		return nil
	}

	return fmt.Errorf("从 GitHub 下载安装包失败（建议开启代理后重试）：%w", lastErr)
}
