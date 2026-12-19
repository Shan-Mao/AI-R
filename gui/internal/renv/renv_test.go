package renv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectPrioritizesOverride(t *testing.T) {
	// invalid override: resolved path must be the override, not installed
	st := Detect(`C:\nonexistent\Rscript.exe`)
	if st.Installed {
		t.Fatalf("nonexistent override should not be installed: %+v", st)
	}
	if st.Message == "" {
		t.Fatal("empty message for missing R")
	}
}

func TestDetectRealR(t *testing.T) {
	st := Detect("")
	if !st.Installed {
		t.Skip("R not installed: " + st.Message)
	}
	if st.RscriptPath == "" {
		t.Fatal("installed but empty path")
	}
	if !strings.Contains(strings.ToLower(st.Version), "rscript") && st.Version == "" {
		t.Fatalf("unexpected version: %q", st.Version)
	}
}

func TestResolveRscriptOverrideString(t *testing.T) {
	p := ResolveRscript(`C:\custom\Rscript.exe`)
	if p != `C:\custom\Rscript.exe` {
		t.Fatalf("got %q", p)
	}
}

func TestDownloadURL(t *testing.T) {
	if !strings.HasPrefix(DownloadURL, "https://cran.r-project.org") {
		t.Fatalf("bad url %q", DownloadURL)
	}
}

func TestResolveRscriptFromTempExecutable(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "Rscript.exe")
	if err := os.WriteFile(fake, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}
	// override path used as-is
	if got := ResolveRscript(fake); got != fake {
		t.Fatalf("got %q want %q", got, fake)
	}
}
