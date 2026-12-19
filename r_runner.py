import subprocess
import sys

if len(sys.argv) < 2:
    print("用法: python r_runner.py <R脚本路径>")
    sys.exit(1)

r_script = sys.argv[1]

result = subprocess.run(
    ["Rscript", r_script],
    capture_output=True,
    text=True,
    encoding="utf-8",
    errors="replace"
)

print("===== R 输出 =====")
print(result.stdout)

if result.stderr:
    print("===== R 错误/警告 =====")
    print(result.stderr)

print(f"===== 退出代码: {result.returncode} =====")

if result.returncode != 0:
    sys.exit(result.returncode)