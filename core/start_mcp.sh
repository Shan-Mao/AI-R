#!/usr/bin/env sh
# AI-R MCP server launcher (POSIX, core/ layout).
# Uses the repo-root .venv python when present, otherwise `python3`.
# Arguments are passed through, e.g.:
#   ./core/start_mcp.sh --transport streamable-http --host 127.0.0.1 --port 8765
set -e
CORE="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
ROOT="$(CDPATH= cd -- "$CORE/.." && pwd)"
if [ -x "$ROOT/.venv/bin/python" ]; then
    PY="$ROOT/.venv/bin/python"
elif [ -x "$ROOT/.venv/Scripts/python.exe" ]; then
    PY="$ROOT/.venv/Scripts/python.exe"
else
    PY="python3"
fi
exec "$PY" "$CORE/mcp_server.py" "$@"
