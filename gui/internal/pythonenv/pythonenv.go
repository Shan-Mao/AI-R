// Package pythonenv detects the Python interpreter and .venv needed by the
// MCP server, and can guide the user through installing Python / creating the
// venv. The GUI itself never needs Python.
package pythonenv

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"air-gui/internal/winproc"
	"air-gui/internal/workspace"
)

// Status describes the Python environment for MCP.
type Status struct {
	VenvPython   string `json:"venvPython"`
	VenvExists   bool   `json:"venvExists"`
	SystemPython string `json:"systemPython"`
	SystemOK     bool   `json:"systemOk"`
	VenvReady    bool   `json:"venvReady"` // venv exists and can import mcp
	DepsOK       bool   `json:"depsOk"`    // mcp importable (in venv or system)
	Message      string `json:"message"`
}

func venvPythonPath(root string) string {
	if runtime.GOOS == "windows" {
		// Prefer pythonw.exe: it is a GUI-subsystem binary and never allocates a
		// console window even if a child process is launched detached.
		pw := filepath.Join(root, ".venv", "Scripts", "pythonw.exe")
		if _, err := os.Stat(pw); err == nil {
			return pw
		}
		return filepath.Join(root, ".venv", "Scripts", "python.exe")
	}
	return filepath.Join(root, ".venv", "bin", "python")
}

// Detect inspects the environment. override honors settings.pythonPath.
func Detect(root, override string) Status {
	st := Status{}
	venv := venvPythonPath(root)
	if _, err := os.Stat(venv); err == nil {
		st.VenvPython = venv
		st.VenvExists = true
		if canImportMCP(venv) {
			st.VenvReady = true
			st.DepsOK = true
		}
	}
	// system python
	if p := strings.TrimSpace(override); p != "" {
		if _, err := os.Stat(p); err == nil {
			st.SystemPython = p
			st.SystemOK = true
		}
	}
	if st.SystemPython == "" {
		for _, name := range []string{"python", "python3", "py"} {
			if p, err := exec.LookPath(name); err == nil {
				c := exec.Command(p, "--version")
				winproc.HideWindow(c)
				if out, err := c.Output(); err == nil && strings.Contains(string(out), "Python") {
					st.SystemPython = p
					st.SystemOK = true
					break
				}
			}
		}
	}
	if !st.DepsOK && st.VenvExists {
		st.Message = "已找到 .venv，但其中缺少 mcp 依赖，需要重新安装依赖"
	} else if !st.VenvExists {
		if st.SystemOK {
			st.Message = "未找到 .venv，可使用本机 Python 一键创建并安装依赖"
		} else {
			st.Message = "未找到 Python 与 .venv，需要先安装 Python 再创建 .venv"
		}
	} else if st.VenvReady {
		st.Message = "Python 环境就绪"
	}
	return st
}

func canImportMCP(py string) bool {
	cmd := exec.Command(py, "-c", "import mcp, uvicorn; print('ok')")
	winproc.HideWindow(cmd)
	cmd.Env = cleanEnv()
	out, err := cmd.CombinedOutput()
	return err == nil && strings.Contains(string(out), "ok")
}

func cleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		u := strings.ToUpper(kv)
		if strings.HasPrefix(u, "LC_CTYPE=") || strings.HasPrefix(u, "LC_ALL=") || strings.HasPrefix(u, "LANG=") {
			continue
		}
		env = append(env, kv)
	}
	return env
}

// SetupVenv creates .venv (using system python) and installs core requirements.
// log is called with progress lines.
func SetupVenv(root, systemPython string, log func(string)) error {
	if strings.TrimSpace(systemPython) == "" {
		return errors.New("未找到可用的 Python，请先安装 Python")
	}
	venvDir := filepath.Join(root, ".venv")
	venv := venvPythonPath(root)
	if _, err := os.Stat(venv); err != nil {
		log("正在创建虚拟环境 .venv ...")
		cmd := exec.Command(systemPython, "-m", "venv", venvDir)
		winproc.HideWindow(cmd)
		cmd.Dir = root
		cmd.Env = cleanEnv()
		out, err := cmd.CombinedOutput()
		log(string(out))
		if err != nil {
			return errors.New("创建 .venv 失败: " + err.Error())
		}
	}
	req := filepath.Join(root, "core", "requirements.txt")
	log("正在安装依赖 core/requirements.txt ...")
	cmd := exec.Command(venv, "-m", "pip", "install", "-r", req)
	winproc.HideWindow(cmd)
	cmd.Dir = root
	cmd.Env = cleanEnv()
	out, err := cmd.CombinedOutput()
	log(string(out))
	if err != nil {
		return errors.New("安装依赖失败: " + err.Error())
	}
	if !canImportMCP(venv) {
		return errors.New("依赖安装完成，但检测 mcp 导入失败")
	}
	log("Python 环境准备完成。")
	return nil
}

// InstallPythonViaWinget runs `winget install -e --id Python.Python.3.12` and
// streams output lines to log. Returns the winget exit error if any.
func InstallPythonViaWinget(log func(string)) error {
	winget, err := exec.LookPath("winget")
	if err != nil {
		return errors.New("未找到 winget，无法自动安装 Python，请手动到 python.org 下载安装")
	}
	cmd := exec.Command(winget, "install", "-e", "--id", "Python.Python.3.12", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity")
	winproc.HideWindow(cmd)
	cmd.Env = cleanEnv()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go streamLines(stdout, log)
	go streamLines(stderr, log)
	return cmd.Wait()
}

func streamLines(r io.Reader, log func(string)) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		log(sc.Text())
	}
}

// PythonDownloadURL is the official Python downloads page.
const PythonDownloadURL = "https://www.python.org/downloads/windows/"

// MCPModulePath returns core/mcp_server.py path for the given root.
func MCPModulePath(root string) string {
	return filepath.Join(root, "core", "mcp_server.py")
}

// EnsureWorkingPlace creates working_place if missing (used by workspace checks).
func EnsureWorkingPlace(root string) error {
	return os.MkdirAll(filepath.Join(root, "working_place"), 0o755)
}

// ValidRoot reports whether root looks usable (contains core/mcp_server.py).
func ValidRoot(root string) bool {
	if root == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(root, "core", "mcp_server.py"))
	return err == nil
}

var _ = workspace.FindRoot
