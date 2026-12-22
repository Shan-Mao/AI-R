package rpkg

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// categoryTaskViews maps Chinese store categories to official CRAN Task View slugs.
var categoryTaskViews = map[string][]string{
	"数据可视化": {"DynamicVisualizations"},
	"数据处理":  {"MissingData", "TimeSeries", "OfficialStatistics"},
	"统计建模":  {"Bayesian", "CausalInference", "Econometrics", "MixedModels", "Survival", "MetaAnalysis", "Robust", "ExperimentalDesign", "Distributions", "NetworkAnalysis"},
	"机器学习":  {"MachineLearning", "Cluster", "AnomalyDetection", "Optimization", "ModelDeployment"},
	"空间与地图": {"Spatial", "SpatioTemporal", "Tracking", "Hydrology", "Environmetrics"},
	"生物信息":  {"Omics", "Phylogenetics", "ClinicalTrials", "Epidemiology", "MedicalImaging", "Pharmacokinetics"},
	"文件与表格": {"Databases", "WebTechnologies"},
	"文本与报告": {"NaturalLanguageProcessing", "ReproducibleResearch"},
	"开发工具":  {"PackageDevelopment", "HighPerformanceComputing"},
}

var (
	taskViewPkgLinkRe = regexp.MustCompile(`href="\.\./packages/([A-Za-z][A-Za-z0-9.]+)/index\.html"`)
	taskViewClient    = &http.Client{Timeout: 3500 * time.Millisecond}
	taskViewCacheMu   sync.Mutex
	taskViewCache     = map[string]cachedTaskView{}
)

type cachedTaskView struct {
	fetchedAt time.Time
	pkgs      map[string]bool
}

const taskViewCacheTTL = 6 * time.Hour

// parseTaskViewHTML extracts unique CRAN package names from a Task View HTML page.
func parseTaskViewHTML(html string) []string {
	matches := taskViewPkgLinkRe.FindAllStringSubmatch(html, -1)
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		name := strings.TrimSpace(m[1])
		if name == "" || name == "ctv" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// LoadTaskViewSet concurrently fetches and caches official CRAN Task View package
// names for a given Chinese category from the configured mirror.
func LoadTaskViewSet(ctx context.Context, mirror, category string) map[string]bool {
	slugs := categoryTaskViews[category]
	if len(slugs) == 0 {
		return nil
	}
	base := NormalizeMirror(mirror)
	key := base + "|" + category

	taskViewCacheMu.Lock()
	if c, ok := taskViewCache[key]; ok && time.Since(c.fetchedAt) < taskViewCacheTTL && len(c.pkgs) > 0 {
		res := c.pkgs
		taskViewCacheMu.Unlock()
		return res
	}
	taskViewCacheMu.Unlock()

	if pkgs, ok := readDiskTaskView(key, diskTaskViewCacheTTL); ok {
		taskViewCacheMu.Lock()
		taskViewCache[key] = cachedTaskView{fetchedAt: time.Now(), pkgs: pkgs}
		taskViewCacheMu.Unlock()
		return pkgs
	}

	merged := make(map[string]bool)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, slug := range slugs {
		wg.Add(1)
		go func(s string) {
			defer wg.Done()
			url := base + "web/views/" + s + ".html"
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return
			}
			req.Header.Set("User-Agent", UserAgent)
			resp, err := taskViewClient.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
			if err != nil {
				return
			}
			pkgs := parseTaskViewHTML(string(body))
			if len(pkgs) == 0 {
				return
			}
			mu.Lock()
			for _, p := range pkgs {
				merged[p] = true
			}
			mu.Unlock()
		}(slug)
	}
	wg.Wait()

	if len(merged) > 0 {
		taskViewCacheMu.Lock()
		taskViewCache[key] = cachedTaskView{fetchedAt: time.Now(), pkgs: merged}
		taskViewCacheMu.Unlock()
		writeDiskTaskView(key, merged)
	}
	return merged
}
