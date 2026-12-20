package updater

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestVersionGreater(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v0.2.0", "0.1.0", true},
		{"0.1.0", "0.1.0", false},
		{"v0.1.10", "0.1.9", true},
		{"0.1.0", "0.1.1", false},
		{"1.0", "0.9.9", true},
		{"v2.0.0-beta", "1.9.0", true},
	}
	for _, c := range cases {
		if got := VersionGreater(c.a, c.b); got != c.want {
			t.Errorf("VersionGreater(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestPickAsset(t *testing.T) {
	assets := []Asset{
		{Name: "AI-R-amd64-installer.exe", URL: "u1"},
		{Name: "checksums.txt", URL: "u2"},
		{Name: "AI-R-windows-amd64.exe", URL: "u3"},
	}
	a := pickAsset(assets)
	if a == nil || a.URL != "u3" {
		t.Fatalf("unexpected asset: %+v", a)
	}
	if pickAsset([]Asset{{Name: "readme.md"}}) != nil {
		t.Fatal("expected nil for no exe asset")
	}
}

func TestCheckNoUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(Release{TagName: "v0.1.0", Assets: []Asset{{Name: "AI-R-windows-amd64.exe", URL: "https://x/a.exe"}}})
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	defer func() { apiBase = old }()
	Version = "0.1.0"
	st := Check("o", "r")
	if st.HasUpdate || st.LatestVersion != "0.1.0" || !st.Configured {
		t.Fatalf("unexpected: %+v", st)
	}
	if !strings.Contains(st.Message, "最新") {
		t.Fatalf("message: %q", st.Message)
	}
}

func TestCheckHasUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(Release{
			TagName:     "v0.2.0",
			Body:        "notes here",
			HTMLURL:     "https://github.com/o/r/releases/tag/v0.2.0",
			PublishedAt: "2026-12-20T10:00:00Z",
			Assets:      []Asset{{Name: "AI-R-windows-amd64.exe", URL: "https://x/AI-R.exe", Size: 123}},
		})
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	defer func() { apiBase = old }()
	Version = "0.1.0"
	st := Check("", "")
	if !st.HasUpdate || st.LatestVersion != "0.2.0" || st.DownloadURL == "" || st.AssetName == "" {
		t.Fatalf("unexpected: %+v", st)
	}
	if st.ReleaseNotes != "notes here" || st.ReleaseURL == "" {
		t.Fatalf("notes/url missing: %+v", st)
	}
}

func TestCheck404(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	defer func() { apiBase = old }()
	st := Check("o", "r")
	if st.HasUpdate || !strings.Contains(st.Message, "暂未找到") {
		t.Fatalf("unexpected: %+v", st)
	}
}

func TestDownload(t *testing.T) {
	payload := []byte("fake-exe-bytes-123")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "18")
		w.Write(payload)
	}))
	defer srv.Close()
	var got int64
	path, err := Download(srv.URL, func(rec, total int64) { got = rec })
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	defer os.Remove(path)
	if got != int64(len(payload)) {
		t.Fatalf("progress=%d want %d", got, len(payload))
	}
}

func TestDownloadCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(80 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_, err := DownloadWithContext(ctx, srv.URL, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("cancel took too long: %v", time.Since(start))
	}
}

func TestDownloadStallTimeout(t *testing.T) {
	oldStall := stallTimeout
	stallTimeout = 150 * time.Millisecond
	defer func() { stallTimeout = oldStall }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1024")
		w.Write([]byte("part"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	defer srv.Close()

	start := time.Now()
	_, err := DownloadWithContext(context.Background(), srv.URL, nil)
	if err == nil {
		t.Fatal("expected stall timeout error")
	}
	if !strings.Contains(err.Error(), "超时") {
		t.Fatalf("expected timeout error message, got: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("stall timeout took too long: %v", time.Since(start))
	}
}

func TestDownloadMirrorFallback(t *testing.T) {
	payload := []byte("mirror-ok-bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "15")
		w.Write(payload)
	}))
	defer srv.Close()

	oldMirrors := mirrorPrefixes
	oldDial := dialTimeout
	mirrorPrefixes = []string{srv.URL + "/"}
	dialTimeout = 200 * time.Millisecond
	defer func() {
		mirrorPrefixes = oldMirrors
		dialTimeout = oldDial
	}()

	// Candidate order helper check
	cands := downloadCandidates("https://github.com/Shan-Mao/AI-R/releases/download/v0.1.0/AI-R.exe")
	if len(cands) != 2 || cands[1] != srv.URL+"/https://github.com/Shan-Mao/AI-R/releases/download/v0.1.0/AI-R.exe" {
		t.Fatalf("unexpected candidates: %+v", cands)
	}

	// Simulate primary failing (closed local server) and falling back via downloadOnce on mirror candidate
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closed.URL
	closed.Close()
	if _, err := downloadOnce(context.Background(), closedURL, nil); err == nil {
		t.Fatal("expected closed primary to fail")
	}
	path, err := downloadOnce(context.Background(), cands[1], nil)
	if err != nil {
		t.Fatalf("mirror fallback failed: %v", err)
	}
	defer os.Remove(path)
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("unexpected mirror payload: %q err=%v", got, err)
	}
}
