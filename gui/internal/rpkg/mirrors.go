// Package rpkg manages installed R packages, dual-channel store search
// (R-universe + CRAN mirror index), and streaming install/uninstall operations.
package rpkg

import "strings"

const (
	DefaultCRANMirror = "https://mirrors.tuna.tsinghua.edu.cn/CRAN/"
	GlobalCRANMirror  = "https://cloud.r-project.org/"
	BiocCNMirror      = "https://mirrors.tuna.tsinghua.edu.cn/bioconductor/packages/release/bioc/"
	PositP3MMirror    = "https://packagemanager.posit.co/cran/latest/"
	UserAgent         = "AI-R/0.1.1"
)

// MirrorPreset describes a selectable CRAN download mirror.
type MirrorPreset struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	Region string `json:"region"` // "国内" | "国外"
	Desc   string `json:"desc"`
}

// SearchSourceOption describes a selectable store search channel.
type SearchSourceOption struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Region string `json:"region"` // "双通道" | "国内" | "国外"
	Desc   string `json:"desc"`
}

// MirrorPresets returns built-in CRAN download mirrors (default: TUNA).
func MirrorPresets() []MirrorPreset {
	return []MirrorPreset{
		{
			ID:     "tuna",
			Name:   "清华大学镜像（TUNA，默认）",
			URL:    "https://mirrors.tuna.tsinghua.edu.cn/CRAN/",
			Region: "国内",
			Desc:   "教育网与公网覆盖广，国内下载速度稳定。",
		},
		{
			ID:     "ustc",
			Name:   "中国科学技术大学镜像（USTC）",
			URL:    "https://mirrors.ustc.edu.cn/CRAN/",
			Region: "国内",
			Desc:   "高校老牌镜像，同步及时、连接稳定。",
		},
		{
			ID:     "aliyun",
			Name:   "阿里云镜像",
			URL:    "https://mirrors.aliyun.com/CRAN/",
			Region: "国内",
			Desc:   "商业 CDN 节点丰富，适合公网宽带环境。",
		},
		{
			ID:     "cran",
			Name:   "CRAN 官方全球 CDN",
			URL:    "https://cloud.r-project.org",
			Region: "国外",
			Desc:   "官方自动就近节点，适合海外或代理环境。",
		},
		{
			ID:     "posit",
			Name:   "Posit Package Manager（P3M）",
			URL:    "https://packagemanager.posit.co/cran/latest",
			Region: "国外",
			Desc:   "预编译二进制包支持强，海外环境推荐。",
		},
	}
}

// SearchSources returns selectable store search sources across multiple R ecosystems.
func SearchSources() []SearchSourceOption {
	return []SearchSourceOption{
		{
			ID:     "auto",
			Name:   "智能双通道（默认）",
			Region: "双通道",
			Desc:   "优先使用 R-universe 富元数据搜索，超时自动降级为当前 CRAN 镜像索引。",
		},
		{
			ID:     "r-universe",
			Name:   "R-universe 全生态（国外）",
			Region: "国外",
			Desc:   "覆盖 CRAN / GitHub / Bioconductor，简介与元数据最丰富。",
		},
		{
			ID:     "cran-cn",
			Name:   "CRAN 国内镜像索引（国内）",
			Region: "国内",
			Desc:   "直接拉取当前设置的 CRAN 镜像 PACKAGES.gz 索引，国内纯直连极快。",
		},
		{
			ID:     "cran-global",
			Name:   "CRAN 官方全球 CDN 索引（国外）",
			Region: "国外",
			Desc:   "直接拉取 cloud.r-project.org 的官方索引，适合海外或代理环境。",
		},
		{
			ID:     "bioc",
			Name:   "Bioconductor 生信平台（国外）",
			Region: "国外",
			Desc:   "优先查询 bioc.r-universe.dev，超时自动降级为清华 Bioconductor 镜像。",
		},
		{
			ID:     "bioc-cn",
			Name:   "Bioconductor 国内镜像（国内）",
			Region: "国内",
			Desc:   "清华大学 TUNA Bioconductor 镜像索引，生信包国内纯直连。",
		},
		{
			ID:     "ropensci",
			Name:   "rOpenSci 科研生态（国外）",
			Region: "国外",
			Desc:   "专注科学数据、可复现研究与开放学术工具的 rOpenSci 官方仓库。",
		},
		{
			ID:     "tidyverse",
			Name:   "Tidyverse / Posit 生态（国外）",
			Region: "国外",
			Desc:   "ggplot2、dplyr、tidyr、readr 等现代化数据科学核心套件官方源。",
		},
		{
			ID:     "posit-p3m",
			Name:   "Posit Package Manager（国外）",
			Region: "国外",
			Desc:   "Posit P3M 仓库索引与高速预编译二进制分发源。",
		},
	}
}

// Categories returns the Chinese functional category labels for store filtering.
func Categories() []string {
	return []string{
		"全部",
		"数据可视化",
		"数据处理",
		"统计建模",
		"机器学习",
		"空间与地图",
		"生物信息",
		"文件与表格",
		"文本与报告",
		"开发工具",
		"其他",
	}
}

// NormalizeMirror ensures a non-empty mirror URL with a trailing slash.
func NormalizeMirror(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = DefaultCRANMirror
	}
	if !strings.HasSuffix(s, "/") {
		s += "/"
	}
	return s
}
