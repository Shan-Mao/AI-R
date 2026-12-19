# CLAUDE.md — AI-R 项目入口

本项目的全部工作约定（目录规则 R1–R4、执行流程、路径约定、MCP 工具说明）统一维护在：

**@AGENTS.md**

开始任何任务前请遵循 `AGENTS.md`。要点速览：

- 运行 R：优先用 MCP 工具 `run_r(script_path, timeout=300)`（或命令行 `python r_runner.py <相对路径>`）。
- 文件归档：`working_place/<文件主名>/`，源文件、R 脚本、产出放同一子文件夹。
- 新任务脚本不要写死绝对路径；使用相对项目根的路径或 `Sys.getenv("AI_R_HOME")`。
- `working_place/` 下的历史遗留目录与脚本保持原样。

本文件仅作 Claude Code 自动加载的入口指针，不要在 `CLAUDE.md` 中追加规则；请直接编辑 `AGENTS.md`。
