#!/usr/bin/env sh
# AI-R MCP server launcher (POSIX).
# Uses .venv/bin/python next to this script when present, otherwise `python3`.
# Arguments are passed through, e.g.:
#   ./start_mcp.sh --transport streamable-http --host 127.0.0.1 --port 8765
set -e
HERE="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
if [ -x "$HERE/.venv/bin/python" ]; then
    PY="$HERE/.venv/bin/python"
elif [ -x "$HERE/.venv/Scripts/python.exe" ]; then
    PY="$HERE/.venv/Scripts/python.exe"
else
    PY="python3"
fi
exec "$PY" "$HERE/mcp_server.py" "$@"
