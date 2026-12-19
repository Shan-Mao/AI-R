@echo off
setlocal
rem AI-R MCP server launcher (core/ layout).
rem Uses the repo-root .venv\Scripts\python.exe when present,
rem otherwise falls back to `python` on PATH. All arguments are passed through:
rem   core\start_mcp.bat                              (stdio)
rem   core\start_mcp.bat --transport streamable-http --port 8765

set "CORE=%~dp0"
if "%CORE:~-1%"=="\" set "CORE=%CORE:~0,-1%"
for %%I in ("%CORE%\..") do set "ROOT=%%~fI"

if exist "%ROOT%\.venv\Scripts\python.exe" (
    set "PY=%ROOT%\.venv\Scripts\python.exe"
) else (
    set "PY=python"
)

"%PY%" "%CORE%\mcp_server.py" %*
exit /b %ERRORLEVEL%
