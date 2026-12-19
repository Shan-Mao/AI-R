// Package updater is a placeholder for GitHub Releases based self-update.
// Per project decision, real download/replace is deferred; only version
// display and a "not configured" status are exposed for now.
package updater

import "fmt"

// Version is the current GUI version (mirrors wails.json productVersion).
const Version = "0.1.0"

// Status is returned to the UI.
type Status struct {
	CurrentVersion string `json:"currentVersion"`
	Configured     bool   `json:"configured"`
	Message        string `json:"message"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
}

// Check reports whether an update source (owner/repo) is configured.
// Real GitHub Releases query/download is intentionally not implemented yet.
func Check(owner, repo string) Status {
	st := Status{CurrentVersion: Version}
	if owner == "" || repo == "" {
		st.Configured = false
		st.Message = "更新源未配置（GitHub owner/repo），自动更新功能后续接入"
		return st
	}
	st.Configured = true
	st.Message = fmt.Sprintf("更新源已配置为 %s/%s，但自动检查/下载尚未实现（后续版本接入）", owner, repo)
	return st
}
