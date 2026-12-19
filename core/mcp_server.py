"""AI-R MCP server: run R scripts in the AI-R workspace for any MCP-capable agent.

Transports
----------
* ``stdio`` (default): for local agents (Claude Code, VS Code, Cursor, Codex...).
* ``streamable-http``: binds 127.0.0.1:<port> by default. If the ``AI_R_TOKEN``
  environment variable is set, every request must carry
  ``Authorization: Bearer <AI_R_TOKEN>``.

Run ``python mcp_server.py --help`` for CLI options.
"""

from __future__ import annotations

import argparse
import hmac
import os
import re
from datetime import datetime
from pathlib import Path
from typing import Any

import r_runner
from mcp.server.mcpserver import MCPServer

INSTRUCTIONS = """\
AI-R 是用于运行 R 脚本处理数据/文本文件的个人工作区（项目根目录由服务端自动推导，可用环境变量 AI_R_HOME 覆盖）。
本服务位于 core/mcp_server.py；工作流约定全文见项目根目录的 AGENTS.md。

## 目录约定
- 项目根目录：只放待分派的原始文件、运行环境和约定文件（AGENTS.md）。
- `working_place/<文件主名>/`：每个任务的正式归档区，源文件、R 脚本、全部产出集中在同一个子文件夹。
  - `<文件主名>` = 原文件名去掉最后一级扩展名。
  - 脚本命名 `<文件主名>_analysis.R`（可按用途加后缀，如 `_clean.R`、`_chart.R`）。
  - 产出命名沿用源文件主名，如 `<文件主名>_结果.xlsx`、`<文件主名>_chart.png`。

## 工作流（处理某个文件 X 时）
1. 定位 X；若 X 不在 `working_place/` 内：在 `working_place/` 下建（或复用）与 X 主名同名的子文件夹，并把 X **移动**（不是复制）进去。
2. 在该子文件夹内新建/修改 R 脚本，并新增全部产出。
3. 用 `run_r` 工具运行脚本并核对输出与退出码。

## 路径约定（可移植）
- 新任务的 R 脚本**不要写死绝对路径**：使用相对路径（脚本以项目根目录为工作目录运行），或在 R 中用 `Sys.getenv("AI_R_HOME")` 拼接。
- 示例：`folder <- file.path(Sys.getenv("AI_R_HOME"), "working_place", "<文件主名>")`。
- 脚本保存为 UTF-8（Windows 下如需可加 BOM；本环境已验证无 BOM 亦可）。
- `working_place/` 下已有的历史遗留目录（含 `materail_list` 这类拼写不一致的目录名）保持原样，不要改名或移动；只在其内部继续增改。

## 工具
- `run_r(script_path, timeout=300)`：运行项目内的 R 脚本。`script_path` 可相对项目根目录或为项目内绝对路径，项目外的路径会被拒绝。返回结构化结果：`ok`、`exit_code`、`stdout`、`stderr`、`timed_out`、`duration_ms`、`script_path`、`cwd`、`error`。
- `list_tasks()`：只读列出 `working_place/` 下的任务目录及文件概览。
"""


# ---------------------------------------------------------------------------
# Server construction
# ---------------------------------------------------------------------------

def build_server() -> MCPServer:
    server = MCPServer(name="AI-R", instructions=INSTRUCTIONS)

    @server.tool()
    def run_r(script_path: str, timeout: int = r_runner.DEFAULT_TIMEOUT) -> dict[str, Any]:
        """运行项目目录内的 R 脚本并返回结构化结果（stdout/stderr/退出码/超时/耗时）。"""
        return r_runner.run_r_script(script_path, timeout)

    @server.tool()
    def list_tasks() -> dict[str, Any]:
        """只读列出 working_place/ 下的任务目录及主要文件概览。"""
        root = r_runner.resolve_project_root()
        place = root / "working_place"
        tasks: list[dict[str, Any]] = []
        if place.is_dir():
            for d in sorted(place.iterdir(), key=lambda p: p.name.lower()):
                if not d.is_dir() or d.name.startswith("."):
                    continue
                files = []
                for f in sorted(d.rglob("*")):
                    if f.is_file() and not f.name.startswith("."):
                        files.append(
                            {
                                "name": f.relative_to(d).as_posix(),
                                "size": f.stat().st_size,
                                "modified": datetime.fromtimestamp(f.stat().st_mtime).isoformat(timespec="seconds"),
                            }
                        )
                tasks.append(
                    {
                        "name": d.name,
                        "path": d.relative_to(root).as_posix(),
                        "file_count": len(files),
                        "files": files,
                    }
                )
        return {"project_root": str(root), "working_place": place.as_posix(), "tasks": tasks}

    return server


# ---------------------------------------------------------------------------
# Optional Bearer token middleware for streamable-http
# ---------------------------------------------------------------------------

def _make_token_middleware(token: str):
    expected = f"Bearer {token}".encode("utf-8")

    class BearerTokenMiddleware:
        def __init__(self, app):
            self.app = app

        async def __call__(self, scope, receive, send):
            if scope["type"] == "http":
                headers = scope.get("headers") or []
                auth = b""
                for k, v in headers:
                    if k.lower() == b"authorization":
                        auth = v
                        break
                if not hmac.compare_digest(auth, expected):
                    body = b'{"error":"unauthorized","message":"invalid or missing bearer token"}'
                    await send(
                        {
                            "type": "http.response.start",
                            "status": 401,
                            "headers": [
                                (b"content-type", b"application/json"),
                                (b"www-authenticate", b'Bearer realm="AI-R"'),
                                (b"content-length", str(len(body)).encode()),
                            ],
                        }
                    )
                    await send({"type": "http.response.body", "body": body})
                    return
            await self.app(scope, receive, send)

    return BearerTokenMiddleware


def build_http_app(server: MCPServer, host: str, path: str, token: str | None):
    app = server.streamable_http_app(streamable_http_path=path, host=host)
    if token:
        app.add_middleware(_make_token_middleware(token))
    return app


def _run_http(server: MCPServer, host: str, port: int, path: str, token: str | None) -> None:
    import uvicorn

    app = build_http_app(server, host, path, token)
    config = uvicorn.Config(app, host=host, port=port, log_level="info")
    uvicorn.Server(config).run()


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------

def _parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    p = argparse.ArgumentParser(description="AI-R MCP server")
    p.add_argument(
        "--transport",
        choices=["stdio", "streamable-http"],
        default=os.environ.get("AI_R_TRANSPORT", "stdio"),
        help="传输方式：stdio（默认，本地客户端）或 streamable-http",
    )
    p.add_argument("--host", default=os.environ.get("AI_R_HOST", "127.0.0.1"), help="HTTP 监听地址（默认 127.0.0.1）")
    p.add_argument("--port", type=int, default=int(os.environ.get("AI_R_PORT", "8765")), help="HTTP 端口（默认 8765）")
    p.add_argument("--path", default=os.environ.get("AI_R_HTTP_PATH", "/mcp"), help="HTTP 路径（默认 /mcp）")
    return p.parse_args(argv)


def main(argv: list[str] | None = None) -> None:
    args = _parse_args(argv)
    server = build_server()
    if args.transport == "stdio":
        server.run(transport="stdio")
    else:
        token = os.environ.get("AI_R_TOKEN", "").strip() or None
        _run_http(server, args.host, args.port, args.path, token)


if __name__ == "__main__":
    main()
