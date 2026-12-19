// Package mcpservice manages the MCP server process for streamable-http mode
// and builds client configuration snippets / agent prompts.
package mcpservice

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"air-gui/internal/pythonenv"
)

// Service supervises an HTTP MCP server child process.
type Service struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	root     string
	port     int
	token    string
	logs     []string
	running  bool
	lastErr  string
	started  time.Time
}

func New() *Service { return &Service{} }

func (s *Service) appendLog(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append(s.logs, line)
	if len(s.logs) > 500 {
		s.logs = s.logs[len(s.logs)-500:]
	}
}

// Status returns a snapshot for the UI.
type Status struct {
	Running   bool     `json:"running"`
	Port      int      `json:"port"`
	Token     string   `json:"token"`
	URL       string   `json:"url"`
	Logs      []string `json:"logs"`
	LastError string   `json:"lastError"`
	UptimeSec int64    `json:"uptimeSec"`
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{Running: s.running, Port: s.port, Token: s.token, Logs: append([]string{}, s.logs...), LastError: s.lastErr}
	if s.port > 0 {
		st.URL = fmt.Sprintf("http://127.0.0.1:%d/mcp", s.port)
	}
	if s.running && !s.started.IsZero() {
		st.UptimeSec = int64(time.Since(s.started).Seconds())
	}
	return st
}

// Start launches core/mcp_server.py --transport streamable-http.
func (s *Service) Start(root, python, host string, port int, token string) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return errors.New("MCP 服务已在运行")
	}
	if port <= 0 || port > 65535 {
		port = 8765
	}
	if strings.TrimSpace(host) == "" {
		host = "127.0.0.1"
	}
	s.mu.Unlock()

	if strings.TrimSpace(python) == "" {
		return errors.New("未配置 Python（.venv 或系统 Python），请先在接入页面安装/创建环境")
	}
	script := pythonenv.MCPModulePath(root)
	if _, err := os.Stat(script); err != nil {
		return errors.New("找不到 core/mcp_server.py，请检查项目根目录")
	}
	cmd := exec.Command(python, script, "--transport", "streamable-http", "--host", host, "--port", fmt.Sprintf("%d", port))
	cmd.Dir = root
	env := os.Environ()
	env = append(env, "AI_R_HOME="+root)
	if strings.TrimSpace(token) != "" {
		env = append(env, "AI_R_TOKEN="+token)
	}
	cmd.Env = env
	hideWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return errors.New("启动 MCP 服务失败: " + err.Error())
	}
	s.mu.Lock()
	s.cmd = cmd
	s.root = root
	s.port = port
	s.token = token
	s.logs = nil
	s.lastErr = ""
	s.running = true
	s.started = time.Now()
	s.mu.Unlock()

	go s.pump(stdout)
	go s.pump(stderr)
	go func() {
		err := cmd.Wait()
		s.mu.Lock()
		s.running = false
		s.cmd = nil
		if err != nil {
			s.lastErr = "服务已退出: " + err.Error()
		}
		s.mu.Unlock()
	}()
	return nil
}

func (s *Service) pump(r io.ReadCloser) {
	defer r.Close()
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 32*1024), 1024*1024)
	for sc.Scan() {
		s.appendLog(sc.Text())
	}
}

// Stop terminates the MCP server process tree.
func (s *Service) Stop() error {
	s.mu.Lock()
	cmd := s.cmd
	if cmd == nil || cmd.Process == nil {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	killProcessTree(cmd.Process.Pid)
	return nil
}

// WaitPort waits until the HTTP endpoint accepts TCP connections (for tests).
func (s *Service) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// ---------------------------------------------------------------------------
// Configuration snippets and agent prompt
// ---------------------------------------------------------------------------

// ClientConfigArgs describes everything needed to build snippets.
type ClientConfigArgs struct {
	Root      string
	Python    string
	Transport string // stdio | streamable-http
	Host      string
	Port      int
	Token     string
}

func slash(p string) string { return filepath.ToSlash(p) }

// GenericStdioConfig returns a generic MCP client JSON for stdio mode.
func GenericStdioConfig(a ClientConfigArgs) string {
	root := slash(a.Root)
	py := slash(a.Python)
	if py == "" {
		py = root + "/.venv/Scripts/python.exe"
		if runtime.GOOS != "windows" {
			py = root + "/.venv/bin/python"
		}
	}
	script := root + "/core/mcp_server.py"
	return fmt.Sprintf(`{
  "mcpServers": {
    "AI-R": {
      "type": "stdio",
      "command": %q,
      "args": [%q],
      "env": {
        "AI_R_HOME": %q
      }
    }
  }
}`, py, script, root)
}

// StreamableHTTPConfig returns a generic MCP client JSON for HTTP mode.
func StreamableHTTPConfig(a ClientConfigArgs) string {
	port := a.Port
	if port <= 0 {
		port = 8765
	}
	host := a.Host
	if host == "" {
		host = "127.0.0.1"
	}
	url := fmt.Sprintf("http://%s:%d/mcp", host, port)
	if strings.TrimSpace(a.Token) != "" {
		return fmt.Sprintf(`{
  "mcpServers": {
    "AI-R": {
      "type": "streamable-http",
      "url": %q,
      "headers": {
        "Authorization": "Bearer %s"
      }
    }
  }
}`, url, a.Token)
	}
	return fmt.Sprintf(`{
  "mcpServers": {
    "AI-R": {
      "type": "streamable-http",
      "url": %q
    }
  }
}`, url)
}

// AgentPrompt returns a short Chinese instruction a user can paste into any
// agent chat to make it use the AI-R MCP tools.
func AgentPrompt(a ClientConfigArgs) string {
	root := slash(a.Root)
	transportLine := "stdio（本地客户端自动拉起）"
	if a.Transport == "streamable-http" {
		port := a.Port
		if port <= 0 {
			port = 8765
		}
		host := a.Host
		if host == "" {
			host = "127.0.0.1"
		}
		transportLine = fmt.Sprintf("streamable-http，地址 http://%s:%d/mcp", host, port)
		if strings.TrimSpace(a.Token) != "" {
			transportLine += "，请求头 Authorization: Bearer <token>（见配置）"
		}
	}
	return fmt.Sprintf(`你正在接入 AI-R 工作区（项目根目录：%s）。
请先阅读 %s/AGENTS.md 了解完整工作约定；如果无法读取文件，请按以下要点工作：

- 用 MCP 工具 run_r(script_path, timeout=300) 运行 R 脚本；script_path 相对项目根目录（例如 "working_place/<任务>/<脚本>.R"），项目外路径会被拒绝。
- 用 MCP 工具 list_tasks() 查看 working_place/ 下的现有任务与文件。
- 任务归档规则：一个任务 = working_place/<文件主名>/ 一个子文件夹，源文件、R 脚本、全部产出放在同一子文件夹；新任务脚本不要写死绝对路径，用相对路径或 Sys.getenv("AI_R_HOME")。
- 既有历史目录（materail_list、P020261109323821273144(CPI)、卫生系统人员统计）保持原样，不要改名或移动。

MCP 传输方式：%s。`, root, root, transportLine)
}
