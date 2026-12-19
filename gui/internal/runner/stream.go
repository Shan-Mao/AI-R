package runner

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"time"

	"air-gui/internal/winproc"
	"air-gui/internal/workspace"
)

// LineCallback receives output lines as they are produced.
// stream is "stdout" or "stderr".
type LineCallback func(stream, text string)

// RunStream behaves like Run but invokes onLine for every output line as soon
// as it is emitted (used by the GUI terminal view). The final Result keeps the
// complete stdout/stderr as well.
func RunStream(root, scriptRel string, timeout int, rscriptOverride string, onLine LineCallback) Result {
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
	// force line-buffered-ish R output for live streaming
	cmd.Env = append(cmd.Env, "R_UNBUFFERED_STDOUT=1")
	var stdout, stderr bytes.Buffer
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
	configureProcessTree(cmd)

	if err := cmd.Start(); err != nil {
		res.Error = "无法启动 Rscript: " + err.Error()
		return res
	}
	started := time.Now()
	doneScan := make(chan struct{}, 2)
	scan := func(stream string, r io.Reader, buf *bytes.Buffer) {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 16*1024), 1024*1024)
		for sc.Scan() {
			line := sc.Text()
			buf.WriteString(line)
			buf.WriteByte('\n')
			if onLine != nil {
				onLine(stream, line)
			}
		}
		doneScan <- struct{}{}
	}
	go scan("stdout", outPipe, &stdout)
	go scan("stderr", errPipe, &stderr)

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	finish := func(timedOut bool) Result {
		// give the scanners a moment to drain remaining buffered output
		deadline := time.After(2 * time.Second)
		for i := 0; i < 2; i++ {
			select {
			case <-doneScan:
			case <-deadline:
				i = 2
			}
		}
		res.DurationMS = time.Since(started).Milliseconds()
		res.Stdout = stdout.String()
		res.Stderr = stderr.String()
		if timedOut {
			res.TimedOut = true
			res.Error = "运行超时，已终止 R 进程"
		}
		return res
	}

	select {
	case err := <-waitCh:
		res = finish(false)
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
		case <-waitCh:
		case <-time.After(10 * time.Second):
		}
		return finish(true)
	}
}
