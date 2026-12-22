package rpkg

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"air-gui/internal/renv"
)

func TestValidatePkgName(t *testing.T) {
	valid := []string{"ggplot2", "data.table", "RSQLite", "dplyr", "a1.b2"}
	for _, v := range valid {
		if err := ValidatePkgName(v); err != nil {
			t.Fatalf("expected valid %q, got %v", v, err)
		}
	}
	invalid := []string{"", "1abc", "foo;system('calc')", "a/b", "pkg name", "-pkg"}
	for _, inv := range invalid {
		if err := ValidatePkgName(inv); err == nil {
			t.Fatalf("expected invalid %q to fail", inv)
		}
	}
}

func TestExtractRVersion(t *testing.T) {
	cases := map[string]string{
		"R (>= 4.1.0), methods":  "R (>= 4.1.0)",
		"R ( >= 3.5.0 )":         "R ( >= 3.5.0 )",
		"methods, utils":         "通用",
		"":                       "通用",
	}
	for in, want := range cases {
		if got := ExtractRVersion(in); got != want {
			t.Fatalf("ExtractRVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassifyPackage(t *testing.T) {
	if got := ClassifyPackage("ggplot2", "", "", nil); got != "数据可视化" {
		t.Fatalf("ggplot2 => %q", got)
	}
	if got := ClassifyPackage("unknownpkg", "Spatial raster helper", "GIS map tools", nil); got != "空间与地图" {
		t.Fatalf("spatial => %q", got)
	}
	if got := ClassifyPackage("foo", "misc", "just something", nil); got != "其他" {
		t.Fatalf("foo => %q", got)
	}
}

func TestParseCRANDCF(t *testing.T) {
	dcf := `Package: ggplot2
Version: 3.5.1
Depends: R (>= 3.5)
License: MIT + file LICENSE

Package: mycustompkg
Version: 0.2.0
Depends: R (>= 4.0.0)
License: GPL-3
`
	items, err := parseCRANDCF(strings.NewReader(dcf))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	if items[0].Name != "ggplot2" || items[0].Category != "数据可视化" || items[0].RVersion != "R (>= 3.5)" {
		t.Fatalf("unexpected first item: %+v", items[0])
	}
	if items[1].Name != "mycustompkg" || items[1].Source != "CRAN" || items[1].RVersion != "R (>= 4.0.0)" {
		t.Fatalf("unexpected second item: %+v", items[1])
	}
}

func TestSearchRUniverseAndAutoFallback(t *testing.T) {
	clearRUnivCooldown()
	defer clearRUnivCooldown()
	origUniv := rUniverseBaseURL
	defer func() { rUniverseBaseURL = origUniv }()

	// 1. Healthy R-universe
	univSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(rUnivResp{
			Results: []rUnivItem{
				{
					Package:     "ggplot2",
					Version:     "3.5.1",
					Title:       "Create Elegant Data Visualisations",
					Description: "A system for declaratively creating graphics.",
					Depends:     "R (>= 3.5)",
					Repository:  "CRAN",
					Universe:    "tidyverse",
					Maintainer:  json.RawMessage(`{"name":"Thomas Lin Pedersen","login":"thomasp85"}`),
					Topics:      []string{"data-visualisation"},
					License:     "MIT",
				},
				{
					Package:     "cooldev",
					Version:     "0.1.0",
					Title:       "Cool dev pkg",
					Description: "Only on GitHub via r-universe",
					Depends:     "R (>= 4.2.0)",
					User:        "myorg",
					Maintainer:  json.RawMessage(`"Jane Doe <j@example.com>"`),
				},
			},
			Total: 2,
		})
	}))
	defer univSrv.Close()
	rUniverseBaseURL = univSrv.URL

	res, err := Search(context.Background(), "ggplot", "全部", "auto", DefaultCRANMirror, "4.6.1", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(res.Items))
	}
	if res.Items[0].Source != "CRAN" || res.Items[0].RepoURL != "" {
		t.Fatalf("CRAN package should route via user mirror: %+v", res.Items[0])
	}
	if res.Items[1].Source != "R-universe" || res.Items[1].RepoURL != "https://myorg.r-universe.dev" {
		t.Fatalf("non-CRAN package should keep universe repoURL: %+v", res.Items[1])
	}

	// 2. Failing R-universe => auto fallback to CRAN mirror index
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write([]byte("Package: dplyr\nVersion: 1.1.4\nDepends: R (>= 3.5.0)\nLicense: MIT\n\n"))
	_ = gw.Close()

	cranSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/src/contrib/PACKAGES.gz" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(gzBuf.Bytes())
	}))
	defer cranSrv.Close()

	badUniv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer badUniv.Close()
	rUniverseBaseURL = badUniv.URL

	fb, err := Search(context.Background(), "dplyr", "全部", "auto", cranSrv.URL, "4.6.1", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if fb.FallbackNote == "" || len(fb.Items) != 1 || fb.Items[0].Name != "dplyr" {
		t.Fatalf("unexpected fallback result: %+v", fb)
	}
}

func TestValidateLocalPkgFile(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "ggplot2_3.5.1.zip")
	targzPath := filepath.Join(dir, "data.table_1.16.0.tar.gz")
	tgzPath := filepath.Join(dir, "dplyr_1.1.4.tgz")
	badPath := filepath.Join(dir, "notes.txt")
	for _, p := range []string{zipPath, targzPath, tgzPath, badPath} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if name, err := ValidateLocalPkgFile(zipPath); err != nil || name != "ggplot2" {
		t.Fatalf("zip => %q, %v", name, err)
	}
	if name, err := ValidateLocalPkgFile(targzPath); err != nil || name != "data.table" {
		t.Fatalf("tar.gz => %q, %v", name, err)
	}
	if name, err := ValidateLocalPkgFile(tgzPath); err != nil || name != "dplyr" {
		t.Fatalf("tgz => %q, %v", name, err)
	}
	if _, err := ValidateLocalPkgFile(badPath); err == nil {
		t.Fatal("expected bad extension to fail")
	}
	if _, err := ValidateLocalPkgFile(filepath.Join(dir, "missing.zip")); err == nil {
		t.Fatal("expected missing file to fail")
	}
}

func TestMultiPlatformSourcesAndBiocFallback(t *testing.T) {
	origBioc := biocUnivBaseURL
	origBiocCN := biocCNBaseURL
	origROpen := rOpenSciBaseURL
	origTidy := tidyverseBaseURL
	origP3M := positP3MBaseURL
	defer func() {
		biocUnivBaseURL = origBioc
		biocCNBaseURL = origBiocCN
		rOpenSciBaseURL = origROpen
		tidyverseBaseURL = origTidy
		positP3MBaseURL = origP3M
	}()

	// Mock Bioconductor CN fallback
	var biocGZ bytes.Buffer
	gw := gzip.NewWriter(&biocGZ)
	_, _ = gw.Write([]byte("Package: DESeq2\nVersion: 1.44.0\nDepends: R (>= 4.0)\nLicense: LGPL\n\n"))
	_ = gw.Close()
	biocCNSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(biocGZ.Bytes())
	}))
	defer biocCNSrv.Close()
	biocCNBaseURL = biocCNSrv.URL

	badBioc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer badBioc.Close()
	biocUnivBaseURL = badBioc.URL

	resBioc, err := Search(context.Background(), "DESeq2", "全部", "bioc", DefaultCRANMirror, "4.6.1", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if resBioc.FallbackNote == "" || len(resBioc.Items) != 1 || resBioc.Items[0].Source != "Bioconductor" {
		t.Fatalf("unexpected bioc fallback: %+v", resBioc)
	}

	// Mock rOpenSci / Tidyverse
	univMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(rUnivResp{
			Results: []rUnivItem{{Package: "demo", Version: "1.0.0", Title: "Demo", Description: "Test"}},
			Total:   1,
		})
	}))
	defer univMock.Close()
	rOpenSciBaseURL = univMock.URL
	tidyverseBaseURL = univMock.URL

	resROpen, err := Search(context.Background(), "demo", "全部", "ropensci", DefaultCRANMirror, "4.6.1", 1, 10)
	if err != nil || len(resROpen.Items) != 1 || resROpen.Items[0].Source != "rOpenSci" {
		t.Fatalf("unexpected ropensci result: %+v, %v", resROpen, err)
	}
	resTidy, err := Search(context.Background(), "demo", "全部", "tidyverse", DefaultCRANMirror, "4.6.1", 1, 10)
	if err != nil || len(resTidy.Items) != 1 || resTidy.Items[0].Source != "Tidyverse" {
		t.Fatalf("unexpected tidyverse result: %+v, %v", resTidy, err)
	}

	// Mock Posit P3M
	var p3mGZ bytes.Buffer
	pgw := gzip.NewWriter(&p3mGZ)
	_, _ = pgw.Write([]byte("Package: arrow\nVersion: 17.0.0\nDepends: R (>= 4.0)\nLicense: Apache-2.0\n\n"))
	_ = pgw.Close()
	p3mSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(p3mGZ.Bytes())
	}))
	defer p3mSrv.Close()
	positP3MBaseURL = p3mSrv.URL

	resP3M, err := Search(context.Background(), "arrow", "全部", "posit-p3m", DefaultCRANMirror, "4.6.1", 1, 10)
	if err != nil || len(resP3M.Items) != 1 || resP3M.Items[0].Source != "Posit P3M" {
		t.Fatalf("unexpected p3m result: %+v, %v", resP3M, err)
	}
}

func TestSearchMirrorPagination(t *testing.T) {
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write([]byte("Package: pkgA\nVersion: 1.0\n\nPackage: pkgB\nVersion: 1.0\n\nPackage: pkgC\nVersion: 1.0\n\n"))
	_ = gw.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(gzBuf.Bytes())
	}))
	defer srv.Close()

	p1, err := Search(context.Background(), "", "全部", "cran-cn", srv.URL, "4.6.1", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if p1.Total != 3 || p1.TotalPages != 2 || len(p1.Items) != 2 || p1.Items[0].Name != "pkgA" {
		t.Fatalf("unexpected page 1: %+v", p1)
	}
	p2, err := Search(context.Background(), "", "全部", "cran-cn", srv.URL, "4.6.1", 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if p2.Total != 3 || p2.TotalPages != 2 || len(p2.Items) != 1 || p2.Items[0].Name != "pkgC" {
		t.Fatalf("unexpected page 2: %+v", p2)
	}
}

func TestVersionCompatAndTaskViews(t *testing.T) {
	if got := ParseLocalRVersion("Rscript (R) version 4.6.1 (2026-06-24)"); got != "4.6.1" {
		t.Fatalf("ParseLocalRVersion => %q", got)
	}
	if !IsRVersionCompatible("4.6.1", "R (>= 4.1.0)") {
		t.Fatal("4.6.1 should satisfy >= 4.1.0")
	}
	if IsRVersionCompatible("4.6.1", "R (>= 4.10.0)") {
		t.Fatal("4.6.1 should NOT satisfy >= 4.10.0")
	}
	if IsRVersionCompatible("4.6.1", "R (< 4.5.0)") {
		t.Fatal("4.6.1 should NOT satisfy < 4.5.0")
	}
	if !IsRVersionCompatible("4.6.1", "通用") {
		t.Fatal("通用 should always be compatible")
	}

	sampleHTML := `<a href="../packages/ctv/index.html">ctv</a> <a href="../packages/ranger/index.html">ranger</a> <a href="../packages/e1071/index.html">e1071</a>`
	got := parseTaskViewHTML(sampleHTML)
	if len(got) != 2 || got[0] != "ranger" || got[1] != "e1071" {
		t.Fatalf("parseTaskViewHTML => %v", got)
	}

	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write([]byte("Package: ranger\nVersion: 0.16.0\nDepends: R (>= 3.5.0)\n\nPackage: futurepkg\nVersion: 1.0.0\nDepends: R (>= 5.0.0)\n\n"))
	_ = gw.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/src/contrib/PACKAGES.gz" {
			_, _ = w.Write(gzBuf.Bytes())
			return
		}
		if strings.HasPrefix(r.URL.Path, "/web/views/") {
			_, _ = w.Write([]byte(`<a href="../packages/ranger/index.html">ranger</a><a href="../packages/futurepkg/index.html">futurepkg</a>`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	res, err := Search(context.Background(), "", "机器学习", "cran-cn", srv.URL, "4.6.1", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("expected 2 Task View packages, got %+v", res.Items)
	}
	compatByName := map[string]bool{}
	for _, it := range res.Items {
		compatByName[it.Name] = it.RCompat
		if !it.FromTaskView || it.Category != "机器学习" {
			t.Fatalf("expected TaskView ML classification: %+v", it)
		}
	}
	if !compatByName["ranger"] || compatByName["futurepkg"] {
		t.Fatalf("unexpected RCompat flags: %+v", compatByName)
	}
}

func TestListInstalledLive(t *testing.T) {
	if renv.ResolveRscript("") == "" {
		t.Skip("Rscript not found on host")
	}
	pkgs, err := ListInstalled("")
	if err != nil {
		t.Fatalf("ListInstalled failed: %v", err)
	}
	if len(pkgs) == 0 {
		t.Fatal("expected at least 1 installed package from live R")
	}
	t.Logf("detected %d installed R packages", len(pkgs))
}

func TestDiskCacheIndexAndTaskViews(t *testing.T) {
	origDir := GetCacheDir()
	defer SetCacheDir(origDir)
	SetCacheDir(t.TempDir())

	key := "CRAN|https://example.test/src/contrib/PACKAGES.gz"
	items := []StorePkg{
		{Name: "ggplot2", Version: "3.5.1", Category: "数据可视化", RVersion: "R (>= 3.5)", Source: "CRAN"},
		{Name: "dplyr", Version: "1.1.4", Category: "数据处理", RVersion: "R (>= 3.5)", Source: "CRAN"},
	}
	writeDiskIndexCache(key, items)
	got, ok := readDiskIndexCache(key, 24*time.Hour)
	if !ok || len(got) != 2 || got[0].Name != "ggplot2" {
		t.Fatalf("readDiskIndexCache => ok=%v items=%+v", ok, got)
	}

	tvKey := "https://example.test/|机器学习"
	writeDiskTaskView(tvKey, map[string]bool{"ranger": true, "xgboost": true})
	tvGot, tvOK := readDiskTaskView(tvKey, 24*time.Hour)
	if !tvOK || !tvGot["ranger"] || !tvGot["xgboost"] {
		t.Fatalf("readDiskTaskView => ok=%v set=%+v", tvOK, tvGot)
	}
}
