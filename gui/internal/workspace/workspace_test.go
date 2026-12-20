package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveInside(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "working_place", "task"), 0o755); err != nil {
		t.Fatal(err)
	}
	// inside relative path
	got, err := ResolveInside(root, "working_place/task/a.R")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got != filepath.Join(root, "working_place", "task", "a.R") {
		t.Fatalf("got %s", got)
	}
	// traversal
	if _, err := ResolveInside(root, "../outside.R"); err == nil {
		t.Fatal("expected traversal error")
	}
	if _, err := ResolveInside(root, "working_place/../../outside.R"); err == nil {
		t.Fatal("expected traversal error")
	}
	// absolute outside
	if _, err := ResolveInside(root, filepath.Join(root, "..", "x.R")); err == nil {
		t.Fatal("expected traversal error for absolute outside")
	}
	// absolute inside
	if _, err := ResolveInside(root, filepath.Join(root, "working_place", "task")); err != nil {
		t.Fatalf("absolute inside should pass: %v", err)
	}
}

func TestResolveInsideWorkingPlace(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "working_place", "t1"), 0o755)
	if _, err := ResolveInsideWorkingPlace(root, "working_place/t1"); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if _, err := ResolveInsideWorkingPlace(root, "core/mcp_server.py"); err == nil {
		t.Fatal("expected working_place restriction error")
	}
	if _, err := ResolveInsideWorkingPlace(root, "../evil"); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateName(t *testing.T) {
	good := []string{"task_1", "中文 名字(CPI)", "a.b"}
	for _, n := range good {
		if err := ValidateName(n); err != nil {
			t.Errorf("%q should be valid: %v", n, err)
		}
	}
	bad := []string{"", " ", ".", "..", "a/b", `a\b`, "a:b", "a|b", "a*", "trail."}
	for _, n := range bad {
		if err := ValidateName(n); err == nil {
			t.Errorf("%q should be invalid", n)
		}
	}
}

func TestFindRoot(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "core"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "core", "mcp_server.py"), []byte("#"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "working_place"), 0o755)
	sub := filepath.Join(root, "working_place", "task")
	_ = os.MkdirAll(sub, 0o755)
	if got := FindRoot(sub); got != root {
		t.Fatalf("FindRoot = %q, want %q", got, root)
	}
}

// A fresh clone has no working_place/ (it is gitignored user data);
// the root must still be found via AGENTS.md + core/mcp_server.py.
func TestFindRootWithoutWorkingPlace(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "core"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "core", "mcp_server.py"), []byte("#"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("#"), 0o644)
	sub := filepath.Join(root, "gui", "build", "bin")
	_ = os.MkdirAll(sub, 0o755)
	if got := FindRoot(sub); got != root {
		t.Fatalf("FindRoot = %q, want %q", got, root)
	}
}
