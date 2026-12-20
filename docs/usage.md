# AI-R 使用与开发文档

> 返回 [产品介绍 README](../README.md) · 查看 [AI 工作约定 AGENTS.md](../AGENTS.md)

完整工作约定见 [AGENTS.md](../AGENTS.md)（唯一事实来源）；Claude Code 入口见 [CLAUDE.md](../CLAUDE.md)。

## 目录结构

```
AI-R/
├── AGENTS.md                    工作约定（R1–R4、路径约定、MCP 接入说明）
├── CLAUDE.md                    指向 AGENTS.md 的 Claude Code 入口
├── README.md                    产品介绍
├── docs/
│   ├── usage.md                 完整使用与开发文档（本文件）
│   └── images/                  界面截图
├── core/                        开发者功能层（无外观）
│   ├── mcp_server.py            MCP 服务（run_r、list_tasks；stdio / streamable-http）
│   ├── r_runner.py              共用 R 执行层 + 命令行入口
│   ├── requirements.txt         依赖（mcp==2.1.1、uvicorn）
│   ├── start_mcp.bat / .sh      启动器（自动使用仓库根 .venv）
│   ├── docs/mcp-configs/        各客户端配置模板（占位符）
│   └── tests/smoke_test.py      最小自检（18 项）
├── gui/                         桌面软件（Wails）
│   ├── main.go / app.go         Wails 入口与绑定方法
│   ├── internal/                后端模块：workspace/files/runner/pythonenv/mcpservice/settings/updater
│   ├── frontend/                纯静态前端（index.html / style.css / app.js，无构建步骤）
│   ├── build/                   图标与构建产物（build/bin/AI-R.exe）
│   └── wails.json / go.mod
├── working_place/               任务归档区（本地数据，已 gitignore；首次运行自动创建）
└── .ai-r/                       GUI 本地配置与日志（已 gitignore）
```

> `working_place/`（任务数据）与 `.ai-r/`（GUI 配置）属于本机数据，不随仓库发布；首次运行 `run_r` 或 GUI 时会自动创建。

## 两部分怎么用

### 普通用户（桌面软件 `gui/`）

- 推荐运行 Windows 安装包 **`gui/build/bin/AI-R-amd64-installer.exe`**（由 `wails build -platform windows/amd64 -nsis -installscope user` 生成），按中文渐变马赛克向导安装并自动创建桌面与开始菜单快捷方式；便携使用也可直接运行 **`gui/build/bin/AI-R.exe`**。
- 首次使用自动探测项目根目录（exe 所在目录向上查找含 `core/` 与 `working_place/` 的目录；找不到可在“设置/左下角”手动更换）。
- 功能页：
  - **任务文件**：浏览任务与文件（只显示内部文件名）；图片缩略图预览、文本/CSV/R 脚本查看；新建任务/文件夹、重命名、删除、导入文件、打开位置/默认程序；右下角「生成AI提示词」按钮可按任务/数据文件（可多选）/输出形式/分析预设拼装中文 Agent 指令并一键复制（提示词引用 `AGENTS.md`，不显示绝对路径）；文件列表提供「刷新文件」按钮并约每 4 秒自动检测 Agent 生成的新文件；窄窗口下自动改为上下分割布局（文件列表在上、预览在下，文件名单行省略并悬浮显示全名）。界面图标全部为 SVG，不使用 emoji。
  - **运行 R**：选择任意 `.R` 脚本运行，在**终端面板**实时显示 R 输出（stdout/stderr 流式，退出码/耗时汇总）；默认超时 300 秒。
  - **接入 Agent**：默认 `streamable-http`，打开软件时自动启动 MCP 服务（端口 8765，自动生成 Token）；若上次的 MCP 仍在后台运行（`.ai-r/mcp.pid`），重新打开时会直接接管；可切换 `stdio` / `streamable-http`，一键复制客户端配置 JSON 与“给 Agent 的接入提示”；可启动/停止 MCP 服务并查看日志。
  - **设置**：外观（主题：浅色/深色/跟随系统；7 套预设主题：经典 R、琥珀金、极光靛、暖纸陶土、林松绿、石板灰、渐变马赛克（特殊样式），各含浅色与深色配色；自定义主题：可修改背景、卡片、正文、次级文字、主色、辅助色、强调色，浅色/深色各配一套，改色即时生效）、**环境设置**（R 环境检测与一键安装 via winget / 打开 CRAN 下载页；Python 环境检测、一键创建 `.venv` 并安装 `core/requirements.txt`、winget 安装 Python / 打开下载页）、`Rscript`/`Python` 路径、项目根、更新源占位字段。
  - **关于与更新**：版本显示 + “检查更新”（更新源未配置时提示；GitHub Releases 自动下载更新后续接入）。
  - **关闭窗口**：点击关闭按钮弹出确认框，可选「最小化到托盘（保持 MCP 服务在后台运行，点击托盘图标可随时恢复）」「仅关闭界面（不关闭 MCP 服务，退出桌面界面释放内存，下次打开自动接管）」「完全退出（停止 MCP 服务）」。
- 所有外部进程（Rscript、Python、winget、taskkill）均以无窗口方式启动（`CREATE_NO_WINDOW` + `SW_HIDE`），不会弹出终端黑窗。
- Python 环境只在启动/使用 MCP 时需要；R 环境缺失时在设置页「环境设置」中可一键安装。两者未就绪均不影响文件浏览、设置等其余功能，MCP 自动启动会静默跳过。

### 开发者 / agent（`core/`）

新机器初始化（需要 Python 3.10+，本项目在 3.14.5 验证；R 需 `Rscript` 在 PATH 或设 `RSCRIPT_PATH`）：

```bash
python -m venv .venv
.venv\Scripts\python -m pip install -r core/requirements.txt    # Windows
# .venv/bin/python -m pip install -r core/requirements.txt       # macOS / Linux
```

运行 MCP：

```bat
core\start_mcp.bat                                     :: stdio（客户端自动拉起）
core\start_mcp.bat --transport streamable-http --port 8765
```

或：

```bash
.venv\Scripts\python core\mcp_server.py --transport streamable-http --host 127.0.0.1 --port 8765
```

端点 `http://127.0.0.1:8765/mcp`；设置 `AI_R_TOKEN` 后需 `Authorization: Bearer <token>`。

命令行直接跑 R：

```bash
.venv\Scripts\python core\r_runner.py "working_place/<任务>/<脚本>.R" --timeout 300
```

自检：

```bash
.venv\Scripts\python core\tests\smoke_test.py
```

客户端接入模板见 `core/docs/mcp-configs/`：`claude-code.mcp.json`、`vscode.mcp.json`、`cursor.mcp.json`、`codex.config.toml`、`generic-stdio.json`、`generic-streamable-http.json`（把 `<PROJECT_DIR>` 换成项目实际目录）。本仓库 `.vscode/mcp.json` 已配置好（`${workspaceFolder}/core/mcp_server.py`）。

## 构建 GUI（开发者）

需要：Go（本机验证 1.27.5）、Wails CLI v2（本机验证 v2.17.3：`go install github.com/wailsapp/wails/v2/cmd/wails@latest`，国内可设 `GOPROXY=https://goproxy.cn,direct`）、WebView2 Runtime（Win10/11 通常已带）、Node（仅静态前端无需 npm 安装）。

```bash
cd gui
go test ./...
wails build -platform windows/amd64        # 绿色版：gui/build/bin/AI-R.exe
wails build -platform windows/amd64 -nsis -installscope user   # 安装版：gui/build/bin/AI-R-amd64-installer.exe（需 NSIS，安装到 %LOCALAPPDATA%\Programs\AI-R）
```

## 环境变量

| 变量 | 作用 | 默认 |
|---|---|---|
| `AI_R_HOME` | 项目根目录 | 服务端脚本自动推导（`core/` 的父目录） |
| `RSCRIPT_PATH` | `Rscript` 可执行文件路径 | 在 PATH 中查找 |
| `AI_R_TOKEN` | HTTP 模式 Bearer Token；未设置则不校验 | 空 |
| `AI_R_TRANSPORT` / `AI_R_HOST` / `AI_R_PORT` / `AI_R_HTTP_PATH` | 对应 CLI 参数默认值 | `stdio` / `127.0.0.1` / `8765` / `/mcp` |

## 说明

- `working_place/` 为本地任务数据目录（已 `.gitignore`），不随仓库发布；`working_place/<文件主名>/` 存放该任务的全部源文件、脚本与产出。
- GUI 本地设置存在 `.ai-r/gui-settings.json`（已忽略）。
- GitHub Releases 自动更新已预留设置字段与“检查更新”入口，真实下载/替换后续接入。
