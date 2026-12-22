package rpkg

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// StorePkg represents a single R package card in the store view.
type StorePkg struct {
	Name        string  `json:"name"`
	Version     string  `json:"version"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Category     string  `json:"category"` // 主要功能区分
	RVersion     string  `json:"rVersion"` // 适配 R 语言版本，如 "R (>= 4.1.0)" 或 "通用"
	RCompat      bool    `json:"rCompat"`  // 是否兼容当前本地 R 版本
	FromTaskView bool    `json:"fromTaskView,omitempty"`
	Author       string  `json:"author"`
	License     string  `json:"license"`
	Source      string  `json:"source"`  // "CRAN" | "R-universe" | "Bioconductor"
	RepoURL     string  `json:"repoUrl"` // CRAN 包为空（走用户镜像）；非 CRAN 包为 "https://<universe>.r-universe.dev"
	Homepage    string  `json:"homepage"`
	Score       float64 `json:"score"`
}

// SearchResult is returned to the frontend store view.
type SearchResult struct {
	Items        []StorePkg `json:"items"`
	Total        int        `json:"total"`
	Page         int        `json:"page"`
	PageSize     int        `json:"pageSize"`
	TotalPages   int        `json:"totalPages"`
	UsedSource   string     `json:"usedSource"`   // 实际命中的搜索源描述
	FallbackNote string     `json:"fallbackNote"` // 自动降级提示
}

type pkgMeta struct {
	Category string
	Title    string
	Desc     string
	Rank     int
}

// knownPkgMeta provides concise Chinese introductions & accurate functional categories
// for popular R packages so CRAN mirror index search stays informative and friendly.
var knownPkgMeta = map[string]pkgMeta{
	"tidyverse":    {Category: "数据处理", Title: "Tidyverse 全家桶", Desc: "一键加载 ggplot2、dplyr、tidyr、readr 等现代数据科学核心包。", Rank: 100},
	"ggplot2":      {Category: "数据可视化", Title: "语法化绘图引擎", Desc: "基于图形语法创建发表级柱状图、折线图、散点图与分面图表。", Rank: 99},
	"dplyr":        {Category: "数据处理", Title: "高效数据操作", Desc: "提供 filter、mutate、select、summarise、group_by 等直观表操作语法。", Rank: 98},
	"tidyr":        {Category: "数据处理", Title: "数据整洁重塑", Desc: "在宽表与长表之间转换（pivot_longer/wider）、拆分与合并列。", Rank: 97},
	"data.table":   {Category: "数据处理", Title: "高性能大数据表", Desc: "超快速读写（fread/fwrite）与亿级行内存分组聚合计算。", Rank: 96},
	"readr":        {Category: "文件与表格", Title: "高速文本读取", Desc: "快速读取 CSV、TSV 与固定宽度文本文件并智能推断列类型。", Rank: 95},
	"readxl":       {Category: "文件与表格", Title: "读取 Excel 文件", Desc: "零外部依赖读取 .xls 与 .xlsx 工作表数据。", Rank: 94},
	"openxlsx":     {Category: "文件与表格", Title: "Excel 读写与美化", Desc: "生成带样式、公式、合并单元格与多 Sheet 的 Excel 报表。", Rank: 93},
	"writexl":      {Category: "文件与表格", Title: "轻量导出 Excel", Desc: "快速无依赖地将数据框导出为标准 .xlsx 文件。", Rank: 92},
	"stringr":      {Category: "文本与报告", Title: "统一字符串处理", Desc: "一致、直观的正则表达式匹配、提取、替换与文本清洗函数。", Rank: 91},
	"lubridate":    {Category: "数据处理", Title: "日期时间处理", Desc: "轻松解析、计算与格式化日期、时间戳和时区。", Rank: 90},
	"purrr":        {Category: "数据处理", Title: "函数式编程工具", Desc: "以 map 系列函数替代繁琐循环，类型安全地批量处理列表与数据。", Rank: 89},
	"tibble":       {Category: "数据处理", Title: "现代化数据框", Desc: "打印更清晰、行为更严格的 data.frame 替代结构。", Rank: 88},
	"forcats":      {Category: "数据处理", Title: "分类因子管理", Desc: "方便地重排、重命名与合并分类变量（factor）水平。", Rank: 87},
	"scales":       {Category: "数据可视化", Title: "坐标轴与图例缩放", Desc: "格式化百分比、货币、科学计数法与自定义颜色映射。", Rank: 86},
	"shiny":        {Category: "开发工具", Title: "交互式 Web 应用", Desc: "仅用 R 代码快速构建交互式数据看板与分析网页。", Rank: 85},
	"rmarkdown":    {Category: "文本与报告", Title: "动态分析报告", Desc: "将 R 代码、图表与文字导出为 HTML、PDF、Word 报告。", Rank: 84},
	"knitr":        {Category: "文本与报告", Title: "动态报告编织引擎", Desc: "R Markdown / Quarto 背后的核心代码块执行与渲染工具。", Rank: 83},
	"plotly":       {Category: "数据可视化", Title: "交互式统计图表", Desc: "创建支持悬停、缩放的交互图表，可一键转换 ggplot2 对象。", Rank: 82},
	"patchwork":    {Category: "数据可视化", Title: "多图拼版布局", Desc: "用 +、/、| 符号直观拼接多个 ggplot2 图表并统一图例。", Rank: 81},
	"ggrepel":      {Category: "数据可视化", Title: "防重叠文本标签", Desc: "为散点图等自动避让并排布清晰的文字标注。", Rank: 80},
	"ggpubr":       {Category: "数据可视化", Title: "发表级统计绘图", Desc: "封装常用学术图表并支持一键添加显著性检验标注。", Rank: 79},
	"pheatmap":     {Category: "数据可视化", Title: "美化聚类热图", Desc: "简洁绘制带行列聚类树与分组注释的科研热图。", Rank: 78},
	"corrplot":     {Category: "数据可视化", Title: "相关性矩阵图", Desc: "用圆、方格、数值或色块直观展示相关系数矩阵。", Rank: 77},
	"ggraph":       {Category: "数据可视化", Title: "网络与图可视化", Desc: "基于 ggplot2 语法绘制关系网络图、树图与弧线图。", Rank: 76},
	"igraph":       {Category: "统计建模", Title: "复杂网络分析", Desc: "图论算法、社区发现、中心性指标与网络结构计算。", Rank: 75},
	"showtext":     {Category: "数据可视化", Title: "中文字体图表渲染", Desc: "在 R 图表（含 ggplot2/PDF/PNG）中方便使用系统或网络字体。", Rank: 74},
	"sysfonts":     {Category: "数据可视化", Title: "加载系统字体", Desc: "配合 showtext 将 TTF/OTF 与 Google 字体载入绘图环境。", Rank: 73},
	"lme4":         {Category: "统计建模", Title: "线性混合效应模型", Desc: "拟合多层线性与广义线性混合模型（lmer/glmer）。", Rank: 72},
	"survival":     {Category: "统计建模", Title: "生存分析核心包", Desc: "提供 Kaplan-Meier 曲线、Cox 比例风险回归等生存分析方法。", Rank: 71},
	"forecast":     {Category: "统计建模", Title: "时间序列预测", Desc: "ARIMA、ETS 指数平滑等经典时间序列建模与预测。", Rank: 70},
	"mgcv":         {Category: "统计建模", Title: "广义可加模型 (GAM)", Desc: "使用平滑样条拟合非线性回归与广义可加模型。", Rank: 69},
	"glmnet":       {Category: "机器学习", Title: "正则化回归模型", Desc: "高速拟合 Lasso、Ridge 与弹性网络广义线性模型。", Rank: 68},
	"broom":        {Category: "统计建模", Title: "模型结果整洁化", Desc: "将回归/检验对象转换为统一的 tidy/glance/augment 数据框。", Rank: 67},
	"caret":        {Category: "机器学习", Title: "统一机器学习接口", Desc: "封装数百种分类回归模型的训练、调参、交叉验证与评估。", Rank: 66},
	"tidymodels":   {Category: "机器学习", Title: "现代化建模套件", Desc: "基于 tidyverse 理念的预处理、训练、调优与评估框架。", Rank: 65},
	"xgboost":      {Category: "机器学习", Title: "梯度提升树引擎", Desc: "高性能极端梯度提升（GBDT）算法，适合表格数据竞赛与预测。", Rank: 64},
	"randomForest": {Category: "机器学习", Title: "随机森林算法", Desc: "经典分类与回归集成学习方法，提供变量重要性评估。", Rank: 63},
	"sf":           {Category: "空间与地图", Title: "现代矢量地理数据", Desc: "符合 Simple Features 标准的点线面空间操作与地图分析。", Rank: 62},
	"terra":        {Category: "空间与地图", Title: "栅格与遥感分析", Desc: "高效处理大规模栅格影像、地形数据与空间叠加计算。", Rank: 61},
	"leaflet":      {Category: "空间与地图", Title: "交互式网页地图", Desc: "在 R 与 Shiny 中绘制可缩放、可点击的底图与标记图层。", Rank: 60},
	"vegan":        {Category: "生物信息", Title: "群落生态学分析", Desc: "提供排序（PCA/NMDS/CCA）、多样性指数与 PERMANOVA 检验。", Rank: 59},
	"Seurat":       {Category: "生物信息", Title: "单细胞转录组分析", Desc: "单细胞 RNA-seq 质控、降维、聚类、差异表达与可视化平台。", Rank: 58},
	"pak":          {Category: "开发工具", Title: "新一代高速包管理器", Desc: "多线程解析并安装 CRAN、Bioconductor、GitHub 与 R-universe 包。", Rank: 57},
	"renv":         {Category: "开发工具", Title: "项目级依赖锁定", Desc: "为每个项目隔离 R 包库并生成锁文件，保障分析可复现。", Rank: 56},
	"devtools":     {Category: "开发工具", Title: "R 包开发套件", Desc: "辅助创建、检查、测试与从 GitHub 安装 R 包。", Rank: 55},
	"remotes":      {Category: "开发工具", Title: "远程源码包安装", Desc: "从 GitHub、GitLab、Bitbucket 或指定 URL 安装 R 包。", Rank: 54},
	"roxygen2":     {Category: "开发工具", Title: "文档注释自动生成", Desc: "通过源码注释自动维护 R 包帮助文档（Rd）与 NAMESPACE。", Rank: 53},
	"testthat":     {Category: "开发工具", Title: "单元测试框架", Desc: "为 R 代码与 R 包编写易读、自动化的单元测试。", Rank: 52},
	"httr2":        {Category: "开发工具", Title: "现代 HTTP 客户端", Desc: "管道式构建 API 请求、重试、分页与认证处理。", Rank: 51},
	"jsonlite":     {Category: "文件与表格", Title: "JSON 编解码器", Desc: "高效、稳健地在 R 对象与 JSON 文本之间互转。", Rank: 50},
	"DBI":          {Category: "文件与表格", Title: "统一数据库接口", Desc: "为 SQLite、PostgreSQL、MySQL、DuckDB 等提供一致的 SQL API。", Rank: 49},
	"RSQLite":      {Category: "文件与表格", Title: "SQLite 嵌入式数据库", Desc: "在本地文件中直接存储和查询关系型数据。", Rank: 48},
	"duckdb":       {Category: "文件与表格", Title: "分析型嵌入式数据库", Desc: "极速执行本地 Parquet / CSV 大数据 SQL 分析。", Rank: 47},
	"arrow":        {Category: "文件与表格", Title: "Apache Arrow 与 Parquet", Desc: "零拷贝读写 Parquet / Feather 列式文件，对接 Python/大数据。", Rank: 46},
	"haven":        {Category: "文件与表格", Title: "SPSS/Stata/SAS 导入", Desc: "无损读取并导出商业统计软件常用数据格式。", Rank: 45},
	"janitor":      {Category: "数据处理", Title: "数据清洗快捷工具", Desc: "一键规范列名（clean_names）、查重与生成漂亮交叉频数表。", Rank: 44},
	"gt":           {Category: "文本与报告", Title: "发表级数据表格", Desc: "基于表格语法定制适合论文与报告的精致 HTML/PDF 表格。", Rank: 43},
	"DT":           {Category: "文件与表格", Title: "交互式网页表格", Desc: "封装 DataTables，为数据框提供搜索、排序、分页与导出。", Rank: 42},
	"flextable":    {Category: "文本与报告", Title: "Word/PPT 精美表格", Desc: "灵活定制表头合并、边框与配色，完美导出 Office 文档。", Rank: 41},
	"officer":      {Category: "文本与报告", Title: "Word/PPT 文档生成", Desc: "通过 R 脚本自动化生成与修改 .docx 与 .pptx 文件。", Rank: 40},
	"future":       {Category: "开发工具", Title: "统一并行计算框架", Desc: "只需一行 plan() 配置即可切换多核、后台或集群并行执行。", Rank: 39},
	"furrr":        {Category: "开发工具", Title: "并行版 purrr 映射", Desc: "结合 future 与 purrr 实现无痛多线程批量计算。", Rank: 38},
	"RColorBrewer": {Category: "数据可视化", Title: "科学配色方案", Desc: "提供色盲友好、适合地图与学术图表的经典调色板。", Rank: 37},
	"viridis":      {Category: "数据可视化", Title: "感知均匀配色板", Desc: "在彩色与灰度打印下均保持高可读性的渐变色方案。", Rank: 36},
}

var (
	rVersionRe = regexp.MustCompile(`R\s*\([^)]+\)`)

	rUniverseBaseURL = "https://r-universe.dev"
	biocUnivBaseURL  = "https://bioc.r-universe.dev"
	rOpenSciBaseURL  = "https://ropensci.r-universe.dev"
	tidyverseBaseURL = "https://tidyverse.r-universe.dev"
	biocCNBaseURL    = BiocCNMirror
	positP3MBaseURL  = PositP3MMirror

	httpSearchClient = &http.Client{Timeout: 4 * time.Second}
	httpIndexClient  = &http.Client{Timeout: 12 * time.Second}

	cranCacheMu        sync.Mutex
	cranCache          = map[string]cachedIndex{}
	rUnivCooldownMu    sync.Mutex
	rUnivCooldownUntil time.Time
)

const rUnivCooldownDuration = 5 * time.Minute

func isRUnivCoolingDown() bool {
	rUnivCooldownMu.Lock()
	defer rUnivCooldownMu.Unlock()
	return time.Now().Before(rUnivCooldownUntil)
}

func markRUnivFailed() {
	rUnivCooldownMu.Lock()
	defer rUnivCooldownMu.Unlock()
	rUnivCooldownUntil = time.Now().Add(rUnivCooldownDuration)
}

func clearRUnivCooldown() {
	rUnivCooldownMu.Lock()
	defer rUnivCooldownMu.Unlock()
	rUnivCooldownUntil = time.Time{}
}

type cachedIndex struct {
	fetchedAt time.Time
	items     []StorePkg
}

const cranCacheTTL = 30 * time.Minute

// ExtractRVersion parses the R version constraint from a DESCRIPTION Depends field.
func ExtractRVersion(depends string) string {
	m := rVersionRe.FindString(depends)
	if m == "" {
		return "通用"
	}
	return strings.Join(strings.Fields(m), " ")
}

// ClassifyPackage maps a package's name, title, description, and topics into a Chinese category.
func ClassifyPackage(name, title, desc string, topics []string) string {
	if m, ok := knownPkgMeta[name]; ok && m.Category != "" {
		return m.Category
	}
	text := strings.ToLower(name + " " + title + " " + desc + " " + strings.Join(topics, " "))
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(text, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("ggplot", "visualiz", "plot", "chart", "heatmap", "palette", "color scale", "graph layout", "可视化", "绘图"):
		return "数据可视化"
	case has("bioconductor", "genomic", "rnaseq", "rna-seq", "single-cell", "bioinformatic", "sequence alignment", "proteom", "phylogen", "ecology", "microbiome", "生信", "基因", "单细胞"):
		return "生物信息"
	case has("spatial", "geospatial", "raster", "vector map", "shapefile", "leaflet", "gis", "geojson", "coordinate", "地图", "空间"):
		return "空间与地图"
	case has("machine learning", "deep learning", "neural network", "random forest", "gradient boost", "xgboost", "classification", "clustering", "tidymodel", "lasso", "svm", "机器学习"):
		return "机器学习"
	case has("excel", "xlsx", "csv", "parquet", "database", "sql", "json", "xml", "spss", "stata", "arrow", "duckdb", "sqlite", "表格", "文件"):
		return "文件与表格"
	case has("markdown", "quarto", "knitr", "report", "latex", "word document", "powerpoint", "string", "regex", "nlp", "text mining", "文本", "报告"):
		return "文本与报告"
	case has("regression", "bayesian", "survival", "time series", "arima", "forecast", "mixed effect", "statistical", "hypothesis", "anova", "glm", "gam", "network analysis", "统计", "回归", "预测"):
		return "统计建模"
	case has("data frame", "data.table", "dplyr", "tidyverse", "wrangl", "tidy", "resample", "date", "time zone", "factor", "clean", "数据处理", "清洗"):
		return "数据处理"
	case has("package develop", "unit test", "http", "api client", "shiny", "parallel", "profiler", "debug", "dependency", "install", "cli", "web app", "开发"):
		return "开发工具"
	default:
		return "其他"
	}
}

func categorySearchQuery(category string) string {
	switch category {
	case "数据可视化":
		return "ggplot visualization plot"
	case "数据处理":
		return "dplyr tidyverse data"
	case "统计建模":
		return "regression survival forecast"
	case "机器学习":
		return "machine learning xgboost"
	case "空间与地图":
		return "spatial raster map"
	case "生物信息":
		return "genomics single-cell ecology"
	case "文件与表格":
		return "excel csv parquet json"
	case "文本与报告":
		return "markdown report string text"
	case "开发工具":
		return "shiny devtools testthat"
	default:
		return "tidyverse"
	}
}

func makeSearchResult(items []StorePkg, total, page, pageSize int, localRVer, usedSource, fallbackNote string) SearchResult {
	for i := range items {
		items[i].RCompat = IsRVersionCompatible(localRVer, items[i].RVersion)
	}
	if total < len(items) {
		total = len(items)
	}
	totalPages := 1
	if total > 0 && pageSize > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	return SearchResult{
		Items:        items,
		Total:        total,
		Page:         page,
		PageSize:     pageSize,
		TotalPages:   totalPages,
		UsedSource:   usedSource,
		FallbackNote: fallbackNote,
	}
}

// Search queries packages via the configured multi-platform strategy with pagination.
// searchSource: "auto" | "r-universe" | "cran-cn" | "cran-global" | "bioc" | "bioc-cn" | "ropensci" | "tidyverse" | "posit-p3m"
func Search(ctx context.Context, query, category, searchSource, cranMirror, localRVer string, page, pageSize int) (SearchResult, error) {
	query = strings.TrimSpace(query)
	category = strings.TrimSpace(category)
	if category == "" {
		category = "全部"
	}
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 36
	}
	if searchSource == "" {
		searchSource = "auto"
	}
	mirror := NormalizeMirror(cranMirror)

	var tvSet map[string]bool
	if category != "全部" && category != "其他" {
		tvSet = LoadTaskViewSet(ctx, mirror, category)
	}

	switch searchSource {
	case "r-universe":
		items, total, err := searchRUniverseAt(ctx, rUniverseBaseURL, "R-universe", query, category, tvSet, page, pageSize)
		if err != nil {
			return SearchResult{}, fmt.Errorf("R-universe 搜索失败：%w", err)
		}
		return makeSearchResult(items, total, page, pageSize, localRVer, "R-universe 全生态（国外）", ""), nil

	case "bioc":
		items, total, err := searchRUniverseAt(ctx, biocUnivBaseURL, "Bioconductor", query, category, tvSet, page, pageSize)
		if err == nil {
			return makeSearchResult(items, total, page, pageSize, localRVer, "Bioconductor（bioc.r-universe.dev）", ""), nil
		}
		fb, ftotal, ferr := searchMirrorIndex(ctx, biocCNBaseURL, "Bioconductor", biocCNBaseURL, query, category, tvSet, page, pageSize)
		if ferr != nil {
			return SearchResult{}, fmt.Errorf("Bioconductor 与国内镜像均不可用（Bioc: %v；清华镜像: %v）", err, ferr)
		}
		return makeSearchResult(fb, ftotal, page, pageSize, localRVer, "Bioconductor 清华镜像（国内）", "bioc.r-universe.dev 超时或不可达，已自动切换为清华大学 Bioconductor 镜像。"), nil

	case "bioc-cn":
		items, total, err := searchMirrorIndex(ctx, biocCNBaseURL, "Bioconductor", biocCNBaseURL, query, category, tvSet, page, pageSize)
		if err != nil {
			return SearchResult{}, fmt.Errorf("Bioconductor 国内镜像索引读取失败：%w", err)
		}
		return makeSearchResult(items, total, page, pageSize, localRVer, "Bioconductor 国内镜像（"+mirrorHost(biocCNBaseURL)+"）", ""), nil

	case "ropensci":
		items, total, err := searchRUniverseAt(ctx, rOpenSciBaseURL, "rOpenSci", query, category, tvSet, page, pageSize)
		if err != nil {
			return SearchResult{}, fmt.Errorf("rOpenSci 搜索失败：%w", err)
		}
		return makeSearchResult(items, total, page, pageSize, localRVer, "rOpenSci 科研生态（国外）", ""), nil

	case "tidyverse":
		items, total, err := searchRUniverseAt(ctx, tidyverseBaseURL, "Tidyverse", query, category, tvSet, page, pageSize)
		if err != nil {
			return SearchResult{}, fmt.Errorf("Tidyverse / Posit 生态搜索失败：%w", err)
		}
		return makeSearchResult(items, total, page, pageSize, localRVer, "Tidyverse / Posit 生态（国外）", ""), nil

	case "posit-p3m":
		items, total, err := searchMirrorIndex(ctx, positP3MBaseURL, "Posit P3M", positP3MBaseURL, query, category, tvSet, page, pageSize)
		if err != nil {
			return SearchResult{}, fmt.Errorf("Posit Package Manager 索引读取失败：%w", err)
		}
		return makeSearchResult(items, total, page, pageSize, localRVer, "Posit Package Manager（P3M）", ""), nil

	case "cran-global":
		items, total, err := searchMirrorIndex(ctx, GlobalCRANMirror, "CRAN", "", query, category, tvSet, page, pageSize)
		if err != nil {
			return SearchResult{}, fmt.Errorf("CRAN 官方全球索引读取失败：%w", err)
		}
		return makeSearchResult(items, total, page, pageSize, localRVer, "CRAN 官方全球 CDN 索引", ""), nil

	case "cran-cn":
		items, total, err := searchMirrorIndex(ctx, mirror, "CRAN", "", query, category, tvSet, page, pageSize)
		if err != nil {
			return SearchResult{}, fmt.Errorf("国内 CRAN 镜像索引读取失败：%w", err)
		}
		return makeSearchResult(items, total, page, pageSize, localRVer, "CRAN 镜像索引（"+mirrorHost(mirror)+"）", ""), nil

	default: // "auto"
		if !isRUnivCoolingDown() {
			items, total, err := searchRUniverseAt(ctx, rUniverseBaseURL, "R-universe", query, category, tvSet, page, pageSize)
			if err == nil {
				clearRUnivCooldown()
				return makeSearchResult(items, total, page, pageSize, localRVer, "R-universe（智能双通道）", ""), nil
			}
			markRUnivFailed()
			fallbackItems, ftotal, ferr := searchMirrorIndex(ctx, mirror, "CRAN", "", query, category, tvSet, page, pageSize)
			if ferr != nil {
				return SearchResult{}, fmt.Errorf("R-universe 与 CRAN 镜像索引均不可用（R-universe: %v；CRAN: %v）", err, ferr)
			}
			return makeSearchResult(fallbackItems, ftotal, page, pageSize, localRVer, "CRAN 镜像索引（"+mirrorHost(mirror)+"）", "R-universe 连接超时或不可达，已自动切换为当前 CRAN 镜像索引（5 分钟内不再重复等待）。"), nil
		}
		fallbackItems, ftotal, ferr := searchMirrorIndex(ctx, mirror, "CRAN", "", query, category, tvSet, page, pageSize)
		if ferr != nil {
			return SearchResult{}, fmt.Errorf("CRAN 镜像索引不可用：%v", ferr)
		}
		return makeSearchResult(fallbackItems, ftotal, page, pageSize, localRVer, "CRAN 镜像索引（"+mirrorHost(mirror)+"）", "R-universe 暂不可达，已直接使用本地缓存 / CRAN 镜像索引。"), nil
	}
}

func mirrorHost(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Host
	}
	return raw
}

// ---------------------------------------------------------------------------
// R-universe API client
// ---------------------------------------------------------------------------

type rUnivResp struct {
	Results []rUnivItem `json:"results"`
	Total   int         `json:"total"`
}

type rUnivItem struct {
	Package     string          `json:"Package"`
	Version     string          `json:"Version"`
	Title       string          `json:"Title"`
	Description string          `json:"Description"`
	License     string          `json:"License"`
	Author      json.RawMessage `json:"Author"`
	Maintainer  json.RawMessage `json:"maintainer"`
	Depends     string          `json:"Depends"`
	Repository  string          `json:"Repository"`
	URL         string          `json:"URL"`
	Universe    string          `json:"_universe"`
	User        string          `json:"_user"`
	Score       float64         `json:"_score"`
	Owner       string          `json:"_owner"`
	Topics      []string        `json:"topics"`
	AltTopics   []string        `json:"_topics"`
	Stars       int             `json:"stars"`
	Registered  bool            `json:"_registered"`
	OnCRAN      bool            `json:"_cran"`
}

// parsePersonName extracts a display name from either a JSON string or an
// R-universe maintainer object ({"name":"...","login":"..."}).
func parsePersonName(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var obj struct {
		Name  string `json:"name"`
		Login string `json:"login"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		if n := strings.TrimSpace(obj.Name); n != "" {
			return n
		}
		return strings.TrimSpace(obj.Login)
	}
	return ""
}

// cachedCRANLookup builds a quick map of package metadata if any CRAN index is already cached.
func cachedCRANLookup() map[string]StorePkg {
	cranCacheMu.Lock()
	defer cranCacheMu.Unlock()
	for k, c := range cranCache {
		if strings.HasPrefix(k, "CRAN|") && len(c.items) > 0 {
			m := make(map[string]StorePkg, len(c.items))
			for _, it := range c.items {
				m[it.Name] = it
			}
			return m
		}
	}
	return nil
}

func searchRUniverseAt(ctx context.Context, baseURL, defaultSource, query, category string, tvSet map[string]bool, page, pageSize int) ([]StorePkg, int, error) {
	q := query
	if q == "" {
		if defaultSource == "Bioconductor" {
			q = "genomics single-cell"
		} else if defaultSource == "rOpenSci" {
			q = "data science"
		} else if defaultSource == "Tidyverse" {
			q = "ggplot dplyr tidyr"
		} else {
			q = categorySearchQuery(category)
		}
	}
	skip := (page - 1) * pageSize
	if skip < 0 {
		skip = 0
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/api/search?q=" + url.QueryEscape(q) + fmt.Sprintf("&limit=%d&skip=%d", pageSize, skip)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := httpSearchClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, 0, err
	}
	var parsed rUnivResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, 0, err
	}

	cranLookup := cachedCRANLookup()
	out := make([]StorePkg, 0, len(parsed.Results))
	for _, it := range parsed.Results {
		name := strings.TrimSpace(it.Package)
		if name == "" {
			continue
		}
		meta := knownPkgMeta[name]
		title := strings.TrimSpace(it.Title)
		desc := strings.Join(strings.Fields(it.Description), " ")
		if meta.Title != "" {
			title = meta.Title
		}
		if meta.Desc != "" {
			desc = meta.Desc
		}
		topics := make([]string, 0, len(it.Topics)+len(it.AltTopics))
		topics = append(topics, it.Topics...)
		topics = append(topics, it.AltTopics...)
		cat := ClassifyPackage(name, title, desc, topics)
		fromTV := tvSet != nil && tvSet[name]
		if fromTV {
			cat = category
		}
		if defaultSource == "Bioconductor" && cat == "其他" {
			cat = "生物信息"
		}
		if category != "全部" && query != "" && cat != category && !fromTV {
			continue
		}
		src := defaultSource
		if src == "" {
			src = "R-universe"
		}
		repoURL := ""
		univ := strings.TrimSpace(it.Universe)
		if univ == "" {
			univ = strings.TrimSpace(it.User)
		}
		repo := strings.TrimSpace(it.Repository)
		version := strings.TrimSpace(it.Version)
		rver := ExtractRVersion(it.Depends)
		isCRAN := strings.EqualFold(repo, "CRAN") || it.OnCRAN || strings.EqualFold(univ, "cran")
		if cp, ok := cranLookup[name]; ok {
			if version == "" {
				version = cp.Version
			}
			if rver == "通用" && cp.RVersion != "" {
				rver = cp.RVersion
			}
			if !strings.EqualFold(defaultSource, "Bioconductor") {
				isCRAN = true
			}
		}
		if isCRAN {
			src = "CRAN"
			repoURL = "" // install via user's configured CRAN mirror
		} else if strings.EqualFold(repo, "Bioconductor") || strings.EqualFold(univ, "bioc") || defaultSource == "Bioconductor" {
			src = "Bioconductor"
			if univ != "" {
				repoURL = "https://" + univ + ".r-universe.dev"
			} else {
				repoURL = strings.TrimRight(baseURL, "/")
			}
		} else if univ != "" {
			repoURL = "https://" + univ + ".r-universe.dev"
		} else if defaultSource != "R-universe" {
			repoURL = strings.TrimRight(baseURL, "/")
		}
		author := firstAuthor(parsePersonName(it.Maintainer), parsePersonName(it.Author), it.Owner)
		homepage := firstURL(it.URL)
		out = append(out, StorePkg{
			Name:        name,
			Version:     version,
			Title:       title,
			Description: desc,
			Category:     cat,
			RVersion:     rver,
			FromTaskView: fromTV,
			Author:       author,
			License:     strings.TrimSpace(it.License),
			Source:      src,
			RepoURL:     repoURL,
			Homepage:    homepage,
			Score:       it.Score,
		})
	}
	total := parsed.Total
	if total <= 0 {
		total = len(out)
	}
	return out, total, nil
}

func firstAuthor(maintainer, author, owner string) string {
	for _, s := range []string{maintainer, author, owner} {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		// strip email angle brackets for compact card display
		if i := strings.Index(s, "<"); i > 0 {
			s = strings.TrimSpace(s[:i])
		}
		if len(s) > 64 {
			s = s[:64] + "…"
		}
		return s
	}
	return ""
}

func firstURL(raw string) string {
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\t'
	}) {
		p := strings.TrimSpace(part)
		if strings.HasPrefix(p, "https://") || strings.HasPrefix(p, "http://") {
			return p
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// CRAN / Bioc / Posit P3M PACKAGES.gz index client + parser + cache
// ---------------------------------------------------------------------------

func searchMirrorIndex(ctx context.Context, mirror, defaultSource, defaultRepoURL, query, category string, tvSet map[string]bool, page, pageSize int) ([]StorePkg, int, error) {
	all, err := loadMirrorIndex(ctx, mirror, defaultSource, defaultRepoURL)
	if err != nil {
		return nil, 0, err
	}
	q := strings.ToLower(query)
	type scored struct {
		pkg   StorePkg
		score float64
	}
	matches := make([]scored, 0, 128)
	for _, p := range all {
		fromTV := tvSet != nil && tvSet[p.Name]
		if fromTV {
			p.Category = category
			p.FromTaskView = true
			p.Score += 50
		}
		if category != "全部" && p.Category != category {
			continue
		}
		if q != "" {
			nameL := strings.ToLower(p.Name)
			titleL := strings.ToLower(p.Title)
			descL := strings.ToLower(p.Description)
			catL := strings.ToLower(p.Category)
			if !strings.Contains(nameL, q) && !strings.Contains(titleL, q) && !strings.Contains(descL, q) && !strings.Contains(catL, q) {
				continue
			}
			sc := p.Score
			if nameL == q {
				sc += 1000
			} else if strings.HasPrefix(nameL, q) {
				sc += 500
			} else if strings.Contains(nameL, q) {
				sc += 200
			}
			matches = append(matches, scored{pkg: p, score: sc})
		} else {
			matches = append(matches, scored{pkg: p, score: p.Score})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return strings.ToLower(matches[i].pkg.Name) < strings.ToLower(matches[j].pkg.Name)
	})
	total := len(matches)
	start := (page - 1) * pageSize
	if start < 0 {
		start = 0
	}
	if start >= total {
		return []StorePkg{}, total, nil
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	out := make([]StorePkg, end-start)
	for i, m := range matches[start:end] {
		out[i] = m.pkg
	}
	return out, total, nil
}

// WarmMirrorCache silently refreshes the local disk cache for cranMirror when
// no fresh cache exists (intended for idle background warmup after startup).
func WarmMirrorCache(ctx context.Context, cranMirror string) {
	mirror := NormalizeMirror(cranMirror)
	_, _ = loadMirrorIndex(ctx, mirror, "CRAN", "")
}

func loadMirrorIndex(ctx context.Context, mirror, defaultSource, defaultRepoURL string) ([]StorePkg, error) {
	indexURL := NormalizeMirror(mirror) + "src/contrib/PACKAGES.gz"
	cacheKey := defaultSource + "|" + indexURL
	cranCacheMu.Lock()
	if c, ok := cranCache[cacheKey]; ok && time.Since(c.fetchedAt) < cranCacheTTL && len(c.items) > 0 {
		items := c.items
		cranCacheMu.Unlock()
		return items, nil
	}
	cranCacheMu.Unlock()

	if items, ok := readDiskIndexCache(cacheKey, diskIndexCacheTTL); ok {
		cranCacheMu.Lock()
		cranCache[cacheKey] = cachedIndex{fetchedAt: time.Now(), items: items}
		cranCacheMu.Unlock()
		return items, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, indexURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := httpIndexClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return nil, err
	}
	defer gz.Close()

	items, err := parseDCFWithSource(gz, defaultSource, defaultRepoURL)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, errors.New("索引为空")
	}

	cranCacheMu.Lock()
	cranCache[cacheKey] = cachedIndex{fetchedAt: time.Now(), items: items}
	cranCacheMu.Unlock()
	writeDiskIndexCache(cacheKey, items)
	return items, nil
}

// parseCRANDCF parses CRAN's Debian Control File format (PACKAGES / PACKAGES.gz).
func parseCRANDCF(r io.Reader) ([]StorePkg, error) {
	return parseDCFWithSource(r, "CRAN", "")
}

func parseDCFWithSource(r io.Reader, defaultSource, defaultRepoURL string) ([]StorePkg, error) {
	if defaultSource == "" {
		defaultSource = "CRAN"
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 32*1024), 4*1024*1024)

	var out []StorePkg
	cur := map[string]string{}
	lastKey := ""

	flush := func() {
		name := strings.TrimSpace(cur["Package"])
		if name != "" {
			meta := knownPkgMeta[name]
			title := meta.Title
			desc := meta.Desc
			if title == "" {
				title = name + "（" + defaultSource + " 包）"
			}
			if desc == "" {
				desc = "来自 " + defaultSource + " 仓库，点击安装后可在本地 R 中查看完整帮助文档。"
			}
			cat := ClassifyPackage(name, title, desc, nil)
			if defaultSource == "Bioconductor" && cat == "其他" {
				cat = "生物信息"
			}
			score := float64(meta.Rank)
			out = append(out, StorePkg{
				Name:        name,
				Version:     strings.TrimSpace(cur["Version"]),
				Title:       title,
				Description: desc,
				Category:    cat,
				RVersion:    ExtractRVersion(cur["Depends"]),
				License:     strings.TrimSpace(cur["License"]),
				Source:      defaultSource,
				RepoURL:     strings.TrimSpace(defaultRepoURL),
				Score:       score,
			})
		}
		cur = map[string]string{}
		lastKey = ""
	}

	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) && lastKey != "" {
			cur[lastKey] += " " + strings.TrimSpace(line)
			continue
		}
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			k := strings.TrimSpace(line[:idx])
			v := strings.TrimSpace(line[idx+1:])
			cur[k] = v
			lastKey = k
		}
	}
	flush()
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
