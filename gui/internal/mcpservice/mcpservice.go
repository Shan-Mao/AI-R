// Package mcpservice manages the MCP server process for streamable-http mode
// and builds client configuration snippets / agent prompts.
package mcpservice

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"air-gui/internal/pythonenv"
)

// pidFile is <root>/.ai-r/mcp.pid — remembers the detached MCP server so a
// restarted GUI can take it over instead of failing with "port in use".
type pidInfo struct {
	PID   int    `json:"pid"`
	Port  int    `json:"port"`
	Token string `json:"token"`
	Root  string `json:"root"`
	Since string `json:"since"`
}

func pidFilePath(root string) string {
	return filepath.Join(root, ".ai-r", "mcp.pid")
}

func writePidFile(root string, info pidInfo) error {
	dir := filepath.Join(root, ".ai-r")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(pidFilePath(root), data, 0o644)
}

func readPidFile(root string) (pidInfo, bool) {
	data, err := os.ReadFile(pidFilePath(root))
	if err != nil {
		return pidInfo{}, false
	}
	var info pidInfo
	if err := json.Unmarshal(data, &info); err != nil || info.PID <= 0 {
		return pidInfo{}, false
	}
	return info, true
}

func removePidFile(root string) {
	_ = os.Remove(pidFilePath(root))
}

// Service supervises an HTTP MCP server child process.
type Service struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	root     string
	port     int
	token    string
	pid      int
	attached bool // process was started by a previous GUI run and taken over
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
	Attached  bool     `json:"attached"` // true = taken over from a previous run
	PID       int      `json:"pid"`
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
	st := Status{
		Running:   s.running,
		Attached:  s.attached,
		PID:       s.pid,
		Port:      s.port,
		Token:     s.token,
		Logs:      append([]string{}, s.logs...),
		LastError: s.lastErr,
	}
	if s.port > 0 {
		st.URL = fmt.Sprintf("http://127.0.0.1:%d/mcp", s.port)
	}
	if s.running && !s.started.IsZero() {
		st.UptimeSec = int64(time.Since(s.started).Seconds())
	}
	return st
}

// Attach checks for a previously detached MCP server (pid file + live
// process / responding port) and adopts it. Returns true when attached.
func (s *Service) Attach(root string, pingTimeout time.Duration) bool {
	info, ok := readPidFile(root)
	if !ok {
		return false
	}
	if !processAlive(info.PID) {
		removePidFile(root)
		return false
	}
	// optional quick health check of the port (any HTTP answer counts)
	if info.Port > 0 {
		client := &http.Client{Timeout: pingTimeout}
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/mcp", info.Port), nil)
		if info.Token != "" {
			req.Header.Set("Authorization", "Bearer "+info.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			// process exists but port not answering: treat as dead
			removePidFile(root)
			return false
		}
		resp.Body.Close()
	}
	s.mu.Lock()
	s.root = root
	s.port = info.Port
	s.token = info.Token
	s.pid = info.PID
	s.attached = true
	s.running = true
	s.started = time.Now()
	s.lastErr = ""
	s.logs = []string{fmt.Sprintf("已接管上次运行中的 MCP 服务 (PID %d, 端口 %d)", info.PID, info.Port)}
	s.mu.Unlock()
	go s.watchAttached(info.PID)
	return true
}

// watchAttached polls the adopted PID and clears running state when it exits.
func (s *Service) watchAttached(pid int) {
	for {
		time.Sleep(2 * time.Second)
		if !processAlive(pid) {
			s.mu.Lock()
			if s.attached && s.pid == pid {
				s.running = false
				s.attached = false
				s.pid = 0
			}
			s.mu.Unlock()
			if s.root != "" {
				removePidFile(s.root)
			}
			return
		}
	}
}

// Start launches core/mcp_server.py --transport streamable-http as a detached
// process (own process group / session where supported) and records its PID in
// .ai-r/mcp.pid so a later GUI run can adopt it.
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
		return errors.New("未配置 Python（.venv 或系统 Python），请先在设置的环境设置中安装/创建环境")
	}
	script := pythonenv.MCPModulePath(root)
	if _, err := os.Stat(script); err != nil {
		return errors.New("找不到 core/mcp_server.py，请检查项目根目录")
	}

	// If a detached server is already alive, adopt it instead of failing.
	if s.Attach(root, 400*time.Millisecond) {
		return nil
	}

	// If the port is busy by something else, report clearly.
	if portInUse(host, port) {
		return fmt.Errorf("端口 %d 已被占用，请在设置中更换 MCP 端口", port)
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
	// detach from the GUI's process group so "close UI only" leaves it running
	detachProcess(cmd)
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
	pid := cmd.Process.Pid
	_ = writePidFile(root, pidInfo{
		PID:   pid,
		Port:  port,
		Token: token,
		Root:  root,
		Since: time.Now().Format(time.RFC3339),
	})
	s.mu.Lock()
	s.cmd = cmd
	s.root = root
	s.port = port
	s.token = token
	s.pid = pid
	s.attached = false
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
		s.pid = 0
		if err != nil {
			s.lastErr = "服务已退出: " + err.Error()
		}
		s.mu.Unlock()
		removePidFile(root)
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

// Stop terminates the MCP server process tree (owned or adopted).
func (s *Service) Stop() error {
	s.mu.Lock()
	cmd := s.cmd
	pid := s.pid
	root := s.root
	s.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		killProcessTree(cmd.Process.Pid)
	} else if pid > 0 {
		killProcessTree(pid)
	}
	if root != "" {
		removePidFile(root)
	}
	s.mu.Lock()
	s.running = false
	s.attached = false
	s.pid = 0
	s.cmd = nil
	s.mu.Unlock()
	return nil
}

// Running reports whether the service is running or adopted.
func (s *Service) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func portInUse(host string, port int) bool {
	c, err := netDialTimeout(host, port, 300*time.Millisecond)
	if err == nil {
		c.Close()
		return true
	}
	return false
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

var _ = strconv.Itoa
