package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func findRscript(t *testing.T) string {
	t.Helper()
	p, err := ResolveRscript("")
	if err != nil {
		t.Skip("Rscript not available on this machine: " + err.Error())
	}
	return p
}

func TestRunScriptChinesePath(t *testing.T) {
	findRscript(t)
	root := t.TempDir()
	dir := filepath.Join(root, "working_place", "task(中文 路径)")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "test(中文 路径).R")
	code := "cat('你好 AI-R\\n'); cat('cwd=', getwd(), '\\n'); cat('home=', Sys.getenv('AI_R_HOME'), '\\n')\n"
	if err := os.WriteFile(script, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	res := Run(root, "working_place/task(中文 路径)/test(中文 路径).R", 60, "")
	if !res.OK || res.ExitCode != 0 {
		t.Fatalf("run failed: %+v", res)
	}
	if !strings.Contains(res.Stdout, "你好 AI-R") {
		t.Fatalf("stdout=%q", res.Stdout)
	}
	if res.Stderr != "" {
		t.Fatalf("unexpected stderr (locale warning?): %q", res.Stderr)
	}
	if !strings.Contains(strings.ToLower(res.Stdout), strings.ToLower(root)) {
		t.Fatalf("AI_R_HOME %q not found in stdout: %q", root, res.Stdout)
	}
}

func TestTraversalRejected(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{"../outside.R", `C:\Windows\win.ini`, filepath.Join(root, "..", "x.R")} {
		res := Run(root, bad, 10, "")
		if res.OK || res.Error == "" {
			t.Errorf("expected rejection for %q: %+v", bad, res)
		}
	}
}

func TestTimeout(t *testing.T) {
	findRscript(t)
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "working_place"), 0o755)
	script := filepath.Join(root, "working_place", "sleep.R")
	_ = os.WriteFile(script, []byte("cat('start\\n'); Sys.sleep(30); cat('never')\n"), 0o644)
	start := time.Now()
	res := Run(root, "working_place/sleep.R", 1, "")
	elapsed := time.Since(start)
	if !res.TimedOut {
		t.Fatalf("expected timeout: %+v", res)
	}
	if elapsed > 10*time.Second {
		t.Fatalf("timeout took too long: %s", elapsed)
	}
}

func TestNonZeroExit(t *testing.T) {
	findRscript(t)
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "working_place"), 0o755)
	script := filepath.Join(root, "working_place", "fail.R")
	_ = os.WriteFile(script, []byte("stop('boom')\n"), 0o644)
	res := Run(root, "working_place/fail.R", 30, "")
	if res.OK || res.ExitCode == 0 || !strings.Contains(res.Stderr, "boom") {
		t.Fatalf("unexpected: %+v", res)
	}
}

func TestMissingScript(t *testing.T) {
	root := t.TempDir()
	res := Run(root, "working_place/nope.R", 10, "")
	if res.OK || res.Error == "" {
		t.Fatalf("expected error: %+v", res)
	}
}

func TestResolveRscriptOverride(t *testing.T) {
	p, err := ResolveRscript(`C:\some\custom\Rscript.exe`)
	if err != nil || p != `C:\some\custom\Rscript.exe` {
		t.Fatalf("override failed: %q %v", p, err)
	}
}
