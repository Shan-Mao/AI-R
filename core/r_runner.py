"""Shared R execution layer for the AI-R workspace.

Both the MCP server (``mcp_server.py``) and the command line entry point use the
helpers in this module, so behaviour is identical no matter how an agent runs R.

Conventions
-----------
* Project root: ``AI_R_HOME`` environment variable if set, otherwise the parent
  of this ``core/`` directory (or the directory containing this file when
  copied standalone). Nothing in this module hardcodes a machine specific path.
* R interpreter: ``RSCRIPT_PATH`` environment variable if set, otherwise
  ``Rscript`` looked up on ``PATH``.
* Working directory: every script is executed with ``cwd`` set to the project
  root. Scripts should therefore locate files relative to the project root
  (or via ``Sys.getenv("AI_R_HOME")``), never via hardcoded absolute paths.
* Security: the resolved script path must live inside the project root.
"""

from __future__ import annotations

import os
import shutil
import subprocess
import sys
import time
from pathlib import Path
from typing import Any

DEFAULT_TIMEOUT = 300  # seconds


def resolve_project_root() -> Path:
    """Return the AI-R project root directory (never hardcoded).

    Order: ``AI_R_HOME`` env var -> parent of this ``core/`` directory when the
    repo layout is present -> the directory containing this file.
    """
    env = os.environ.get("AI_R_HOME", "").strip()
    if env:
        return Path(env).expanduser().resolve()
    here = Path(__file__).resolve().parent
    if here.name == "core":
        return here.parent
    return here


def resolve_rscript() -> str:
    """Return the Rscript executable to use."""
    env = os.environ.get("RSCRIPT_PATH", "").strip()
    if env:
        return env
    found = shutil.which("Rscript")
    if found:
        return found
    raise FileNotFoundError(
        "找不到 Rscript：请把 R 的 bin 目录加入 PATH，或设置环境变量 RSCRIPT_PATH。"
    )


def build_r_env(project_root: Path) -> dict[str, str]:
    """Build the child environment for Rscript.

    On Windows the inherited ``LC_CTYPE`` / ``LANG`` values (often ``C.UTF-8``
    from Git Bash) trigger R's "Setting LC_CTYPE=C.UTF-8 failed" startup
    warning. Dropping them lets R pick its native UTF-8 locale and keeps the
    stderr output clean. ``AI_R_HOME`` is always exported so scripts can build
    portable paths with ``Sys.getenv("AI_R_HOME")``.
    """
    env = dict(os.environ)
    for key in ("LC_CTYPE", "LC_ALL", "LANG"):
        env.pop(key, None)
    env["AI_R_HOME"] = str(project_root)
    return env


def resolve_script_path(script_path: str, project_root: Path) -> Path:
    """Resolve ``script_path`` and verify it stays inside ``project_root``.

    Relative paths are interpreted relative to the project root. Raises
    ``PermissionError`` when the resolved path escapes the project root and
    ``FileNotFoundError`` when the script does not exist.
    """
    if not script_path or not str(script_path).strip():
        raise ValueError("script_path 不能为空")
    candidate = Path(script_path).expanduser()
    if not candidate.is_absolute():
        candidate = project_root / candidate
    resolved = candidate.resolve()
    try:
        resolved.relative_to(project_root)
    except ValueError:
        raise PermissionError(
            f"拒绝执行项目目录之外的脚本: {script_path!r}（允许范围: {project_root}）"
        ) from None
    if not resolved.exists():
        raise FileNotFoundError(f"R 脚本不存在: {resolved}")
    if not resolved.is_file():
        raise ValueError(f"不是文件: {resolved}")
    return resolved


def _kill_tree(proc: subprocess.Popen[str]) -> None:
    """Best-effort termination of the Rscript process tree."""
    if os.name == "nt":
        try:
            subprocess.run(
                ["taskkill", "/F", "/T", "/PID", str(proc.pid)],
                capture_output=True,
                timeout=15,
            )
        except Exception:
            proc.kill()
    else:
        try:
            proc.kill()
        except Exception:
            pass


def run_r_script(
    script_path: str,
    timeout: int | float = DEFAULT_TIMEOUT,
    *,
    project_root: Path | None = None,
) -> dict[str, Any]:
    """Run an R script and return a structured result.

    The returned dict always contains: ``ok``, ``exit_code``, ``stdout``,
    ``stderr``, ``timed_out``, ``duration_ms``, ``script_path``, ``cwd``,
    ``error``.
    """
    root = project_root or resolve_project_root()
    result: dict[str, Any] = {
        "ok": False,
        "exit_code": None,
        "stdout": "",
        "stderr": "",
        "timed_out": False,
        "duration_ms": 0,
        "script_path": str(script_path),
        "cwd": str(root),
        "error": None,
    }

    try:
        script = resolve_script_path(script_path, root)
    except (PermissionError, FileNotFoundError, ValueError) as exc:
        result["error"] = str(exc)
        return result

    try:
        timeout_s = float(timeout)
        if timeout_s <= 0:
            raise ValueError
    except (TypeError, ValueError):
        result["error"] = f"无效的 timeout: {timeout!r}"
        return result

    try:
        rscript = resolve_rscript()
    except FileNotFoundError as exc:
        result["error"] = str(exc)
        return result

    result["script_path"] = str(script)
    started = time.perf_counter()
    try:
        proc = subprocess.Popen(
            [rscript, str(script)],
            cwd=str(root),
            env=build_r_env(root),
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            encoding="utf-8",
            errors="replace",
        )
        try:
            stdout, stderr = proc.communicate(timeout=timeout_s)
            result["exit_code"] = proc.returncode
            result["ok"] = proc.returncode == 0
        except subprocess.TimeoutExpired:
            _kill_tree(proc)
            try:
                stdout, stderr = proc.communicate(timeout=10)
            except Exception:
                stdout, stderr = "", ""
            result["timed_out"] = True
            result["error"] = f"运行超时（>{timeout_s:g} 秒），已终止 R 进程。"
            result["stderr"] = (stderr or "").strip()
            result["stdout"] = (stdout or "").strip()
            result["duration_ms"] = int((time.perf_counter() - started) * 1000)
            return result
        result["stdout"] = stdout or ""
        result["stderr"] = stderr or ""
    except OSError as exc:
        result["error"] = f"无法启动 Rscript: {exc}"
    result["duration_ms"] = int((time.perf_counter() - started) * 1000)
    return result


def format_result(result: dict[str, Any]) -> str:
    """Human readable rendering used by the command line entry point."""
    lines = ["===== R 输出 =====", result.get("stdout", "")]
    if result.get("stderr"):
        lines += ["===== R 错误/警告 =====", result["stderr"]]
    if result.get("error"):
        lines += ["===== 错误 =====", result["error"]]
    if result.get("timed_out"):
        lines.append("===== 状态: 超时 =====")
    lines.append(f"===== 退出代码: {result.get('exit_code')} =====")
    lines.append(f"===== 耗时: {result.get('duration_ms')} ms =====")
    return "\n".join(lines)


def _main(argv: list[str] | None = None) -> int:
    import argparse

    parser = argparse.ArgumentParser(description="运行 AI-R 项目内的 R 脚本")
    parser.add_argument("script_path", help="R 脚本路径（相对项目根目录，或项目内绝对路径）")
    parser.add_argument(
        "--timeout",
        type=float,
        default=DEFAULT_TIMEOUT,
        help=f"超时秒数（默认 {DEFAULT_TIMEOUT}）",
    )
    args = parser.parse_args(argv)

    result = run_r_script(args.script_path, args.timeout)
    print(format_result(result))
    if result["ok"]:
        return 0
    return int(result["exit_code"]) if result["exit_code"] else 1


if __name__ == "__main__":
    sys.exit(_main())
