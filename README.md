# AI-R

**让 AI Agent 直接驾驭 R 语言数据分析的本地工作区。**

把原始数据放进工作区，让任意支持 MCP 的 AI Agent 自动建档、编写 R 脚本、运行分析并生成图表与报告；普通用户使用开箱即用的桌面软件管理任务与预览产出，开发者可直接使用无界面 MCP / CLI 层自由集成。

[核心亮点](#核心亮点) · [界面预览](#界面预览) · [双层架构](#双层架构) · [快速开始](#快速开始) · [更新日志](CHANGELOG.md) · [网页版更新日志](https://shan-mao.github.io/AI-R/changelog.html) · [完整使用文档](docs/usage.md) · [工作约定](AGENTS.md)

![AI-R 任务文件与图表预览](docs/images/files-light.png)

---

## 核心亮点

- **开箱即用的桌面工作区**：像文件浏览器一样管理 `working_place/` 任务目录，支持复选框及 Ctrl/Shift **多选批量操作**，实时自动刷新 Agent 生成的新文件，内置图片、表格、Markdown 与 R 脚本预览，并可一键拼装标准化中文 **AI 工作提示词**。
- **内置 R 包管理与多平台商店（v0.1.1）**：侧栏直接管理已装包（区分用户包与系统内置包、支持本地 `.zip`/`.tar.gz`/`.tgz` 安装），内置 R-universe、CRAN、Bioconductor、rOpenSci、Tidyverse 与 Posit P3M 共 9 个平台源与 CRAN Task Views 官方分类，支持分离式源管理、分页、本地 R 版本展示与不兼容标红，底部附带可折叠流式终端。
- **原生 MCP 一键接入**：内置 `streamable-http` 与 `stdio` 双模式 MCP 服务（提供 `list_tasks` 与 `run_r` 工具），打开软件即自动托管并支持一键复制客户端配置与接入提示，兼容 Claude Code、Cursor、VS Code、Codex、Cline、Zed 等客户端。
- **标准化任务归档（R1–R4）**：一个任务对应一个子文件夹，源文件、R 脚本与全部产出集中存放；脚本强制基于项目根与相对路径，目录可随时迁移、复现与分享。
- **流式 R 终端与无黑窗体验**：内建实时流式终端查看 `stdout` / `stderr`、退出码与耗时；所有外部进程（`Rscript`、Python、`winget`）均静默后台启动，不弹出终端黑窗；支持最小化到系统托盘后台保留 MCP 服务。
- **7 套双模式主题 + 自由定制**：内置浅色 / 深色 / 跟随系统切换，以及 **经典 R、琥珀金、极光靛、暖纸陶土、林松绿、石板灰、渐变马赛克（特殊样式）** 7 套预设主题，并支持对背景、卡片、正文、主色、辅助色与强调色进行实时自定义。

---

## 界面预览

### 主题外观与「渐变马赛克」特殊样式
支持浅色/深色独立调色，选中 **渐变马赛克** 后界面画布、高亮控件与左上角品牌图标联动呈现棱镜砖块质感。

![AI-R 外观设置与渐变马赛克深色主题](docs/images/mosaic-dark.png)

### R 脚本流式运行终端
选择任意任务脚本即可直接运行，实时查看输出日志、依赖加载状态、退出码与执行耗时。

![AI-R R 脚本运行终端](docs/images/run-r.png)

### 一键接入 Agent 与 MCP 服务托管
自动启动本地 MCP HTTP 服务并生成带 Bearer Token 的客户端配置 JSON 与接入提示词，服务状态与调用日志一目了然。

![AI-R 接入 Agent 与 MCP 服务面板](docs/images/agent-mcp.png)

---

## 双层架构

| 目录 | 定位 | 适合人群 |
|---|---|---|
| **`gui/`** | 基于 Wails（Go + WebView2）的桌面客户端，负责任务浏览、图表预览、运行 R、主题外观、环境检测与 MCP 服务托管 | 普通用户 |
| **`core/`** | 无界面核心层，包含 MCP 服务（`mcp_server.py`）、R 执行器（`r_runner.py`）、配置模板与自检脚本 | 开发者 / AI Agent |
| **`working_place/`** | 本地任务归档区（已 `.gitignore`，不随仓库发布） | 任务数据与产出 |

---

## 快速开始

### 桌面软件（普通用户）
1. 下载并运行 Windows 安装包 **`AI-R-amd64-installer.exe`**，按中文向导完成安装（自动创建桌面与开始菜单快捷方式）。
2. 启动 **AI-R**，选择或自动探测工作区目录，并在 **设置 → 环境设置** 中一键检测/安装 R 与 Python `.venv` 环境（缺失也不影响浏览与管理任务）。
3. 在 **接入 Agent** 页复制配置 JSON 或接入提示到你的 AI 工具，即可开始分析。

### 核心层 CLI / MCP（开发者）
```bash
python -m venv .venv
.venv\Scripts\python -m pip install -r core/requirements.txt
core\start_mcp.bat --transport streamable-http --port 8765
```

> 完整的安装配置、各客户端接入模板、GUI 构建步骤与环境变量说明，请参阅 **[docs/usage.md](docs/usage.md)**。
> 版本更新内容请参阅 **[CHANGELOG.md](CHANGELOG.md)** 或独立网页版 **[更新日志](https://shan-mao.github.io/AI-R/changelog.html)**。
> 所有 AI Agent 共享的任务目录与路径约定，请参阅 **[AGENTS.md](AGENTS.md)**（唯一事实来源）。
