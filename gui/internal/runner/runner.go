// Package runner executes R scripts for the GUI, mirroring the behaviour of
// core/r_runner.py: Rscript lookup (RSCRIPT_PATH -> PATH), cwd = project root,
// AI_R_HOME exported, timeout with process-tree kill, structured result.
package runner

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"air-gui/internal/winproc"
	"air-gui/internal/workspace"
)

const DefaultTimeout = 300

// Result is the structured outcome of one R run.
type Result struct {
	OK         bool   `json:"ok"`
	ExitCode   int    `json:"exitCode"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	TimedOut   bool   `json:"timedOut"`
	DurationMS int64  `json:"durationMs"`
	ScriptPath string `json:"scriptPath"`
	CWD        string `json:"cwd"`
	Error      string `json:"error"`
}

// ResolveRscript returns the Rscript executable to use.
func ResolveRscript(override string) (string, error) {
	if s := strings.TrimSpace(override); s != "" {
		return s, nil
	}
	if s := strings.TrimSpace(os.Getenv("RSCRIPT_PATH")); s != "" {
		return s, nil
	}
	if p, err := exec.LookPath("Rscript"); err == nil {
		return p, nil
	}
	// common Windows install locations when PATH is incomplete (GUI launched from Explorer)
	candidates := []string{
		`C:\Program Files\R\R-4.6.1\bin\Rscript.exe`,
		`C:\Program Files\R\R-4.5.0\bin\Rscript.exe`,
		`C:\Program Files\R\R-4.4.0\bin\Rscript.exe`,
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	// scan C:\Program Files\R\R-*
	if m, _ := filepath.Glob(`C:\Program Files\R\R-*\bin\Rscript.exe`); len(m) > 0 {
		return m[len(m)-1], nil
	}
	return "", errors.New("找不到 Rscript：请把 R 的 bin 目录加入 PATH，或在设置中指定 Rscript 路径")
}

// buildEnv returns the child environment. LC_CTYPE/LC_ALL/LANG are removed to
// avoid R's "Setting LC_CTYPE=C.UTF-8 failed" warning on Windows, and AI_R_HOME
// is exported for scripts.
func buildEnv(root string) []string {
	var env []string
	for _, kv := range os.Environ() {
		upper := strings.ToUpper(kv)
		if strings.HasPrefix(upper, "LC_CTYPE=") || strings.HasPrefix(upper, "LC_ALL=") || strings.HasPrefix(upper, "LANG=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "AI_R_HOME="+root)
	return env
}

// Run executes scriptRel (relative to root or absolute inside root) with the
// given timeout in seconds (<=0 means DefaultTimeout).
func Run(root, scriptRel string, timeout int, rscriptOverride string) Result {
	res := Result{ScriptPath: scriptRel, CWD: root}
	abs, err := workspace.ResolveInside(root, scriptRel)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	info, err := os.Stat(abs)
	if err != nil {
		res.Error = "R 脚本不存在: " + abs
		return res
	}
	if info.IsDir() {
		res.Error = "不是文件: " + abs
		return res
	}
	res.ScriptPath = workspace.ToRel(root, abs)

	rscript, err := ResolveRscript(rscriptOverride)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	cmd := exec.Command(rscript, abs)
	winproc.HideWindow(cmd)
	cmd.Dir = root
	cmd.Env = buildEnv(root)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// ensure the process-tree settings (Windows: new process group, hidden console)
	configureProcessTree(cmd)

	if err := cmd.Start(); err != nil {
		res.Error = "无法启动 Rscript: " + err.Error()
		return res
	}
	started := time.Now()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		res.DurationMS = time.Since(started).Milliseconds()
		res.Stdout = stdout.String()
		res.Stderr = stderr.String()
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				res.ExitCode = exitErr.ExitCode()
				res.OK = res.ExitCode == 0
				return res
			}
			res.Error = "无法启动 Rscript: " + err.Error()
			return res
		}
		res.OK = true
		return res
	case <-time.After(time.Duration(timeout) * time.Second):
		killTree(cmd)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
		res.DurationMS = time.Since(started).Milliseconds()
		res.Stdout = stdout.String()
		res.Stderr = stderr.String()
		res.TimedOut = true
		res.Error = "运行超时，已终止 R 进程"
		return res
	}
}

// configureProcessTree is defined per platform in proc_windows.go / proc_other.go.
