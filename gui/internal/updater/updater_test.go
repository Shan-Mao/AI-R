package updater

import (
	"encoding/json"
	"os"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
