# AI-R

用 R 脚本处理数据/文本文件的个人工作区，已改造成**任何 MCP 兼容 agent 都可接入**的项目。
工作约定见 [AGENTS.md](AGENTS.md)（唯一事实来源）；Claude Code 入口见 [CLAUDE.md](CLAUDE.md)。

## 目录结构

```
AI-R/
├── AGENTS.md              工作约定（R1–R4、路径约定、MCP 接入说明）
├── CLAUDE.md              指向 AGENTS.md 的 Claude Code 入口
├── mcp_server.py          MCP 服务（工具：run_r、list_tasks；stdio / streamable-http）
├── r_runner.py            共用 R 执行层 + 命令行入口
├── requirements.txt       锁定直接依赖（mcp==2.1.1、uvicorn）
├── start_mcp.bat / .sh    启动器（自动使用同目录 .venv）
├── docs/mcp-configs/      各客户端配置模板（占位符，不写死本机路径）
├── tests/smoke_test.py    最小自检
└── working_place/         任务归档区：一个任务 = 一个子文件夹（含 3 个历史任务）
```

## 新机器一键初始化

需要：Python 3.10+（本项目在 3.14.5 上验证）与 R（`Rscript` 需在 `PATH`，或设置 `RSCRIPT_PATH`）。

```bash
# 在项目根目录
python -m venv .venv
.venv\Scripts\python -m pip install -r requirements.txt    # Windows
# .venv/bin/python -m pip install -r requirements.txt       # macOS / Linux
```

（R 包依赖视任务而定，当前历史任务使用 ggplot2、openxlsx、dplyr 等，自行在 R 中 `install.packages()`。）

## 启动方式

### stdio（本地客户端默认）

```bat
start_mcp.bat
```

或直接：

```bash
.venv\Scripts\python mcp_server.py
```

客户端会把该命令作为子进程拉起，无需手动常驻。

### streamable-http（本地或远端客户端）

```bash
.venv\Scripts\python mcp_server.py --transport streamable-http --host 127.0.0.1 --port 8765
```

端点：`http://127.0.0.1:8765/mcp`。

设置 `AI_R_TOKEN` 后，所有请求必须携带 `Authorization: Bearer <token>`：

```bash
set AI_R_TOKEN=your-secret
start_mcp.bat --transport streamable-http
```

CLI 参数：`--transport {stdio,streamable-http}`、`--host`（默认 `127.0.0.1`）、`--port`（默认 `8765`）、`--path`（默认 `/mcp`）。

## 环境变量

| 变量 | 作用 | 默认 |
|---|---|---|
| `AI_R_HOME` | 项目根目录 | 服务端脚本所在目录 |
| `RSCRIPT_PATH` | `Rscript` 可执行文件路径 | 在 `PATH` 中查找 |
| `AI_R_TOKEN` | HTTP 模式 Bearer Token；未设置则不校验 | 空 |
| `AI_R_TRANSPORT` / `AI_R_HOST` / `AI_R_PORT` / `AI_R_HTTP_PATH` | 对应 CLI 参数的默认值 | `stdio` / `127.0.0.1` / `8765` / `/mcp` |

## 命令行直接跑 R

```bash
.venv\Scripts\python r_runner.py "working_place/<任务>/<脚本>.R" --timeout 300
```

脚本路径必须在项目目录内，相对路径以项目根目录为基准。

## 接入客户端

`docs/mcp-configs/` 提供各客户端模板（请把 `<PROJECT_DIR>` 替换为项目实际目录，或使用客户端支持的工作区变量）：

- `claude-code.mcp.json` → 项目根 `.mcp.json`
- `vscode.mcp.json` → 项目 `.vscode/mcp.json`（本仓库已内置一份使用 `${workspaceFolder}` 的版本）
- `cursor.mcp.json` → 项目 `.cursor/mcp.json`
- `codex.config.toml` → `~/.codex/config.toml` 的 `[mcp_servers.AI-R]` 片段
- `generic-stdio.json` / `generic-streamable-http.json` → 其他 MCP 客户端

## 自检

```bash
.venv\Scripts\python tests\smoke_test.py
```

覆盖：服务可导入且工具齐全、`run_r` 执行中文/空格/括号路径脚本、路径穿越拒绝、超时终止、HTTP 模式连通与鉴权、临时文件清理。
