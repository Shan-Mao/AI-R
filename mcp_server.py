from mcp.server.mcpserver import MCPServer
import subprocess

server = MCPServer("AI-R")


@server.tool()
def run_r(script_path: str) -> str:
    """
    运行指定的 R 脚本，并返回 R 的输出、错误信息和退出代码。
    """

    result = subprocess.run(
        ["Rscript", script_path],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace"
    )

    output = []

    output.append("===== R 输出 =====")
    output.append(result.stdout)

    if result.stderr:
        output.append("===== R 错误/警告 =====")
        output.append(result.stderr)

    output.append(f"===== 退出代码: {result.returncode} =====")

    return "\n".join(output)


if __name__ == "__main__":
    server.run()