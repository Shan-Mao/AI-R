package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"air-gui/internal/files"
	"air-gui/internal/mcpservice"
	"air-gui/internal/promptgen"
	"air-gui/internal/pythonenv"
	"air-gui/internal/renv"
	"air-gui/internal/rpkg"
	"air-gui/internal/runner"
	"air-gui/internal/settings"
	"air-gui/internal/tray"
	"air-gui/internal/updater"
	"air-gui/internal/winproc"
	"air-gui/internal/workspace"
)

// App is the Wails-bound application struct. All exported methods are
// callable from the frontend via window.go.main.App.<Method>.
type App struct {
	ctx      context.Context
	root     string
	cfg      settings.Settings
	mcp      *mcpservice.Service
	pkgMgr   *rpkg.Manager
	tr       *tray.Tray
	quitting atomic.Bool
	dlMu     sync.Mutex
	dlCancel context.CancelFunc
}

func NewApp() *App {
	return &App{
		mcp:    mcpservice.New(),
		pkgMgr: rpkg.NewManager(),
	}
}

// startup is called by Wails when the window is ready.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.initRoot()
	// System tray icon (minimize-to-tray support; click = restore window).
	a.startTray()
	// Small rounded corners on the frameless window.
	startRoundedWindow()
	// Auto-start the MCP service on launch: first try to adopt a detached
	// server from a previous run (pid file); otherwise start it only when the
	// Python env is ready; otherwise silently skip (no UI hang, no error popup).
	go func() {
		if a.mcp.Running() {
			return
		}
		if a.mcp.Attach(a.root, 400*time.Millisecond) {
			if a.ctx != nil {
				wailsruntime.EventsEmit(a.ctx, "mcp:auto-attached")
			}
			return
		}
		st := pythonenv.Detect(a.root, a.cfg.PythonPath)
		if !st.DepsOK || (st.VenvPython == "" && st.SystemPython == "") {
			// python / .venv not ready: skip silently (user can configure in Settings → 环境设置)
			return
		}
		if _, err := a.StartMCP(); err != nil {
			if a.ctx != nil {
				wailsruntime.EventsEmit(a.ctx, "mcp:autostart-failed", err.Error())
			}
		}
	}()
	// Warm the compressed CRAN mirror disk cache gently after startup animation finishes
	// (no-op when a fresh 24h cache already exists on disk).
	go func() {
		time.Sleep(4 * time.Second)
		bgCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		rpkg.WarmMirrorCache(bgCtx, a.cfg.CRANMirror)
	}()
}

// startTray creates the system tray icon.
func (a *App) startTray() {
	iconBytes, _ := assets.ReadFile("frontend/appicon.ico")
	a.tr = tray.Start(iconBytes, "AI-R", tray.Callbacks{
		OnShow: func() { a.ShowWindow() },
		OnExit: func() { a.ExitApp() },
	})
}

// beforeClose is invoked by Wails when the window close button is clicked.
// Returning true prevents the window from closing so the frontend can show
// the three-way close dialog (minimize / hide UI only / exit fully).
func (a *App) beforeClose(ctx context.Context) bool {
	if a.quitting.Load() {
		return false // user confirmed full exit: allow close
	}
	go func() {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "app:close-requested")
		}
	}()
	return true
}

func (a *App) initRoot() {
	// 1) explicit setting
	// 2) executable dir / cwd upwards search
	// 3) AI_R_HOME
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Dir(exe))
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, cwd)
	}
	if env := strings.TrimSpace(os.Getenv("AI_R_HOME")); env != "" {
		candidates = append(candidates, env)
	}
	root := ""
	for _, c := range candidates {
		if r := workspace.FindRoot(c); r != "" {
			root = r
			break
		}
	}
	if root == "" {
		// try saved settings if any (best effort in known locations)
		for _, c := range candidates {
			if cfg, err := settings.Load(c); err == nil && cfg.ProjectRoot != "" && pythonenv.ValidRoot(cfg.ProjectRoot) {
				root = cfg.ProjectRoot
				break
			}
		}
	}
	if root == "" && len(candidates) > 0 {
		root = candidates[0]
	}
	a.root = root
	if cfg, err := settings.Load(root); err == nil {
		a.cfg = cfg
	} else {
		a.cfg = settings.Defaults()
	}
	if a.cfg.ProjectRoot == "" || !pythonenv.ValidRoot(a.cfg.ProjectRoot) {
		a.cfg.ProjectRoot = root
		_, _ = settings.Save(root, a.cfg)
	}
	rpkg.SetCacheDir(filepath.Join(a.root, settings.SettingsDirName, "cache"))
}

// ---------------------------------------------------------------------------
// State / workspace
// ---------------------------------------------------------------------------

// State is the initial snapshot for the frontend.
type State struct {
	Root        string            `json:"root"`
	RootValid   bool              `json:"rootValid"`
	Version     string            `json:"version"`
	Settings    settings.Settings `json:"settings"`
	Python      pythonenv.Status  `json:"python"`
	R           renv.Status       `json:"r"`
	HasCore     bool              `json:"hasCore"`
	WorkingPlace bool             `json:"workingPlace"`
}

func (a *App) GetState() State {
	st := State{
		Root:      a.root,
		RootValid: pythonenv.ValidRoot(a.root),
		Version:   updater.Version,
		Settings:  a.cfg,
	}
	_, err := os.Stat(filepath.Join(a.root, "core", "mcp_server.py"))
	st.HasCore = err == nil
	_, err = os.Stat(filepath.Join(a.root, "working_place"))
	st.WorkingPlace = err == nil
	return st
}

// ChooseRoot opens a folder chooser to select the project root.
func (a *App) ChooseRoot() (string, error) {
	dir, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{Title: "选择 AI-R 项目根目录"})
	if err != nil || dir == "" {
		return "", err
	}
	if !pythonenv.ValidRoot(dir) {
		return "", errors.New("所选目录不是 AI-R 项目根目录（缺少 core/mcp_server.py）")
	}
	a.root = dir
	a.cfg.ProjectRoot = dir
	_, _ = settings.Save(dir, a.cfg)
	rpkg.SetCacheDir(filepath.Join(dir, settings.SettingsDirName, "cache"))
	return dir, nil
}

// ---------------------------------------------------------------------------
// Settings
// ---------------------------------------------------------------------------

func (a *App) GetSettings() settings.Settings { return a.cfg }

func (a *App) SaveSettings(s settings.Settings) (settings.Settings, error) {
	if s.ProjectRoot != "" && pythonenv.ValidRoot(s.ProjectRoot) && s.ProjectRoot != a.root {
		a.root = s.ProjectRoot
	}
	// keep existing token if left blank
	if strings.TrimSpace(s.MCPToken) == "" && a.cfg.MCPToken != "" {
		s.MCPToken = a.cfg.MCPToken
	}
	if strings.TrimSpace(s.RscriptPath) != strings.TrimSpace(a.cfg.RscriptPath) {
		rpkg.ClearLocalRVersionCache()
	}
	saved, err := settings.Save(a.root, s)
	if err != nil {
		return a.cfg, err
	}
	a.cfg = saved
	return saved, nil
}

func (a *App) GenerateToken() string {
	t := settings.NewToken()
	a.cfg.MCPToken = t
	_, _ = settings.Save(a.root, a.cfg)
	return t
}

// ---------------------------------------------------------------------------
// Files (working_place)
// ---------------------------------------------------------------------------

func (a *App) ListTasks() ([]files.Task, error) {
	return files.ListTasks(a.root)
}

func (a *App) ListDir(rel string) ([]files.Entry, error) {
	return files.ListDir(a.root, rel)
}

func (a *App) ReadText(rel string) (files.TextContent, error) {
	return files.ReadText(a.root, rel)
}

func (a *App) ReadImage(rel string) (files.ImageContent, error) {
	return files.ReadImage(a.root, rel)
}

func (a *App) CreateDir(parentRel, name string) (string, error) {
	return files.CreateDir(a.root, parentRel, name)
}

func (a *App) RenamePath(rel, newName string) (string, error) {
	return files.Rename(a.root, rel, newName)
}

func (a *App) DeletePath(rel string) error {
	return files.Delete(a.root, rel)
}

// ImportFile copies a file selected via dialog into destDirRel.
func (a *App) ImportFile(destDirRel string) (string, error) {
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{Title: "选择要导入的文件"})
	if err != nil || path == "" {
		return "", err
	}
	return files.ImportFile(a.root, path, destDirRel)
}

// OpenPath opens a file/folder with the system default application.
func (a *App) OpenPath(rel string) error {
	abs, err := workspace.ResolveInsideWorkingPlace(a.root, rel)
	if err != nil {
		return err
	}
	return openWithDefault(abs)
}

// RevealPath opens the file's parent folder in the file manager.
func (a *App) RevealPath(rel string) error {
	abs, err := workspace.ResolveInsideWorkingPlace(a.root, rel)
	if err != nil {
		return err
	}
	return revealInExplorer(abs)
}

func (a *App) AllScripts() ([]string, error) {
	return files.AllScripts(a.root)
}

// ---------------------------------------------------------------------------
// R runner
// ---------------------------------------------------------------------------

// RunScript runs an R script with live output streamed via the "r:output"
// event (payload: {"stream":"stdout|stderr","text":"..."}).
func (a *App) RunScript(scriptRel string, timeout int) runner.Result {
	res := runner.RunStream(a.root, scriptRel, timeout, a.cfg.RscriptPath, func(stream, text string) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "r:output", map[string]string{"stream": stream, "text": text})
		}
	})
	return res
}

// DetectR returns the resolved Rscript path or an error message.
func (a *App) DetectR() renv.Status {
	rpkg.ClearLocalRVersionCache()
	return renv.Detect(a.cfg.RscriptPath)
}

// InstallR runs winget to install R and streams log lines via "r:log".
func (a *App) InstallR() (renv.Status, error) {
	log := func(line string) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "r:log", line)
		}
	}
	if err := renv.InstallRViaWinget(log); err != nil {
		return renv.Detect(a.cfg.RscriptPath), err
	}
	return renv.Detect(a.cfg.RscriptPath), nil
}

// OpenRDownload opens the CRAN download page.
func (a *App) OpenRDownload() {
	if a.ctx != nil {
		wailsruntime.BrowserOpenURL(a.ctx, renv.DownloadURL)
	}
}

// ---------------------------------------------------------------------------
// R package manager & store
// ---------------------------------------------------------------------------

// GetPkgOptions returns built-in CRAN mirrors, search sources, categories, and cached local R version.
func (a *App) GetPkgOptions() map[string]any {
	return map[string]any{
		"mirrors":       rpkg.MirrorPresets(),
		"searchSources": rpkg.SearchSources(),
		"categories":    rpkg.Categories(),
		"localRVersion": rpkg.CachedLocalRVersion(a.cfg.RscriptPath),
	}
}

// ListInstalledPackages queries installed R packages via pure Base R.
func (a *App) ListInstalledPackages() ([]rpkg.InstalledPkg, error) {
	return rpkg.ListInstalled(a.cfg.RscriptPath)
}

// SearchPackages searches packages via the configured multi-platform strategy with pagination.
func (a *App) SearchPackages(query, category, searchSource string, page, pageSize int) (rpkg.SearchResult, error) {
	src := strings.TrimSpace(searchSource)
	if src == "" {
		src = a.cfg.PkgSearchSource
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	localRVer := rpkg.DetectLocalRVersion(a.cfg.RscriptPath)
	return rpkg.Search(ctx, query, category, src, a.cfg.CRANMirror, localRVer, page, pageSize)
}

// InstallPackage installs an R package and streams live log lines via "rpkg:log".
func (a *App) InstallPackage(pkgName, repoURL string) rpkg.OpResult {
	return a.pkgMgr.Install(a.cfg.RscriptPath, pkgName, a.cfg.CRANMirror, repoURL, func(stream, text string) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "rpkg:log", map[string]string{"stream": stream, "text": text})
		}
	})
}

// UninstallPackage removes a user-installed R package and streams logs via "rpkg:log".
func (a *App) UninstallPackage(pkgName, libPath string) rpkg.OpResult {
	return a.pkgMgr.Uninstall(a.cfg.RscriptPath, pkgName, libPath, func(stream, text string) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "rpkg:log", map[string]string{"stream": stream, "text": text})
		}
	})
}

// CancelPkgTask aborts the currently running install/uninstall task, if any.
func (a *App) CancelPkgTask() bool {
	return a.pkgMgr.Cancel()
}

// ChooseLocalPkgFile opens a native file dialog to pick a local R package archive.
func (a *App) ChooseLocalPkgFile() (string, error) {
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "选择本地 R 包文件",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "R 包文件 (*.zip;*.tar.gz;*.tgz)", Pattern: "*.zip;*.tar.gz;*.tgz"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	})
}

// InstallLocalPackage installs a local R package archive and streams logs via "rpkg:log".
func (a *App) InstallLocalPackage(filePath string) rpkg.OpResult {
	return a.pkgMgr.InstallLocal(a.cfg.RscriptPath, filePath, a.cfg.CRANMirror, func(stream, text string) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "rpkg:log", map[string]string{"stream": stream, "text": text})
		}
	})
}

// ---------------------------------------------------------------------------
// Python environment (for MCP only)
// ---------------------------------------------------------------------------

func (a *App) DetectPython() pythonenv.Status {
	return pythonenv.Detect(a.root, a.cfg.PythonPath)
}

// SetupVenv creates .venv and installs core requirements, pushing log lines via events.
func (a *App) SetupVenv() (pythonenv.Status, error) {
	log := func(line string) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "python:log", line)
		}
	}
	st := pythonenv.Detect(a.root, a.cfg.PythonPath)
	if err := pythonenv.SetupVenv(a.root, st.SystemPython, log); err != nil {
		return pythonenv.Detect(a.root, a.cfg.PythonPath), err
	}
	return pythonenv.Detect(a.root, a.cfg.PythonPath), nil
}

// InstallPython runs winget to install Python, then the user can call SetupVenv.
func (a *App) InstallPython() (pythonenv.Status, error) {
	log := func(line string) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "python:log", line)
		}
	}
	if err := pythonenv.InstallPythonViaWinget(log); err != nil {
		return pythonenv.Detect(a.root, a.cfg.PythonPath), err
	}
	return pythonenv.Detect(a.root, a.cfg.PythonPath), nil
}

// OpenPythonDownload opens the official Python download page in the browser.
func (a *App) OpenPythonDownload() {
	if a.ctx != nil {
		wailsruntime.BrowserOpenURL(a.ctx, pythonenv.PythonDownloadURL)
	}
}

// ---------------------------------------------------------------------------
// MCP service
// ---------------------------------------------------------------------------

func (a *App) MCPStatus() mcpservice.Status {
	return a.mcp.Status()
}

func (a *App) StartMCP() (mcpservice.Status, error) {
	st := pythonenv.Detect(a.root, a.cfg.PythonPath)
	py := st.VenvPython
	if !st.VenvReady {
		if strings.TrimSpace(a.cfg.PythonPath) != "" && pythonenv.ValidRoot(a.root) {
			// allow manual python override if it can import mcp
			if pythonenv.Detect(a.root, a.cfg.PythonPath).DepsOK {
				py = a.cfg.PythonPath
			}
		}
		if py == "" || !pythonenv.Detect(a.root, a.cfg.PythonPath).DepsOK {
			return a.mcp.Status(), errors.New("Python 环境未就绪：请先创建 .venv 并安装 core/requirements.txt（接入页面提供一键引导）")
		}
	}
	port := a.cfg.MCPPort
	if port <= 0 {
		port = 8765
	}
	host := "127.0.0.1"
	// The GUI always hosts the HTTP MCP service (regardless of the transport
	// shown in client configs), so a bearer token is always generated.
	token := a.cfg.MCPToken
	if token == "" {
		token = settings.NewToken()
		a.cfg.MCPToken = token
		_, _ = settings.Save(a.root, a.cfg)
	}
	if err := a.mcp.Start(a.root, py, host, port, token); err != nil {
		return a.mcp.Status(), err
	}
	return a.mcp.Status(), nil
}

func (a *App) StopMCP() mcpservice.Status {
	_ = a.mcp.Stop()
	return a.mcp.Status()
}

// ---------------------------------------------------------------------------
// Config snippets & prompts
// ---------------------------------------------------------------------------

func (a *App) clientArgs() mcpservice.ClientConfigArgs {
	st := pythonenv.Detect(a.root, a.cfg.PythonPath)
	py := st.VenvPython
	if py == "" {
		py = st.SystemPython
	}
	return mcpservice.ClientConfigArgs{
		Root:      a.root,
		Python:    py,
		Transport: a.cfg.MCPTransport,
		Host:      "127.0.0.1",
		Port:      a.cfg.MCPPort,
		Token:     a.cfg.MCPToken,
	}
}

// GenerateClientConfig returns a JSON config snippet for the current transport.
func (a *App) GenerateClientConfig() string {
	args := a.clientArgs()
	if a.cfg.MCPTransport == "streamable-http" {
		return mcpservice.StreamableHTTPConfig(args)
	}
	return mcpservice.GenericStdioConfig(args)
}

// GetAgentPrompt returns the paste-into-agent prompt.
func (a *App) GetAgentPrompt() string {
	return mcpservice.AgentPrompt(a.clientArgs())
}

// ---------------------------------------------------------------------------
// Prompt generator (预置工作提示词生成器)
// ---------------------------------------------------------------------------

// PromptOptions returns the preset output labels and analysis presets.
func (a *App) PromptOptions() map[string]any {
	return map[string]any{
		"outputs":  promptgen.RecommendedOutputs(),
		"analysis": promptgen.AnalysisPresets(),
	}
}

// BuildPrompt generates the Chinese working prompt for the given request.
func (a *App) BuildPrompt(req promptgen.Request) string {
	return promptgen.Build(req)
}

// ---------------------------------------------------------------------------
// Updater (GitHub Releases)
// ---------------------------------------------------------------------------

// CheckUpdate queries the latest GitHub release for the configured repo.
func (a *App) CheckUpdate() updater.Status {
	return updater.Check(a.cfg.UpdateOwner, a.cfg.UpdateRepo)
}

// DownloadUpdate downloads the release asset into a temp file and returns its
// path. Progress is emitted as "update:progress" events (received, total).
func (a *App) DownloadUpdate(url string) (string, error) {
	ctx, cancel := context.WithCancel(context.Background())
	a.dlMu.Lock()
	if a.dlCancel != nil {
		a.dlCancel()
	}
	a.dlCancel = cancel
	a.dlMu.Unlock()
	defer func() {
		a.dlMu.Lock()
		a.dlCancel = nil
		a.dlMu.Unlock()
		cancel()
	}()

	path, err := updater.DownloadWithContext(ctx, url, func(received, total int64) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "update:progress", map[string]int64{
				"received": received,
				"total":    total,
			})
		}
	})
	if err != nil {
		return "", err
	}
	return path, nil
}

// CancelUpdateDownload aborts an in-flight update download if one is running.
func (a *App) CancelUpdateDownload() {
	a.dlMu.Lock()
	cancel := a.dlCancel
	a.dlMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ApplyUpdate swaps the downloaded exe in and restarts the app.
// The frontend should call ExitApp-like flow right after this returns.
func (a *App) ApplyUpdate(downloadedFile string) error {
	if err := updater.Apply(downloadedFile); err != nil {
		return err
	}
	// Stop MCP service and quit so the helper can replace the exe.
	a.quitting.Store(true)
	_ = a.mcp.Stop()
	if a.tr != nil {
		a.tr.Stop()
	}
	go func() {
		if a.ctx != nil {
			wailsruntime.Quit(a.ctx)
		}
	}()
	return nil
}

// OpenReleasePage opens the latest release page in the default browser.
func (a *App) OpenReleasePage(url string) {
	url = strings.TrimSpace(url)
	if url == "" {
		owner := strings.TrimSpace(a.cfg.UpdateOwner)
		if owner == "" {
			owner = updater.DefaultOwner
		}
		repo := strings.TrimSpace(a.cfg.UpdateRepo)
		if repo == "" {
			repo = updater.DefaultRepo
		}
		url = fmt.Sprintf("https://github.com/%s/%s/releases", owner, repo)
	}
	if a.ctx != nil {
		wailsruntime.BrowserOpenURL(a.ctx, url)
	}
}

// ---------------------------------------------------------------------------
// Small utilities
// ---------------------------------------------------------------------------

// CopyText copies text to the system clipboard.
func (a *App) CopyText(text string) bool {
	if a.ctx == nil {
		return false
	}
	return wailsruntime.ClipboardSetText(a.ctx, text) == nil
}

// OpenURL opens an external URL in the default browser.
func (a *App) OpenURL(url string) {
	if a.ctx != nil {
		wailsruntime.BrowserOpenURL(a.ctx, url)
	}
}

// ---------------------------------------------------------------------------
// Close dialog actions
// ---------------------------------------------------------------------------

// MinimizeWindow minimizes the window (MCP service keeps running).
func (a *App) MinimizeWindow() {
	if a.ctx != nil {
		wailsruntime.WindowMinimise(a.ctx)
	}
}

// HideWindowToTray hides the window without stopping the MCP service. The app
// stays alive (and the MCP server keeps serving) until fully exited.
func (a *App) HideWindowToTray() {
	if a.ctx != nil {
		wailsruntime.WindowHide(a.ctx)
	}
	if a.tr != nil {
		a.tr.Notify("AI-R", "AI-R 仍在后台运行（MCP 服务未关闭），点击托盘图标可恢复窗口。")
	}
}

// CloseUIOnly exits the desktop UI without stopping the background MCP service.
// Next launch automatically re-attaches via .ai-r/mcp.pid.
func (a *App) CloseUIOnly() {
	a.quitting.Store(true)
	if a.tr != nil {
		a.tr.Stop()
	}
	if a.ctx != nil {
		wailsruntime.Quit(a.ctx)
	}
}

// ExitApp stops the MCP service and quits the application fully.
func (a *App) ExitApp() {
	a.quitting.Store(true)
	if a.tr != nil {
		a.tr.Stop()
	}
	_ = a.mcp.Stop()
	if a.ctx != nil {
		wailsruntime.Quit(a.ctx)
	}
}

// ShowWindow restores the window if it was hidden.
func (a *App) ShowWindow() {
	if a.ctx != nil {
		wailsruntime.WindowShow(a.ctx)
		wailsruntime.WindowUnminimise(a.ctx)
	}
}

// ---------------------------------------------------------------------------
// Platform helpers
// ---------------------------------------------------------------------------

func openWithDefault(abs string) error {
	switch runtime.GOOS {
	case "windows":
		// rundll32/explorer start without a console window
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			return exec.Command("explorer", abs).Start()
		}
		c := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", abs)
		winproc.HideWindow(c)
		return c.Start()
	case "darwin":
		return exec.Command("open", abs).Start()
	default:
		return exec.Command("xdg-open", abs).Start()
	}
}

func revealInExplorer(abs string) error {
	info, err := os.Stat(abs)
	if err == nil && !info.IsDir() {
		// select file in explorer
		if runtime.GOOS == "windows" {
			return exec.Command("explorer", "/select,"+abs).Start()
		}
		abs = filepath.Dir(abs)
	}
	return openWithDefault(abs)
}
