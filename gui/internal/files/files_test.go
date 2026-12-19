package files

import (
	"os"
	"path/filepath"
	"testing"

	"air-gui/internal/workspace"
)

func seedRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"working_place/t1", "working_place/t2", "core", ".ai-r"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(root, "core", "mcp_server.py"), []byte("#"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "working_place", "t1", "a.R"), []byte("cat('hi')\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "working_place", "t1", "data.csv"), []byte("x,y\n1,2\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "working_place", "t1", "chart.png"), []byte("\x89PNG\r\n\x1a\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "working_place", "t2", "b.txt"), []byte("hello"), 0o644)
	return root
}

func TestListTasks(t *testing.T) {
	root := seedRoot(t)
	tasks, err := ListTasks(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 2 {
		t.Fatalf("want 2 tasks, got %d", len(tasks))
	}
	if tasks[0].Name != "t1" || tasks[0].FileCount != 3 {
		t.Fatalf("unexpected t1: %+v", tasks[0])
	}
	if tasks[0].Path != "working_place/t1" {
		t.Fatalf("path=%q", tasks[0].Path)
	}
	kinds := map[string]string{}
	for _, f := range tasks[0].Files {
		kinds[f.Name] = f.Kind
	}
	if kinds["a.R"] != "r" || kinds["data.csv"] != "text" || kinds["chart.png"] != "image" {
		t.Fatalf("unexpected kinds: %v", kinds)
	}
}

func TestListDirSafety(t *testing.T) {
	root := seedRoot(t)
	if _, err := ListDir(root, "working_place"); err != nil {
		t.Fatal(err)
	}
	if _, err := ListDir(root, "core"); err == nil {
		t.Fatal("expected error outside working_place")
	}
	if _, err := ListDir(root, "../"); err == nil {
		t.Fatal("expected traversal error")
	}
}

func TestReadTextAndImage(t *testing.T) {
	root := seedRoot(t)
	txt, err := ReadText(root, "working_place/t1/a.R")
	if err != nil {
		t.Fatal(err)
	}
	if txt.Content != "cat('hi')\n" || txt.Truncated {
		t.Fatalf("unexpected: %+v", txt)
	}
	// BOM stripped
	_ = os.WriteFile(filepath.Join(root, "working_place", "t2", "bom.txt"), []byte("\ufeffhello"), 0o644)
	b, err := ReadText(root, "working_place/t2/bom.txt")
	if err != nil {
		t.Fatal(err)
	}
	if b.Content != "hello" {
		t.Fatalf("BOM not stripped: %q", b.Content)
	}
	if _, err := ReadText(root, "core/mcp_server.py"); err == nil {
		t.Fatal("expected restriction")
	}
	img, err := ReadImage(root, "working_place/t1/chart.png")
	if err != nil {
		t.Fatal(err)
	}
	if img.MIME != "image/png" || len(img.Data) == 0 {
		t.Fatalf("unexpected image: %+v", img)
	}
}

func TestMutations(t *testing.T) {
	root := seedRoot(t)
	// create dir
	rel, err := CreateDir(root, "working_place", "new task")
	if err != nil {
		t.Fatal(err)
	}
	if rel != "working_place/new task" {
		t.Fatalf("rel=%q", rel)
	}
	if _, err := CreateDir(root, "working_place", "new task"); err == nil {
		t.Fatal("expect duplicate error")
	}
	if _, err := CreateDir(root, "core", "x"); err == nil {
		t.Fatal("expect restriction error")
	}
	// rename
	newRel, err := Rename(root, "working_place/t1/a.R", "a2.R")
	if err != nil {
		t.Fatal(err)
	}
	if newRel != "working_place/t1/a2.R" {
		t.Fatalf("newRel=%q", newRel)
	}
	if _, err := Rename(root, "working_place/t1/a2.R", "data.csv"); err == nil {
		t.Fatal("expect duplicate target error")
	}
	// delete
	if err := Delete(root, "working_place/t1/data.csv"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "working_place", "t1", "data.csv")); !os.IsNotExist(err) {
		t.Fatal("file not deleted")
	}
	if err := Delete(root, "working_place"); err == nil {
		t.Fatal("must not delete working_place itself")
	}
	// import
	src := filepath.Join(t.TempDir(), "incoming.txt")
	_ = os.WriteFile(src, []byte("in"), 0o644)
	imp, err := ImportFile(root, src, "working_place/t2")
	if err != nil {
		t.Fatal(err)
	}
	if imp != "working_place/t2/incoming.txt" {
		t.Fatalf("imp=%q", imp)
	}
	if _, err := ImportFile(root, src, "working_place/t2"); err == nil {
		t.Fatal("expect duplicate import error")
	}
	if _, err := ImportFile(root, src, "core"); err == nil {
		t.Fatal("expect restriction error")
	}
}

func TestScripts(t *testing.T) {
	root := seedRoot(t)
	all, err := AllScripts(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0] != "working_place/t1/a.R" {
		t.Fatalf("all=%v", all)
	}
	if _, err := AbsPath(root, "working_place/t1"); err != nil {
		t.Fatal(err)
	}
	// sanity: seedRoot's working_place is inside root
	if !workspace.IsInside(root, filepath.Join(root, "working_place")) {
		t.Fatal("sanity failed")
	}
}
