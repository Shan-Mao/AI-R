// Package promptgen 生成面向初学者的中文“预制工作提示”，用于粘贴到支持 MCP 的
// AI agent 中，指引其按 AI-R 项目约定完成一次 R 数据分析任务。
//
// 生成的提示只通过任务名与数据文件名引用任务，不包含任何绝对磁盘路径；
// 规则来源为用户项目根目录的 AGENTS.md（唯一约定来源）。
package promptgen

import (
	"fmt"
	"strings"
)

// Request 描述一次预制工作提示的任务信息。
type Request struct {
	// TaskName 是任务文件夹名（working_place 下的子文件夹），例如 "卫生系统人员统计"。
	TaskName string `json:"taskName"`
	// DataFiles 是任务文件夹内的数据文件名（可多选：多选的数据文件用顿号/分号列出）。
	DataFiles []string `json:"dataFiles"`
	// Outputs 是选定的输出格式标签，例如 "森林图"、"柱状图"；可包含自定义条目。
	Outputs []string `json:"outputs"`
	// Analysis 是分析类型预设："描述性统计" | "差异检验/回归" | "数据清洗" | "自定义" | ""。
	Analysis string `json:"analysis"`
	// Extra 是用户补充的额外要求文本。
	Extra string `json:"extra"`
}

// RecommendedOutputs 返回推荐的输出格式标签列表。
func RecommendedOutputs() []string {
	return []string{"森林图", "柱状图", "散点图", "箱线图", "ROC曲线", "三线表", "Excel 汇总表"}
}

// AnalysisPresets 返回可选的分析类型预设列表。
func AnalysisPresets() []string {
	return []string{"描述性统计", "差异检验/回归", "数据清洗", "自定义"}
}

var analysisGuides = map[string]string{
	"描述性统计":   "汇总样本量、缺失情况、均值/标准差、中位数/四分位距、频数与构成比等；输出描述性统计表，并按需配合柱状图、箱线图等展示分布。",
	"差异检验/回归": "先明确分组变量与结局变量；两组连续变量可用 t 检验或 Wilcoxon 检验，多组可用方差分析或 Kruskal-Wallis 检验，分类变量用卡方/Fisher 检验；回归按结局类型选择线性、Logistic 或 Cox 等模型。报告效应量、置信区间与 P 值，并检查模型假设（残差、共线性、比例风险等）。",
	"数据清洗":    "识别缺失值、重复记录、异常值与类型/编码错误，记录每一步处理规则与处理数量；输出清洗后数据与清洗日志，并说明未处理或需向用户确认的问题。",
	"自定义":     "按下方“额外要求”（或用户随后补充的说明）确定方法；若额外要求为空，请先给出分析方案并向用户确认后再执行，不要自行假设。",
}

// Build 根据 req 生成一段完整的中文工作提示。
// 提示中不会出现绝对磁盘路径，任务仅通过任务名与数据文件名引用。
func Build(req Request) string {
	task := cleanName(req.TaskName)
	dataFiles := cleanOutputs(req.DataFiles, true)
	outputs := cleanOutputs(req.Outputs, false)
	analysis := strings.TrimSpace(req.Analysis)
	extra := strings.TrimSpace(req.Extra)

	var b strings.Builder

	b.WriteString("你是一名严谨的 R 数据分析助手。请按下面的“预制工作提示”完成一次数据分析任务，并用中文交付结果。\n\n")

	b.WriteString("## 角色与总则\n")
	b.WriteString("- 你正在 AI-R 工作区中工作，工作约定以项目根目录的 AGENTS.md 为准（唯一事实来源）；若无法读取该文件，也请按本提示列出的流程执行。\n")
	b.WriteString("- 所有 R 脚本一律通过 AI-R MCP 的 run_r 工具运行（run_r(script_path, timeout=300)），不要绕过 MCP 直接调用 Rscript。\n")
	b.WriteString("- 不要臆造数据、变量名或结果；遇到缺失或歧义时先说明假设，必要时先向用户确认。\n\n")

	b.WriteString("## 任务信息\n")
	if task != "" {
		fmt.Fprintf(&b, "- 任务名：%s\n", task)
		fmt.Fprintf(&b, "- 任务文件夹：working_place/%s/（即任务名对应的文件夹，不要写绝对磁盘路径）\n", task)
	} else {
		b.WriteString("- 任务名：未指定（请先向用户确认任务名，再在 working_place/ 下使用同名任务文件夹）\n")
	}
	if len(dataFiles) > 0 {
		fmt.Fprintf(&b, "- 数据文件（%d 个，位于上述任务文件夹内）：\n", len(dataFiles))
		for _, f := range dataFiles {
			fmt.Fprintf(&b, "  - %s\n", f)
		}
	} else {
		b.WriteString("- 数据文件：未指定（请在任务文件夹内查找数据文件；若存在多个文件或无法判断，先询问用户，不要猜测）\n")
	}
	b.WriteString("\n")

	b.WriteString("## 工作流程与约束（来自 AGENTS.md）\n")
	b.WriteString("1. 一个任务对应 working_place/<任务名>/ 一个子文件夹；源文件、R 脚本和全部产出都放在同一个任务文件夹内。\n")
	b.WriteString("2. 脚本命名沿用任务名/源文件主名，例如 <任务名>_analysis.R；如需拆分，可使用 _clean.R、_chart.R 等后缀。\n")
	b.WriteString("3. 脚本中禁止写死绝对路径（例如带盘符的 Windows 路径）；请使用相对路径，或用 Sys.getenv(\"AI_R_HOME\") 拼接项目根目录后再拼 working_place、任务名与文件名。\n")
	b.WriteString("4. R 脚本保存为 UTF-8 编码；路径可使用正斜杠 /，并兼容中文、空格、括号等文件名。\n")
	b.WriteString("5. 用 run_r 运行脚本后检查 stdout、stderr 与退出码；若报错，修正脚本并重新运行，直到成功产出。\n")
	b.WriteString("6. 不要修改或重命名任务文件夹内与本次任务无关的既有文件，也不要改动其他任务文件夹。\n\n")

	b.WriteString("## 分析要求\n")
	if analysis != "" {
		fmt.Fprintf(&b, "- 分析类型：%s\n", analysis)
		if guide, ok := analysisGuides[analysis]; ok {
			fmt.Fprintf(&b, "- 执行要点：%s\n", guide)
		} else {
			b.WriteString("- 执行要点：请按该分析类型完成分析，并在交付时说明所采用的方法与前提假设。\n")
		}
	} else {
		b.WriteString("- 分析类型：未指定。请先检查数据结构与质量，按“读取数据 → 数据检查与清洗 → 描述性统计 → 按需可视化”的常规流程推进，并在交付时说明采用的分析方法与理由。\n")
	}
	b.WriteString("\n")

	b.WriteString("## 输出要求\n")
	if len(outputs) > 0 {
		b.WriteString("请逐项交付以下输出，每种格式都算一个正式交付物，必须实际生成并保存，不能只在回复中描述：\n")
		for i, o := range outputs {
			fmt.Fprintf(&b, "%d. %s\n", i+1, o)
		}
		b.WriteString("\n")
	} else {
		b.WriteString("未指定具体输出格式：请根据数据特点给出最基础、最稳妥的表格与图形交付（例如描述性统计表、柱状图或箱线图），并在交付时说明每个产出的文件名与用途。\n\n")
	}
	b.WriteString("通用出图与命名要求：\n")
	b.WriteString("- 每个列出的输出格式都必须对应至少一个真实文件，保存在任务文件夹内，不得只给出图片说明或占位内容。\n")
	b.WriteString("- 文件名以任务名或源文件主名为前缀，清晰体现内容，例如 <任务名>_<输出名称>.png 或 <任务名>_结果.xlsx。\n")
	b.WriteString("- 图形需中文字体显示正常、标注坐标轴与图例、分辨率不低于 300 dpi（PNG 或 PDF）；表格优先输出 Excel（xlsx）或 CSV，保留表头与必要的说明。\n")
	b.WriteString("- 若某项输出不适用于当前数据，请明确说明原因并给出替代方案，不要悄悄省略。\n\n")

	if extra != "" {
		b.WriteString("## 额外要求\n")
		b.WriteString(extra)
		b.WriteString("\n\n")
	}

	b.WriteString("## 交付方式\n")
	b.WriteString("- 完成后用中文简要汇报：使用的数据文件、分析思路、每个输出文件的名称（相对任务文件夹）及其用途，以及关键结论与注意事项。\n")
	b.WriteString("- 汇报时只给出工作区内的相对路径和任务名，不要输出本机绝对磁盘路径。\n")

	return b.String()
}

// cleanName 去掉首尾空白，并只保留路径的最后一级名称，
// 避免调用方误传入绝对路径时把本机路径带入提示。
func cleanName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\\", "/")
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	if len(s) >= 2 && s[1] == ':' {
		s = s[2:]
	}
	return strings.TrimSpace(s)
}

// cleanOutputs 清洗字符串列表：去空白、去重；keepOrder。仅数据文件名时 cleaned 会做 path 取末级。
func cleanOutputs(in []string, isFileName bool) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		if isFileName {
			s = cleanName(s)
		} else {
			s = strings.TrimSpace(s)
		}
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
