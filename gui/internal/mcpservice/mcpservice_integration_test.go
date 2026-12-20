package mcpservice

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestStartStopHTTPServer starts the real core/mcp_server.py via the service
// and verifies it accepts a request (401 without token, non-401 with token).
// Skipped when the real project root / venv isn't available.
func TestStartStopHTTPServer(t *testing.T) {
	// Resolve the project root from this test's location: gui/internal/mcpservice -> repo root
	root, err0 := filepath.Abs(filepath.Join("..", "..", ".."))
	if err0 != nil {
		t.Skip("cannot resolve project root: " + err0.Error())
	}
	py := filepath.Join(root, ".venv", "Scripts", "python.exe")
	if _, err := os.Stat(py); err != nil {
		py = filepath.Join(root, ".venv", "bin", "python")
	}
	if _, err := os.Stat(py); err != nil {
		t.Skip("no .venv python at " + py)
	}
	if _, err := os.Stat(filepath.Join(root, "core", "mcp_server.py")); err != nil {
		t.Skip("no core/mcp_server.py")
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()

	svc := New()
	if err := svc.Start(root, py, "127.0.0.1", port, "tok123"); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer svc.Stop()

	url := "http://127.0.0.1:" + itoa(port) + "/mcp"
	deadline := time.Now().Add(20 * time.Second)
	var ok bool
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("Authorization", "Bearer tok123")
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode != 401 {
				ok = true
				break
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	if !ok {
		t.Fatalf("server did not answer; logs=%v", svc.Status().Logs)
	}
	if _, err := json.Marshal(svc.Status()); err != nil {
		t.Fatalf("status marshal: %v", err)
	}
	// wrong token must be 401
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer wrong")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("want 401 for wrong token, got %d", resp.StatusCode)
	}
	svc.Stop()
	if svc.Running() {
		t.Fatal("still running after stop")
	}
}
