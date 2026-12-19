package pythonenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectNoVenv(t *testing.T) {
	root := t.TempDir()
	st := Detect(root, "")
	if st.VenvExists {
		t.Fatalf("unexpected venv: %+v", st)
	}
	if st.Message == "" {
		t.Fatal("expected message")
	}
}

func TestDetectWithFakeVenv(t *testing.T) {
	root := t.TempDir()
	venv := filepath.Join(root, ".venv", "Scripts")
	_ = os.MkdirAll(venv, 0o755)
	_ = os.WriteFile(filepath.Join(venv, "python.exe"), []byte("not a real exe"), 0o755)
	st := Detect(root, "")
	if !st.VenvExists || st.VenvReady {
		t.Fatalf("unexpected: %+v", st)
	}
}

func TestValidRoot(t *testing.T) {
	root := t.TempDir()
	if ValidRoot(root) {
		t.Fatal("empty dir should not be valid")
	}
	_ = os.MkdirAll(filepath.Join(root, "core"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "core", "mcp_server.py"), []byte("#"), 0o644)
	if !ValidRoot(root) {
		t.Fatal("root with core/mcp_server.py should be valid")
	}
}

func TestMCPModulePath(t *testing.T) {
	got := MCPModulePath("/x")
	if filepath.Base(got) != "mcp_server.py" {
		t.Fatalf("got %q", got)
	}
}
