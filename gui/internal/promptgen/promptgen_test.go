package promptgen

import (
	"strings"
	"testing"
)

func TestBuildContainsRequestedContent(t *testing.T) {
	req := Request{
		TaskName:  "卫生系统人员统计",
		DataFiles: []string{"卫生系统人员统计.xlsx", "补充数据.csv"},
		Outputs:   []string{"森林图", "柱状图", "三线表"},
		Analysis:  "差异检验/回归",
		Extra:     "按科室分层展示，并保留完整结果表",
	}
	got := Build(req)

	for _, want := range []string{
		"卫生系统人员统计",
		"卫生系统人员统计.xlsx",
		"补充数据.csv",
		"森林图",
		"柱状图",
		"三线表",
		"差异检验/回归",
		"按科室分层展示，并保留完整结果表",
		"run_r",
		"AGENTS.md",
		"AI_R_HOME",
		"working_place/",
		"UTF-8",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
}

func TestBuildHasNoAbsolutePaths(t *testing.T) {
	req := Request{
		TaskName:  "卫生系统人员统计",
		DataFiles: []string{"卫生系统人员统计.xlsx"},
		Outputs:   RecommendedOutputs(),
		Analysis:  "描述性统计",
		Extra:     "结果保存在任务文件夹中",
	}
	got := Build(req)

	lower := strings.ToLower(got)
	for _, bad := range []string{
		"c:",
		"/e/",
		`c:\`,
		`\e\`,
		"/users/",
		"/home/",
		":/",
	} {
		if strings.Contains(lower, bad) {
			t.Errorf("prompt contains absolute path pattern %q:\n%s", bad, got)
		}
	}
}

func TestBuildSanitizesPathLikeInputs(t *testing.T) {
	req := Request{
		TaskName:  `C:\E\AI-R\working_place\卫生系统人员统计`,
		DataFiles: []string{`C:/E/AI-R/working_place/卫生系统人员统计/卫生系统人员统计.xlsx`, " 补充.csv ", ""},
		Outputs:   []string{" 柱状图 ", "", "  "},
		Analysis:  "自定义",
	}
	got := Build(req)

	if strings.Contains(strings.ToLower(got), "c:") || strings.Contains(got, "/e/") {
		t.Fatalf("path leak in prompt:\n%s", got)
	}
	for _, want := range []string{"卫生系统人员统计", "卫生系统人员统计.xlsx", "补充.csv", "柱状图", "自定义"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt missing %q after sanitizing", want)
		}
	}
}

func TestBuildEmptyRequest(t *testing.T) {
	got := Build(Request{})

	for _, want := range []string{
		"未指定",
		"run_r",
		"AGENTS.md",
		"working_place/",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("empty-request prompt missing %q", want)
		}
	}
	if strings.Contains(strings.ToLower(got), "c:") || strings.Contains(got, "/e/") {
		t.Fatalf("absolute path leaked:\n%s", got)
	}
}

func TestBuildEmptyOutputs(t *testing.T) {
	got := Build(Request{TaskName: "t1", Analysis: "数据清洗"})
	for _, want := range []string{"数据清洗", "未指定具体输出格式", "保存"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
}

func TestBuildMultipleDataFiles(t *testing.T) {
	got := Build(Request{TaskName: "t1", DataFiles: []string{"a.csv", "b.xlsx"}})
	if !strings.Contains(got, "a.csv") || !strings.Contains(got, "b.xlsx") || !strings.Contains(got, "数据文件（2 个") {
		t.Fatalf("multi data files not rendered:\n%s", got)
	}
}

func TestLists(t *testing.T) {
	outs := RecommendedOutputs()
	wantOuts := []string{"森林图", "柱状图", "散点图", "箱线图", "ROC曲线", "三线表", "Excel 汇总表"}
	if len(outs) != len(wantOuts) {
		t.Fatalf("RecommendedOutputs() = %v, want %v", outs, wantOuts)
	}
	for i := range wantOuts {
		if outs[i] != wantOuts[i] {
			t.Errorf("RecommendedOutputs()[%d] = %q, want %q", i, outs[i], wantOuts[i])
		}
	}

	presets := AnalysisPresets()
	wantPresets := []string{"描述性统计", "差异检验/回归", "数据清洗", "自定义"}
	if len(presets) != len(wantPresets) {
		t.Fatalf("AnalysisPresets() = %v, want %v", presets, wantPresets)
	}
	for i := range wantPresets {
		if presets[i] != wantPresets[i] {
			t.Errorf("AnalysisPresets()[%d] = %q, want %q", i, presets[i], wantPresets[i])
		}
	}
}
