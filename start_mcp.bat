@echo off
setlocal
rem AI-R MCP server launcher.
rem Uses .venv\Scripts\python.exe next to this script when present,
rem otherwise falls back to `python` on PATH. All arguments are passed through:
rem   start_mcp.bat                              (stdio)
rem   start_mcp.bat --transport streamable-http --port 8765

set "HERE=%~dp0"
if "%HERE:~-1%"=="\" set "HERE=%HERE:~0,-1%"

if exist "%HERE%\.venv\Scripts\python.exe" (
    set "PY=%HERE%\.venv\Scripts\python.exe"
) else (
    set "PY=python"
)

"%PY%" "%HERE%\mcp_server.py" %*
exit /b %ERRORLEVEL%
