// Package updater checks GitHub Releases for a newer AI-R build, downloads
// the Windows executable asset and swaps it in via a small detached helper.
package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Version is the current GUI version. It can be overridden at build time:
//
//	-ldflags "-X air-gui/internal/updater.Version=v1.2.3"
var Version = "0.1.0"

// Defaults used when settings leave owner/repo empty.
const (
	DefaultOwner = "Shan-Mao"
	DefaultRepo  = "AI-R"
)

// apiBase and download tuning variables so tests can override them.
var (
	apiBase        = "https://api.github.com"
	dialTimeout    = 12 * time.Second
	headerTimeout  = 18 * time.Second
	stallTimeout   = 20 * time.Second
	mirrorPrefixes = []string{"https://ghfast.top/", "https://gh-proxy.com/"}
)

// Asset is a release asset from the GitHub API.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// Release is the subset of the GitHub Releases API we need.
type Release struct {
	TagName     string  `json:"tag_name"`
	Name        string  `json:"name"`
	Body        string  `json:"body"`
	HTMLURL     string  `json:"html_url"`
	PublishedAt string  `json:"published_at"`
	Draft       bool    `json:"draft"`
	Prerelease  bool    `json:"prerelease"`
	Assets      []Asset `json:"assets"`
}

// Status is returned to the UI for both checking and display.
type Status struct {
	CurrentVersion string `json:"currentVersion"`
	Configured     bool   `json:"configured"`
	HasUpdate      bool   `json:"hasUpdate"`
	Message        string `json:"message"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	ReleaseNotes   string `json:"releaseNotes,omitempty"`
	ReleaseURL     string `json:"releaseUrl,omitempty"`
	PublishedAt    string `json:"publishedAt,omitempty"`
	AssetName      string `json:"assetName,omitempty"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
	AssetSize      int64  `json:"assetSize,omitempty"`
}

// normalizeVersion strips leading v and any pre-release/build suffix, then
// returns the numeric components.
func parseVersion(v string) []int {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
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
	return nums
}

// VersionGreater reports whether version a is newer than version b.
func VersionGreater(a, b string) bool {
	pa, pb := parseVersion(a), parseVersion(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// pickAsset chooses the best Windows executable asset from a release.
func pickAsset(assets []Asset) *Asset {
	score := func(name string) int {
		n := strings.ToLower(name)
		if !strings.HasSuffix(n, ".exe") {
			return 0
		}
		// The updater replaces the running exe in place, so an installer is
		// useless here — skip setup/installer assets.
		if strings.Contains(n, "installer") || strings.Contains(n, "setup") {
			return 0
		}
		s := 10
		if strings.Contains(n, "ai-r") {
			s += 5
		}
		if strings.Contains(n, "windows") || strings.Contains(n, "win64") || strings.Contains(n, "amd64") {
			s += 3
		}
		return s
	}
	var best *Asset
	bestScore := 0
	for i := range assets {
		s := score(assets[i].Name)
		if s > bestScore {
			bestScore = s
			best = &assets[i]
		}
	}
	return best
}

// Check queries the latest GitHub release for owner/repo and compares its tag
// with the current Version. Empty owner/repo falls back to DefaultOwner/Repo.
func Check(owner, repo string) Status {
	owner = strings.TrimSpace(owner)
	repo = strings.TrimSpace(repo)
	if owner == "" {
		owner = DefaultOwner
	}
	if repo == "" {
		repo = DefaultRepo
	}
	st := Status{CurrentVersion: Version, Configured: true}

	url := fmt.Sprintf("%s/repos/%s/%s/releases/latest", strings.TrimRight(apiBase, "/"), owner, repo)
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		st.Message = "检查更新失败：" + err.Error()
		return st
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "AI-R-Updater")
	resp, err := client.Do(req)
	if err != nil {
		st.Message = "检查更新失败：无法连接 GitHub（" + err.Error() + "）"
		return st
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNotFound:
		st.Message = "暂未找到发布版本（" + owner + "/" + repo + " 尚未发布 Release）"
		return st
	case http.StatusForbidden:
		st.Message = "检查更新失败：GitHub API 访问受限（可能触发了匿名请求频率限制，稍后再试）"
		return st
	case http.StatusOK:
		// fallthrough
	default:
		st.Message = fmt.Sprintf("检查更新失败：GitHub 返回 HTTP %d", resp.StatusCode)
		return st
	}

	var rel Release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		st.Message = "检查更新失败：无法解析 GitHub 返回内容"
		return st
	}
	return statusFromRelease(rel, Version)
}

func statusFromRelease(rel Release, current string) Status {
	st := Status{CurrentVersion: current, Configured: true}
	tag := strings.TrimSpace(rel.TagName)
	if tag == "" {
		st.Message = "检查更新失败：Release 缺少版本号（tag）"
		return st
	}
	st.LatestVersion = strings.TrimPrefix(tag, "v")
	st.ReleaseNotes = strings.TrimSpace(rel.Body)
	st.ReleaseURL = rel.HTMLURL
	st.PublishedAt = rel.PublishedAt

	if !VersionGreater(tag, current) {
		st.Message = "当前已是最新版本（v" + strings.TrimPrefix(current, "v") + "）"
		return st
	}
	st.HasUpdate = true
	asset := pickAsset(rel.Assets)
	if asset == nil {
		st.Message = "发现新版本 " + tag + "，但该 Release 没有可下载的 Windows 可执行文件"
		return st
	}
	st.AssetName = asset.Name
	st.DownloadURL = asset.URL
	st.AssetSize = asset.Size
	st.Message = "发现新版本 " + tag
	return st
}

func downloadCandidates(url string) []string {
	candidates := []string{url}
	if strings.HasPrefix(strings.ToLower(url), "https://github.com/") {
		for _, p := range mirrorPrefixes {
			p = strings.TrimSpace(p)
			if p != "" {
				candidates = append(candidates, p+url)
			}
		}
	}
	return candidates
}

// Download fetches the release asset into a temporary file and returns its
// path. progress (optional) is called with bytes received and total (-1 if
// unknown).
func Download(url string, progress func(received, total int64)) (string, error) {
	return DownloadWithContext(context.Background(), url, progress)
}

// DownloadWithContext fetches the release asset with short connect/header/stall
// timeouts, cancellation support, and GitHub mirror fallbacks.
func DownloadWithContext(ctx context.Context, url string, progress func(received, total int64)) (string, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return "", errors.New("下载地址为空")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	candidates := downloadCandidates(url)
	var lastErr error
	for _, cand := range candidates {
		if ctx.Err() != nil {
			return "", fmt.Errorf("已取消下载: %w", ctx.Err())
		}
		path, err := downloadOnce(ctx, cand, progress)
		if err == nil {
			return path, nil
		}
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return "", fmt.Errorf("已取消下载: %w", context.Canceled)
		}
		lastErr = err
	}
	return "", fmt.Errorf("下载失败（直连与镜像均超时或不可用），请点击「打开发布页」手动下载（%v）", lastErr)
}

func downloadOnce(ctx context.Context, url string, progress func(received, total int64)) (string, error) {
	attemptCtx, cancelAttempt := context.WithCancel(ctx)
	defer cancelAttempt()

	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: 15 * time.Second}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   dialTimeout,
		ResponseHeaderTimeout: headerTimeout,
		ExpectContinueTimeout: 2 * time.Second,
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{Transport: transport}
	req, err := http.NewRequestWithContext(attemptCtx, "GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "AI-R-Updater")

	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("无法连接下载服务器（" + err.Error() + "）")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp("", "ai-r-update-*.exe")
	if err != nil {
		return "", err
	}
	cleanup := func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}

	watchdog := time.AfterFunc(stallTimeout, cancelAttempt)
	defer watchdog.Stop()

	total := resp.ContentLength
	buf := make([]byte, 64*1024)
	var received int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			watchdog.Reset(stallTimeout)
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				cleanup()
				return "", errors.New("写入临时文件失败：" + werr.Error())
			}
			received += int64(n)
			if progress != nil {
				progress(received, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			cleanup()
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if attemptCtx.Err() != nil {
				return "", errors.New("下载超时无响应")
			}
			return "", errors.New("下载中断：" + rerr.Error())
		}
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	if received == 0 {
		os.Remove(tmp.Name())
		return "", errors.New("文件内容为空")
	}
	return tmp.Name(), nil
}

// Apply replaces the running executable with downloadedFile and restarts it.
// It spawns a detached helper that waits for the current process to exit, so
// the caller must quit the app shortly after Apply returns.
func Apply(downloadedFile string) error {
	exe, err := os.Executable()
	if err != nil {
		return errors.New("无法定位当前程序： " + err.Error())
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return applyReplace(exe, downloadedFile)
}
