//go:build windows

package updater

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// copyFile copies src to dst (used when the downloaded temp file is on a
// different volume than the executable).
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := out.ReadFrom(in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

// psQuote quotes a string for a single-quoted PowerShell literal.
func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// applyReplace moves the downloaded file next to the running exe and spawns a
// hidden PowerShell helper that waits for this process to exit, swaps the
// exe and starts the new version.
func applyReplace(exe, downloaded string) error {
	dir := filepath.Dir(exe)
	staged := filepath.Join(dir, filepath.Base(exe)+".update")
	_ = os.Remove(staged)
	if err := os.Rename(downloaded, staged); err != nil {
		// temp dir may be on another drive: copy instead
		if err2 := copyFile(downloaded, staged); err2 != nil {
			return errors.New("无法写入更新文件（是否没有写入权限？）： " + err.Error())
		}
		_ = os.Remove(downloaded)
	}

	pid := os.Getpid()
	script := fmt.Sprintf(`$ErrorActionPreference = 'SilentlyContinue'
try { Wait-Process -Id %d -Timeout 90 } catch {}
Start-Sleep -Milliseconds 500
for ($i = 0; $i -lt 20; $i++) {
  Move-Item -LiteralPath %s -Destination %s -Force
  if ($?) { break }
  Start-Sleep -Milliseconds 500
}
Start-Process -FilePath %s
Start-Sleep -Milliseconds 500
Remove-Item -LiteralPath $PSCommandPath -Force
`, pid, psQuote(staged), psQuote(exe), psQuote(exe))

	scriptPath := filepath.Join(os.TempDir(), "ai-r-update-"+strconv.Itoa(pid)+".ps1")
	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		return errors.New("无法写入更新脚本：" + err.Error())
	}

	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", scriptPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000, HideWindow: true} // CREATE_NO_WINDOW
	if err := cmd.Start(); err != nil {
		return errors.New("无法启动更新程序：" + err.Error())
	}
	// Give the helper a moment to register before the app exits.
	time.Sleep(150 * time.Millisecond)
	return nil
}
