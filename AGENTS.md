# AGENTS.md — AI-R 项目工作约定（所有 agent 共享）

> 这是本项目**唯一的事实来源**，适用于接入本项目的所有 agent 与工具（Claude Code、Codex、Cursor、VS Code/Copilot、Cline、Zed 等）。
> 修改本文件 = 修改以后所有任务与所有 agent 的默认工作方式。

## 项目定位

`AI-R` 是一个用 R 脚本处理数据/文本文件的个人工作区。项目根目录不是固定路径：由环境变量 `AI_R_HOME` 指定，未设置时为项目文件所在目录（MCP 服务端会自动推导）。

运行 R 一律通过以下任一入口（等价于 `Rscript <脚本路径>`，且都以项目根目录为工作目录）：

- MCP 工具 `run_r(script_path, timeout=300)`（推荐；任何支持 MCP 的 agent 均可接入）
- 命令行：`python core/r_runner.py <脚本路径> [--timeout 秒]`

## 目录结构约定

| 目录 | 用途 |
|---|---|
| 项目根目录（`AI_R_HOME`，含本文件） | 只放**待分派的原始文件**以及运行环境、约定文件 |
| `core/` | 开发者功能层：MCP 服务 `core/mcp_server.py`、R 执行 `core/r_runner.py`、依赖与客户端配置模板、自检 |
| `gui/` | 傻瓜式桌面软件（Wails，Go + 前端）：文件浏览、运行 R、主题、Agent 接入配置与更新入口；不依赖 Python（仅 MCP 需要） |
| `working_place/`（工作区） | 所有被处理文件的正式归档区：**一个任务 = 一个子文件夹**，源文件 + R 脚本 + 全部产出集中存放 |
| `working_place/<文件主名>/` | 单个任务的归档区 |

## 核心管理规则（对某个文件下达处理/分析指令时，必须遵守）

**R1 建文件夹**
在 `working_place/` 下建立与"该文件主名"同名的子文件夹。
- 文件夹名 = 原文件名去掉最后一级扩展名。
  例：`material_list_2026-05-15_15.34.37.txt` → `working_place/material_list_2026-05-15_15.34.37/`
- 该子文件夹**已存在则直接复用**，不重复创建、不重命名。

**R2 移入原文件**
把原文件从当前位置（通常在项目根目录）**移动（mv），不是复制**到 R1 的子文件夹内。
- 原文件若已经在 `working_place/` 的某个子文件夹内，则跳过本步，不再移动。

**R3 脚本与产出同目录**
与该文件相关的**所有 R 脚本**和**所有产出**一律写入 R1 的同一个子文件夹。
- R 脚本命名：`<文件主名>_analysis.R`；同任务多个脚本按用途加后缀，如 `<文件主名>_clean.R`、`<文件主名>_chart.R`。
- 产出命名沿用源文件主名以便辨识，如 `<文件主名>_结果.xlsx`、`<文件主名>_chart.png`。

**R4 路径只依赖项目根（可移植，新任务必须遵守）**
- 新任务的 R 脚本**禁止写死绝对路径**（例如 `c:/E/AI-R/...`）。
- 脚本工作目录固定为项目根目录（`run_r` 与 `core/r_runner.py` 都强制如此），因此可直接写相对路径，或在 R 中拼接项目根：

  ```r
  root   <- Sys.getenv("AI_R_HOME")                       # 项目根，服务已导出
  folder <- file.path(root, "working_place", "<文件主名>")  # 该任务子文件夹
  fin    <- file.path(folder, "<源文件全名>")
  fout   <- file.path(folder, "<文件主名>_结果.xlsx")
  ```

- 可以使用正斜杠 `/`；文件名与路径可含中文、空格、括号等字符。

## 执行流程（收到"对某文件 X 进行处理"类指令时，按序执行）

1. 定位 X 的当前路径；若不存在，先向用户确认文件位置，不要臆造。
2. 若 X 不在 `working_place/` 内：按 R1 在 `working_place/` 建（或复用）同主名子文件夹，按 R2 将 X 移入。
3. 在该子文件夹内按 R3、R4 新建/修改 R 脚本，把输入读取与输出写入都指向该子文件夹。
   - 脚本保存为 **UTF-8**（No BOM 已在本环境验证可用；若你的编辑器习惯带 BOM，请用 `encoding="utf-8"` 写入）。
4. 用 `run_r`（或 `python core/r_runner.py <相对路径>`）运行脚本，核对 `stdout`、`stderr` 与退出代码；超时默认 300 秒，可按需传 `timeout`。
5. 交付时用最终路径说明结果，路径应都在 `working_place/<文件主名>/` 下。

## 处理"已归档任务"的后续指令

当指令针对的文件已经位于 `working_place/` 某个子文件夹内时：
- 不移动文件、不改文件夹名，直接在**原子文件夹内**增改脚本、写入新增产出；
- 既有脚本内的路径若沿用旧写法（绝对路径），按"历史脚本不修改"原则保持原样；**新写入的脚本**仍按 R4 使用相对路径 / `AI_R_HOME`。

## 历史遗留（不修改）

- `working_place/materail_list/`（目录名为历史拼写错误，与源文件名 `material_list...` 不一致）以及 `working_place/P020261109323821273144(CPI)/`、`working_place/卫生系统人员统计/` 中的现有文件**全部保持原样**，不要为了套用命名规则而改名、移动或修改。
- 这些历史 R 脚本内可能仍含旧绝对路径 `c:/E/AI-R/...`；它们不是新任务的模板，也不需要修正。

## 通过 MCP 接入（任何 agent）

服务端 `core/mcp_server.py` 提供两个工具：

| 工具 | 说明 |
|---|---|
| `run_r(script_path, timeout=300)` | 运行**项目目录内**的 R 脚本。`script_path` 可相对项目根目录，或为项目内绝对路径；项目外路径（`../`、绝对外路径等）会被拒绝。返回结构化结果：`ok`、`exit_code`、`stdout`、`stderr`、`timed_out`、`duration_ms`、`script_path`、`cwd`、`error`。 |
| `list_tasks()` | 只读列出 `working_place/` 下的任务目录及文件概览（名称、相对路径、文件数、文件清单、大小、修改时间）。 |

传输方式：
- `stdio`（默认）：本地客户端拉起 `python core/mcp_server.py`。
- `streamable-http`：`python core/mcp_server.py --transport streamable-http --host 127.0.0.1 --port 8765`，端点 `/mcp`；如设置环境变量 `AI_R_TOKEN`，请求需带 `Authorization: Bearer <token>`。

本文件中的规则同时通过 MCP `instructions` 下发给接入的 agent，因此即使客户端不自动读取 `AGENTS.md`，agent 也能获得工作流摘要。

## 环境变量

| 变量 | 作用 |
|---|---|
| `AI_R_HOME` | 项目根目录；未设置时自动推导（`core/` 脚本的父目录，即项目根）。服务端运行 R 时会把它导出给子进程，供脚本读取。 |
| `RSCRIPT_PATH` | 指定 `Rscript` 可执行文件；未设置时在 `PATH` 中查找 `Rscript`。 |
| `AI_R_TOKEN` | 仅 HTTP 模式：设置后要求 `Authorization: Bearer <AI_R_TOKEN>`。 |
| `AI_R_TRANSPORT` / `AI_R_HOST` / `AI_R_PORT` / `AI_R_HTTP_PATH` | 可选，作为对应 CLI 参数的默认值。 |

## 图形界面（gui/，可选）

普通用户可使用 `gui/build/bin/AI-R.exe`（或在 `gui/` 下 `wails build` 得到）：

- **任务文件**：浏览 `working_place/` 任务与文件，预览图片/文本/CSV/Markdown，支持新建任务/文件夹、重命名、删除、导入文件、用默认程序打开。
- **运行 R**：选择脚本运行，查看 stdout/stderr/退出码/耗时。
- **接入 Agent**：切换 stdio / streamable-http，生成并复制客户端配置 JSON 与"给 Agent 的接入提示"；可启动/停止 MCP 服务。
- **Python 环境**：仅 MCP 需要。缺失时 GUI 会提示并允许打开 Python 下载页或一键安装（winget）并创建 `.venv`、安装 `core/requirements.txt`；不检测通过也不影响其他功能。
- **设置**：主题（浅/深/跟随系统）、强调色、Rscript/Python 路径、项目根、更新源占位字段。
- **生成AI提示词**：任务文件页右下角按钮，按任务/数据文件（可多选）/输出形式/分析预设自动拼装可复制的中文 Agent 指令（以 AGENTS.md 为准，不显示项目绝对路径，仅用任务名与内部文件名）。
- **刷新**：文件列表提供「刷新文件」按钮并自动监听刷新，Agent 通过 MCP 生成的新图表/文件可直接看到。
- **运行 R**：终端面板实时流式显示 R 输出（stdout/stderr）。
- **环境设置（设置页）**：R 与 Python 环境检测、一键安装（winget）/打开下载页；Python 可一键创建 `.venv` 并安装 `core/requirements.txt`。
- **自动启动 MCP**：打开软件即自动启动本地 streamable-http MCP 服务（默认端口 8765，自动生成 Token）；已记 `.ai-r/mcp.pid`，下次打开先接管上次后台服务；Python/R 环境未就绪时静默跳过。关闭窗口时弹出确认——最小化 / 仅关闭界面（不关闭 MCP，可点托盘图标恢复）/ 完全退出；最小化到系统托盘。
- **关于与更新**：版本显示与"检查更新"入口（更新源未配置时提示，自动下载更新后续接入）。

GUI 配置保存在项目根 `.ai-r/gui-settings.json`（已被 `.gitignore` 忽略）。

## 修改约定

直接编辑 `AGENTS.md`。`CLAUDE.md` 只是指向本文件的入口，不要在两处各写一份规则。
