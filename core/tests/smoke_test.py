"""Minimal smoke test for the AI-R MCP workspace.

Run (from the repo root):
    .venv\\Scripts\\python core\\tests\\smoke_test.py

Covers:
1. mcp_server imports and exposes run_r + list_tasks
2. run_r executes a tiny R script from a path with Chinese chars, spaces and parentheses
3. path traversal outside the project is refused
4. timeout fires and terminates the R process
5. streamable-http mode starts, enforces the bearer token when configured, answers
   a real MCP handshake + tool call, and shuts down cleanly
6. temporary test files are removed afterwards
"""

from __future__ import annotations

import asyncio
import json
import os
import shutil
import socket
import subprocess
import sys
import time
import uuid
from pathlib import Path

CORE = Path(__file__).resolve().parent.parent
ROOT = CORE.parent
if str(CORE) not in sys.path:
    sys.path.insert(0, str(CORE))

import mcp_server  # noqa: E402
import r_runner  # noqa: E402

PASS: list[str] = []
FAIL: list[str] = []


def check(name: str, cond: bool, detail: str = "") -> None:
    status = "PASS" if cond else "FAIL"
    print(f"[{status}] {name}" + (f" -- {detail}" if detail else ""))
    (PASS if cond else FAIL).append(name)


def free_port() -> int:
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


def test_imports_and_tools() -> None:
    server = mcp_server.build_server()

    async def _list():
        return await server.list_tools()

    tools = asyncio.run(_list())
    names = sorted(t.name for t in tools)
    check("server imports, tools = ['list_tasks', 'run_r']", names == ["list_tasks", "run_r"], str(names))
    check("instructions present", bool(server.instructions) and "run_r" in server.instructions)
    check("resolve_project_root == repo root", r_runner.resolve_project_root() == ROOT.resolve())


def test_run_r_and_safety(tmp_task: Path) -> None:
    ok_script = tmp_task / "test(中文 路径).R"
    ok_script.write_text(
        'cat("你好 AI-R\\n"); cat("cwd=", getwd(), "\\n"); cat("home=", Sys.getenv("AI_R_HOME"), "\\n")',
        encoding="utf-8",
    )
    rel = ok_script.relative_to(ROOT).as_posix()
    res = r_runner.run_r_script(rel, timeout=60)
    stdout = res.get("stdout", "")
    check(
        "run_r works on Chinese/space/paren path",
        res["ok"] and res["exit_code"] == 0 and "你好 AI-R" in stdout and "cwd=" in stdout,
        f"exit={res['exit_code']} err={res['stderr']!r}",
    )
    check("AI_R_HOME exported to R", str(ROOT.resolve()) in stdout)

    # traversal
    for bad in ["../outside.R", "C:/Windows/win.ini", str(ROOT.parent / "x.R")]:
        r = r_runner.run_r_script(bad)
        check(f"traversal rejected: {bad}", (not r["ok"]) and bool(r["error"]) and r["exit_code"] is None, r["error"] or "")

    # timeout
    slow = tmp_task / "sleep.R"
    slow.write_text('cat("start\\n"); Sys.sleep(30); cat("never")', encoding="utf-8")
    t0 = time.perf_counter()
    r = r_runner.run_r_script(str(slow), timeout=1.5)
    elapsed = time.perf_counter() - t0
    check(
        "timeout triggers and kills child",
        r["timed_out"] and r["ok"] is False and elapsed < 10,
        f"timed_out={r['timed_out']} elapsed={elapsed:.1f}s",
    )

    # failing script
    bad = tmp_task / "fail.R"
    bad.write_text('stop("boom")', encoding="utf-8")
    r = r_runner.run_r_script(str(bad))
    check("non-zero exit reported", r["ok"] is False and r["exit_code"] != 0 and "boom" in r["stderr"])


def test_list_tasks_in_process() -> None:
    # working_place/ is local user data (not in the repo), so create a temp
    # task folder for the check and remove it afterwards.
    place = ROOT / "working_place"
    place.mkdir(exist_ok=True)
    tmp_task = place / f"_tmp_smoke_task_{uuid.uuid4().hex[:8]}"
    tmp_task.mkdir()
    try:
        (tmp_task / "demo.txt").write_text("hi", encoding="utf-8")
        server = mcp_server.build_server()

        async def _call():
            return await server.call_tool("list_tasks", {})

        res = asyncio.run(_call())
        payload = res.structured_content
        if payload is None:
            payload = json.loads(res.content[0].text)
        names = {t["name"] for t in payload["tasks"]}
        check("list_tasks sees newly created task", tmp_task.name in names, str(sorted(names)))
    finally:
        shutil.rmtree(tmp_task, ignore_errors=True)


def _http_ready(url: str, headers: dict[str, str]) -> int | None:
    import httpx2

    try:
        r = httpx2.get(url, headers=headers, timeout=1)
        return r.status_code
    except Exception:
        return None


async def _http_client_roundtrip(url: str, token: str) -> tuple[bool, list[str], bool]:
    from mcp import ClientSession
    from mcp.client.streamable_http import create_mcp_http_client, streamable_http_client

    async with create_mcp_http_client(headers={"Authorization": f"Bearer {token}"}) as hc:
        async with streamable_http_client(url, http_client=hc) as streams:
            r, w = streams[0], streams[1]
            async with ClientSession(r, w) as sess:
                await sess.initialize()
                tools = await sess.list_tools()
                res = await sess.call_tool("list_tasks", {})
                return (not getattr(res, "isError", False)), [t.name for t in tools.tools], True


def test_http_mode(tmp_task: Path) -> None:
    token = f"smoke-{uuid.uuid4().hex[:8]}"
    port = free_port()
    env = dict(os.environ)
    env["AI_R_TOKEN"] = token
    proc = subprocess.Popen(
        [sys.executable, str(CORE / "mcp_server.py"), "--transport", "streamable-http", "--port", str(port)],
        cwd=str(ROOT),
        env=env,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    url = f"http://127.0.0.1:{port}/mcp"
    try:
        deadline = time.time() + 20
        status_ok = None
        while time.time() < deadline:
            code = _http_ready(url, {"Authorization": f"Bearer {token}"})
            if code is not None and code != 401:
                status_ok = code
                break
            time.sleep(0.3)
        check("http server comes up", status_ok is not None, f"status={status_ok}")

        no_tok = _http_ready(url, {})
        wrong = _http_ready(url, {"Authorization": "Bearer wrong"})
        check("http rejects missing/wrong token (401)", no_tok == 401 and wrong == 401, f"{no_tok}/{wrong}")

        ok, tool_names, _ = asyncio.run(_http_client_roundtrip(url, token))
        check("http MCP handshake + tool call", ok and sorted(tool_names) == ["list_tasks", "run_r"], str(tool_names))

        # run a real R script over HTTP
        script = tmp_task / "http_ok.R"
        script.write_text('cat("http-hello\\n")', encoding="utf-8")
        rel = script.relative_to(ROOT).as_posix()

        async def _run():
            from mcp import ClientSession
            from mcp.client.streamable_http import create_mcp_http_client, streamable_http_client

            async with create_mcp_http_client(headers={"Authorization": f"Bearer {token}"}) as hc:
                async with streamable_http_client(url, http_client=hc) as streams:
                    r, w = streams[0], streams[1]
                    async with ClientSession(r, w) as sess:
                        await sess.initialize()
                        return await sess.call_tool("run_r", {"script_path": rel, "timeout": 60})

        res = asyncio.run(_run())
        payload = res.structured_content
        if payload is None:
            payload = json.loads(res.content[0].text)
        check("http run_r executes R", bool(payload.get("ok")) and "http-hello" in payload.get("stdout", ""), str(payload)[:160])
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=8)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait(timeout=5)
        check("http server exits cleanly", proc.poll() is not None)


def main() -> int:
    place = ROOT / "working_place"
    place_existed = place.exists()
    before = {p.name for p in place.iterdir()} if place_existed else set()

    tmp_task = CORE / "tests" / f"_tmp_smoke_{uuid.uuid4().hex[:8]}(中文 路径)"
    tmp_task.mkdir(parents=True, exist_ok=False)
    try:
        test_imports_and_tools()
        test_run_r_and_safety(tmp_task)
        test_list_tasks_in_process()
        test_http_mode(tmp_task)
    finally:
        shutil.rmtree(tmp_task, ignore_errors=True)
    check("temporary test dir removed", not tmp_task.exists())
    after = {p.name for p in place.iterdir()} if place.exists() else set()
    check("working_place untouched by test", after == before, f"before={sorted(before)} after={sorted(after)}")

    print(f"\n{len(PASS)} passed, {len(FAIL)} failed")
    if FAIL:
        print("FAILED:", FAIL)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
