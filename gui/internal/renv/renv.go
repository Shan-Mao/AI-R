// Package renv detects the R installation (Rscript) and can guide the user
// through installing R via winget when it is missing.
package renv

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"air-gui/internal/winproc"
)

// Status describes the R environment.
type Status struct {
	RscriptPath string `json:"rscriptPath"`
	Installed   bool   `json:"installed"`
	Version     string `json:"version"`
	Message     string `json:"message"`
}

// ResolveRscript finds Rscript: override -> RSCRIPT_PATH env -> PATH -> common install dirs.
func ResolveRscript(override string) string {
	if s := strings.TrimSpace(override); s != "" {
		return s
	}
	if s := strings.TrimSpace(os.Getenv("RSCRIPT_PATH")); s != "" {
		return s
	}
	if p, err := exec.LookPath("Rscript"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		candidates := []string{}
		for _, root := range []string{
			`C:\Program Files\R`,
			`C:\Program Files (x86)\R`,
		} {
			if m, _ := filepath.Glob(filepath.Join(root, `R-*\bin\Rscript.exe`)); len(m) > 0 {
				candidates = append(candidates, m...)
			}
		}
		if p, _ := exec.LookPath("Rscript.exe"); p != "" {
			candidates = append(candidates, p)
		}
		if len(candidates) > 0 {
			// highest version-ish last entry after glob sort
			return candidates[len(candidates)-1]
		}
	}
	return ""
}

// Detect inspects the R installation.
func Detect(override string) Status {
	st := Status{}
	p := ResolveRscript(override)
	if p == "" {
		st.Message = "未检测到 R（Rscript）。请安装 R，或在设置中指定 Rscript 路径。"
		return st
	}
	if _, err := os.Stat(p); err != nil {
		st.Message = "配置的 Rscript 路径不存在: " + p
		return st
	}
	st.RscriptPath = p
	st.Installed = true
	if v, err := versionOf(p); err == nil && v != "" {
		st.Version = v
	}
	st.Message = "R 环境就绪"
	return st
}

func versionOf(rscript string) (string, error) {
	c := exec.Command(rscript, "--version")
	winproc.HideWindow(c)
	out, err := c.CombinedOutput()
	if err != nil {
		return "", err
	}
	line := strings.SplitN(string(out), "\n", 2)[0]
	return strings.TrimSpace(line), nil
}

// InstallRViaWinget runs `winget install -e --id RProject.R` and streams log lines.
func InstallRViaWinget(log func(string)) error {
	winget, err := exec.LookPath("winget")
	if err != nil {
		return errors.New("未找到 winget，无法自动安装 R，请手动到 CRAN 下载安装")
	}
	cmd := exec.Command(winget, "install", "-e", "--id", "RProject.R", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity")
	winproc.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		if l := strings.TrimSpace(line); l != "" {
			log(l)
		}
	}
	if err != nil {
		return errors.New("winget 安装 R 失败: " + err.Error())
	}
	return nil
}

// DownloadURL is the official R for Windows download page.
const DownloadURL = "https://cran.r-project.org/bin/windows/base/"
