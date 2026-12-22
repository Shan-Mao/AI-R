package rpkg

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"air-gui/internal/renv"
)

// InstalledPkg describes an installed R package reported by Base R.
type InstalledPkg struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Title     string `json:"title"`
	Priority  string `json:"priority"`  // "base" | "recommended" | ""
	IsBuiltin bool   `json:"isBuiltin"` // true for base or recommended packages
	LibPath   string `json:"libPath"`
	Built     string `json:"built"`
	RVersion  string `json:"rVersion"` // extracted from Depends, or "通用"
	RCompat   bool   `json:"rCompat"`  // true if compatible with local R version
}

// OpResult is the outcome of an install or uninstall operation.
type OpResult struct {
	OK         bool   `json:"ok"`
	PkgName    string `json:"pkgName"`
	Action     string `json:"action"` // "install" | "uninstall"
	Cancelled  bool   `json:"cancelled"`
	DurationMS int64  `json:"durationMs"`
	Error      string `json:"error"`
}

var pkgNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9.]{0,127}$`)

// ValidatePkgName rejects anything that is not a strict CRAN-style package name.
func ValidatePkgName(name string) error {
	if !pkgNameRe.MatchString(name) {
		return fmt.Errorf("无效的 R 包名：%q（仅允许字母开头，包含字母、数字和英文句点）", name)
	}
	return nil
}

// buildEnv cleans locale vars (avoids Windows LC_CTYPE warnings) and appends extra entries.
func buildEnv(extra ...string) []string {
	env := make([]string, 0, len(os.Environ())+len(extra))
	for _, kv := range os.Environ() {
		upper := strings.ToUpper(kv)
		if strings.HasPrefix(upper, "LC_CTYPE=") || strings.HasPrefix(upper, "LC_ALL=") || strings.HasPrefix(upper, "LANG=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, extra...)
	return env
}

func resolveRscript(override string) (string, error) {
	p := renv.ResolveRscript(override)
	if p == "" {
		return "", errors.New("未检测到 R（Rscript）：请先在设置中安装 R 或指定 Rscript 路径")
	}
	return p, nil
}

// writeTempRScript writes UTF-8 (no BOM) R code to a temporary file so Windows
// Rscript.exe never crashes on multiline -e arguments (exit code 0xc0000005).
func writeTempRScript(content string) (string, error) {
	f, err := os.CreateTemp("", "ai-r-pkg-*.R")
	if err != nil {
		return "", fmt.Errorf("无法创建临时 R 脚本：%w", err)
	}
	path := f.Name()
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", fmt.Errorf("无法写入临时 R 脚本：%w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("无法关闭临时 R 脚本：%w", err)
	}
	return path, nil
}

// ValidateLocalPkgFile verifies a local R package archive (.zip, .tar.gz, .tgz)
// and returns the inferred package name.
func ValidateLocalPkgFile(filePath string) (string, error) {
	p := strings.TrimSpace(filePath)
	if p == "" {
		return "", errors.New("未选择本地包文件")
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", fmt.Errorf("本地包文件不存在：%s", p)
	}
	if info.IsDir() {
		return "", fmt.Errorf("所选路径是文件夹而非 R 包文件：%s", p)
	}
	base := filepath.Base(p)
	lower := strings.ToLower(base)
	var stem string
	switch {
	case strings.HasSuffix(lower, ".tar.gz"):
		stem = base[:len(base)-len(".tar.gz")]
	case strings.HasSuffix(lower, ".tgz"):
		stem = base[:len(base)-len(".tgz")]
	case strings.HasSuffix(lower, ".zip"):
		stem = base[:len(base)-len(".zip")]
	default:
		return "", fmt.Errorf("不支持的文件格式：%s（仅支持 .zip / .tar.gz / .tgz）", base)
	}
	if idx := strings.IndexByte(stem, '_'); idx > 0 {
		stem = stem[:idx]
	}
	if stem == "" {
		return "", fmt.Errorf("无法从文件名推断包名：%s", base)
	}
	return stem, nil
}

// ListInstalled queries installed R packages using pure Base R (no jsonlite required).
func ListInstalled(rscriptOverride string) ([]InstalledPkg, error) {
	rscript, err := resolveRscript(rscriptOverride)
	if err != nil {
		return nil, err
	}
	script := `ip <- installed.packages(fields = c("Title", "Depends"))
clean <- function(x) {
  x <- ifelse(is.na(x), "", as.character(x))
  gsub("[\t\r\n]+", " ", x)
}
if (nrow(ip) > 0) {
  lines <- paste(
    clean(ip[, "Package"]),
    clean(ip[, "Version"]),
    clean(ip[, "Priority"]),
    clean(ip[, "LibPath"]),
    clean(ip[, "Built"]),
    clean(ip[, "Title"]),
    clean(ip[, "Depends"]),
    sep = "\t"
  )
  cat(enc2utf8(paste(lines, collapse = "\n")), "\n", sep = "")
}
`
	tmpScript, err := writeTempRScript(script)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmpScript)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, rscript, tmpScript)
	configureProcessTree(cmd)
	cmd.Env = buildEnv()

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("读取已安装 R 包失败：%s", msg)
	}

	localRVer := DetectLocalRVersion(rscriptOverride)
	var pkgs []InstalledPkg
	sc := bufio.NewScanner(strings.NewReader(stdout.String()))
	sc.Buffer(make([]byte, 16*1024), 4*1024*1024)
	seen := map[string]struct{}{}
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r\n")
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 5 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		if name == "" {
			continue
		}
		// keep first occurrence (highest priority in .libPaths())
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}

		priority := strings.TrimSpace(parts[2])
		title := ""
		depends := ""
		if len(parts) >= 6 {
			title = strings.TrimSpace(parts[5])
		}
		if len(parts) >= 7 {
			depends = strings.TrimSpace(parts[6])
		}
		rver := ExtractRVersion(depends)
		pkgs = append(pkgs, InstalledPkg{
			Name:      name,
			Version:   strings.TrimSpace(parts[1]),
			Title:     title,
			Priority:  priority,
			IsBuiltin: priority == "base" || priority == "recommended",
			LibPath:   strings.TrimSpace(parts[3]),
			Built:     strings.TrimSpace(parts[4]),
			RVersion:  rver,
			RCompat:   IsRVersionCompatible(localRVer, rver),
		})
	}
	sort.Slice(pkgs, func(i, j int) bool {
		if pkgs[i].IsBuiltin != pkgs[j].IsBuiltin {
			return !pkgs[i].IsBuiltin // user packages first
		}
		return strings.ToLower(pkgs[i].Name) < strings.ToLower(pkgs[j].Name)
	})
	return pkgs, nil
}

// Manager serializes install/uninstall tasks and supports live streaming & cancellation.
type Manager struct {
	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
}

// NewManager creates a new package task manager.
func NewManager() *Manager { return &Manager{} }

// Cancel stops the currently running package operation, if any.
func (m *Manager) Cancel() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running && m.cancel != nil {
		m.cancel()
		return true
	}
	return false
}

// Install installs a package from cranMirror (and optional extra repoURL for R-universe/Bioc).
func (m *Manager) Install(rscriptOverride, pkgName, cranMirror, repoURL string, onLine func(stream, text string)) OpResult {
	res := OpResult{PkgName: pkgName, Action: "install"}
	if err := ValidatePkgName(pkgName); err != nil {
		res.Error = err.Error()
		return res
	}
	rscript, err := resolveRscript(rscriptOverride)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	mirror := NormalizeMirror(cranMirror)
	extraRepo := strings.TrimSpace(repoURL)
	if extraRepo != "" && !strings.HasPrefix(extraRepo, "https://") && !strings.HasPrefix(extraRepo, "http://") {
		res.Error = "无效的扩展仓库地址：" + extraRepo
		return res
	}

	script := `pkg <- Sys.getenv("AI_R_PKG")
mirror <- Sys.getenv("AI_R_MIRROR")
extra_repo <- Sys.getenv("AI_R_EXTRA_REPO")

default_lib <- .libPaths()[1]
if (!is.na(default_lib) && nzchar(default_lib) && file.access(default_lib, 2) == 0) {
  target_lib <- default_lib
} else {
  user_lib <- Sys.getenv("R_LIBS_USER")
  if (!nzchar(user_lib)) {
    user_lib <- file.path(Sys.getenv("USERPROFILE"), "AppData", "Local", "R", "win-library", paste0(R.version$major, ".", strsplit(R.version$minor, "\\.")[[1]][1]))
  }
  if (!dir.exists(user_lib)) {
    dir.create(user_lib, recursive = TRUE, showWarnings = FALSE)
  }
  if (dir.exists(user_lib)) {
    user_lib <- normalizePath(user_lib, winslash = "/", mustWork = FALSE)
    .libPaths(c(user_lib, .libPaths()))
  }
  target_lib <- .libPaths()[1]
}
cat("[AI-R] 目标库目录: ", target_lib, "\n", sep = "")
cat("[AI-R] 下载镜像源: ", mirror, "\n", sep = "")
if (nzchar(extra_repo)) {
  cat("[AI-R] 扩展仓库源: ", extra_repo, "\n", sep = "")
  repos <- c(extra = extra_repo, CRAN = mirror)
} else {
  repos <- c(CRAN = mirror)
}

if (.Platform$OS.type == "windows") {
  options(install.packages.check.source = "no")
}

install.packages(pkg, lib = target_lib, repos = repos, dependencies = TRUE)

if (!requireNamespace(pkg, quietly = TRUE)) {
  stop(paste0("包安装后无法加载：", pkg, "（若为源码包且缺少 Rtools，请检查上方报错信息）"))
}
ver <- tryCatch(as.character(utils::packageVersion(pkg)), error = function(e) "")
cat("[AI-R] 安装成功：", pkg, if (nzchar(ver)) paste0(" (", ver, ")") else "", "\n", sep = "")
`
	env := buildEnv(
		"R_UNBUFFERED_STDOUT=1",
		"AI_R_PKG="+pkgName,
		"AI_R_MIRROR="+mirror,
		"AI_R_EXTRA_REPO="+extraRepo,
	)
	return m.runOp(res, rscript, script, env, onLine)
}

// InstallLocal installs a local R package archive (.zip, .tar.gz, .tgz).
func (m *Manager) InstallLocal(rscriptOverride, filePath, cranMirror string, onLine func(stream, text string)) OpResult {
	pkgName, err := ValidateLocalPkgFile(filePath)
	res := OpResult{PkgName: pkgName, Action: "install"}
	if err != nil {
		res.Error = err.Error()
		return res
	}
	rscript, err := resolveRscript(rscriptOverride)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	absFile, err := filepath.Abs(filePath)
	if err != nil {
		absFile = filePath
	}
	mirror := NormalizeMirror(cranMirror)

	script := `local_file <- Sys.getenv("AI_R_LOCAL_FILE")
pkg <- Sys.getenv("AI_R_PKG")
mirror <- Sys.getenv("AI_R_MIRROR")

default_lib <- .libPaths()[1]
if (!is.na(default_lib) && nzchar(default_lib) && file.access(default_lib, 2) == 0) {
  target_lib <- default_lib
} else {
  user_lib <- Sys.getenv("R_LIBS_USER")
  if (!nzchar(user_lib)) {
    user_lib <- file.path(Sys.getenv("USERPROFILE"), "AppData", "Local", "R", "win-library", paste0(R.version$major, ".", strsplit(R.version$minor, "\\.")[[1]][1]))
  }
  if (!dir.exists(user_lib)) {
    dir.create(user_lib, recursive = TRUE, showWarnings = FALSE)
  }
  if (dir.exists(user_lib)) {
    user_lib <- normalizePath(user_lib, winslash = "/", mustWork = FALSE)
    .libPaths(c(user_lib, .libPaths()))
  }
  target_lib <- .libPaths()[1]
}
lower_f <- tolower(local_file)
if (.Platform$OS.type == "windows" && endsWith(lower_f, ".zip")) {
  pkg_type <- "win.binary"
} else if (endsWith(lower_f, ".tgz")) {
  pkg_type <- "mac.binary"
} else {
  pkg_type <- "source"
}
cat("[AI-R] 本地包文件: ", local_file, "\n", sep = "")
cat("[AI-R] 目标库目录: ", target_lib, "\n", sep = "")
cat("[AI-R] 安装类型: ", pkg_type, "\n", sep = "")

install.packages(local_file, lib = target_lib, repos = NULL, type = pkg_type)

if (nzchar(pkg) && requireNamespace(pkg, quietly = TRUE)) {
  ver <- tryCatch(as.character(utils::packageVersion(pkg)), error = function(e) "")
  cat("[AI-R] 本地安装成功：", pkg, if (nzchar(ver)) paste0(" (", ver, ")") else "", "\n", sep = "")
} else {
  cat("[AI-R] 本地安装命令已执行完成，请刷新列表确认。\n", sep = "")
}
`
	env := buildEnv(
		"R_UNBUFFERED_STDOUT=1",
		"AI_R_LOCAL_FILE="+absFile,
		"AI_R_PKG="+pkgName,
		"AI_R_MIRROR="+mirror,
	)
	return m.runOp(res, rscript, script, env, onLine)
}

// Uninstall removes a user-installed package (refuses base/recommended packages).
func (m *Manager) Uninstall(rscriptOverride, pkgName, libPath string, onLine func(stream, text string)) OpResult {
	res := OpResult{PkgName: pkgName, Action: "uninstall"}
	if err := ValidatePkgName(pkgName); err != nil {
		res.Error = err.Error()
		return res
	}
	rscript, err := resolveRscript(rscriptOverride)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	script := `
pkg <- Sys.getenv("AI_R_PKG")
target_lib <- Sys.getenv("AI_R_LIB")

ip <- installed.packages()
if (!(pkg %in% rownames(ip))) {
  stop(paste0("未找到已安装的包：", pkg))
}
idx <- which(rownames(ip) == pkg)[1]
prio <- ip[idx, "Priority"]
if (!is.na(prio) && prio %in% c("base", "recommended")) {
  stop(paste0("拒绝卸载系统内置包：", pkg, "（", prio, "）"))
}
if (!nzchar(target_lib)) {
  target_lib <- ip[idx, "LibPath"]
}
cat("[AI-R] 正在卸载 ", pkg, "（位置：", target_lib, "）\n", sep = "")
remove.packages(pkg, lib = target_lib)
cat("[AI-R] 已卸载：", pkg, "\n", sep = "")
`
	env := buildEnv(
		"R_UNBUFFERED_STDOUT=1",
		"AI_R_PKG="+pkgName,
		"AI_R_LIB="+strings.TrimSpace(libPath),
	)
	return m.runOp(res, rscript, script, env, onLine)
}

func (m *Manager) runOp(res OpResult, rscript, script string, env []string, onLine func(stream, text string)) OpResult {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		res.Error = "当前已有 R 包任务正在执行，请稍候或先取消"
		return res
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.running = true
	m.cancel = cancel
	m.mu.Unlock()

	defer func() {
		cancel()
		m.mu.Lock()
		m.running = false
		m.cancel = nil
		m.mu.Unlock()
	}()

	tmpScript, err := writeTempRScript(script)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer os.Remove(tmpScript)

	cmd := exec.Command(rscript, tmpScript)
	configureProcessTree(cmd)
	cmd.Env = env

	outPipe, err := cmd.StdoutPipe()
	if err != nil {
		res.Error = "无法创建 stdout 管道: " + err.Error()
		return res
	}
	errPipe, err := cmd.StderrPipe()
	if err != nil {
		res.Error = "无法创建 stderr 管道: " + err.Error()
		return res
	}

	started := time.Now()
	if err := cmd.Start(); err != nil {
		res.Error = "无法启动 Rscript: " + err.Error()
		return res
	}

	doneScan := make(chan struct{}, 2)
	scan := func(stream string, r io.Reader) {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 16*1024), 1024*1024)
		for sc.Scan() {
			if onLine != nil {
				onLine(stream, sc.Text())
			}
		}
		doneScan <- struct{}{}
	}
	go scan("stdout", outPipe)
	go scan("stderr", errPipe)

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	drain := func() {
		deadline := time.After(2 * time.Second)
		for i := 0; i < 2; i++ {
			select {
			case <-doneScan:
			case <-deadline:
				i = 2
			}
		}
	}

	select {
	case err := <-waitCh:
		drain()
		res.DurationMS = time.Since(started).Milliseconds()
		if err != nil {
			res.Error = err.Error()
			return res
		}
		res.OK = true
		return res
	case <-ctx.Done():
		killTree(cmd)
		select {
		case <-waitCh:
		case <-time.After(5 * time.Second):
		}
		drain()
		res.DurationMS = time.Since(started).Milliseconds()
		res.Cancelled = true
		res.Error = "已取消操作"
		return res
	}
}
