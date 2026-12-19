package mcpservice

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPidFileRoundTrip(t *testing.T) {
	root := t.TempDir()
	info := pidInfo{PID: os.Getpid(), Port: 8765, Token: "tok", Root: root}
	if err := writePidFile(root, info); err != nil {
		t.Fatal(err)
	}
	got, ok := readPidFile(root)
	if !ok || got.PID != info.PID || got.Port != 8765 || got.Token != "tok" {
		t.Fatalf("unexpected: %+v ok=%v", got, ok)
	}
	removePidFile(root)
	if _, ok := readPidFile(root); ok {
		t.Fatal("pid file should be gone")
	}
}

func TestAttachDeadPidCleansUp(t *testing.T) {
	root := t.TempDir()
	_ = writePidFile(root, pidInfo{PID: 999999, Port: 1, Token: "x", Root: root})
	svc := New()
	if svc.Attach(root, 100*time.Millisecond) {
		t.Fatal("should not attach to dead pid")
	}
	if _, err := os.Stat(filepath.Join(root, ".ai-r", "mcp.pid")); !os.IsNotExist(err) {
		t.Fatal("dead pid file should be removed")
	}
	if svc.Running() {
		t.Fatal("not running")
	}
}

func TestAttachSelfWithPidFile(t *testing.T) {
	// Attaching to our own process with a port that is closed should clean up (port health check fails)
	root := t.TempDir()
	_ = writePidFile(root, pidInfo{PID: os.Getpid(), Port: 59999, Token: "x", Root: root})
	svc := New()
	if svc.Attach(root, 150*time.Millisecond) {
		t.Fatal("should not attach when port is not answering")
	}
}
