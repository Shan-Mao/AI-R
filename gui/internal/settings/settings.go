// Package settings persists the GUI's local configuration in
// <root>/.ai-r/gui-settings.json.
package settings

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	SettingsDirName        = ".ai-r"
	SettingsFileName       = "gui-settings.json"
	DefaultCRANMirror      = "https://mirrors.tuna.tsinghua.edu.cn/CRAN/"
	DefaultPkgSearchSource = "auto"
)

// ThemeColors is a full editable palette for one appearance mode (light or dark).
type ThemeColors struct {
	Text     string `json:"text"`     // 正文
	Text2    string `json:"text2"`    // 次级文字
	Bg       string `json:"bg"`       // 背景
	Card     string `json:"card"`     // 卡片
	Primary  string `json:"primary"`  // 主色
	Aux      string `json:"aux"`      // 辅助色
	Emphasis string `json:"emphasis"` // 强调色
}

// CustomTheme holds the user's light/dark palettes for the "custom" preset.
type CustomTheme struct {
	Light ThemeColors `json:"light"`
	Dark  ThemeColors `json:"dark"`
}

// ValidThemePreset reports whether id names a built-in preset or "custom".
func ValidThemePreset(id string) bool {
	switch id {
	case "classic-r", "amber-gold", "aurora-indigo", "warm-clay", "forest-green", "slate-gray", "gradient-mosaic", "custom":
		return true
	}
	return false
}

// Settings is the on-disk configuration for the desktop app.
type Settings struct {
	ProjectRoot  string      `json:"projectRoot"`
	Theme        string      `json:"theme"`       // light | dark | system
	ThemePreset  string      `json:"themePreset"` // preset id | custom
	Accent       string      `json:"accent"`      // legacy accent color, kept for backward compatibility
	CustomTheme  CustomTheme `json:"customTheme"`
	RscriptPath  string      `json:"rscriptPath"` // optional override for Rscript
	PythonPath   string      `json:"pythonPath"`  // optional override for python
	MCPTransport string      `json:"mcpTransport"` // stdio | streamable-http
	MCPPort      int         `json:"mcpPort"`
	MCPToken     string      `json:"mcpToken"`
	UpdateOwner     string      `json:"updateOwner"`     // GitHub repo owner (reserved)
	UpdateRepo      string      `json:"updateRepo"`      // GitHub repo name (reserved)
	CRANMirror      string      `json:"cranMirror"`      // CRAN 下载镜像源（默认清华）
	PkgSearchSource string      `json:"pkgSearchSource"` // auto | r-universe | cran-cn | cran-global
}

// Defaults returns fresh settings with sensible defaults.
func Defaults() Settings {
	return Settings{
		Theme:           "system",
		ThemePreset:     "classic-r",
		Accent:          "#276DC3",
		MCPTransport:    "streamable-http",
		MCPPort:         8765,
		CRANMirror:      DefaultCRANMirror,
		PkgSearchSource: DefaultPkgSearchSource,
	}
}

func settingsPath(root string) string {
	return filepath.Join(root, SettingsDirName, SettingsFileName)
}

// Load reads settings, returning defaults merged with any missing fields.
func Load(root string) (Settings, error) {
	s := Defaults()
	data, err := os.ReadFile(settingsPath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return Defaults(), err
	}
	normalize(&s)
	return s, nil
}

// Save writes settings atomically (best effort) and fills defaults.
func Save(root string, s Settings) (Settings, error) {
	normalize(&s)
	dir := filepath.Join(root, SettingsDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return s, err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return s, err
	}
	tmp := settingsPath(root) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return s, err
	}
	if err := os.Rename(tmp, settingsPath(root)); err != nil {
		_ = os.WriteFile(settingsPath(root), data, 0o644)
		_ = os.Remove(tmp)
	}
	return s, nil
}

func normalize(s *Settings) {
	if s.Theme == "" {
		s.Theme = "system"
	}
	if s.ThemePreset == "research-teal" {
		s.ThemePreset = "amber-gold"
	}
	if !ValidThemePreset(s.ThemePreset) {
		s.ThemePreset = "classic-r"
	}
	if s.MCPTransport != "stdio" && s.MCPTransport != "streamable-http" {
		s.MCPTransport = "streamable-http"
	}
	if s.MCPPort <= 0 || s.MCPPort > 65535 {
		s.MCPPort = 8765
	}
	if strings.TrimSpace(s.CRANMirror) == "" {
		s.CRANMirror = DefaultCRANMirror
	}
	switch s.PkgSearchSource {
	case "auto", "r-universe", "cran-cn", "cran-global", "bioc", "bioc-cn", "ropensci", "tidyverse", "posit-p3m":
	default:
		s.PkgSearchSource = DefaultPkgSearchSource
	}
}

// NewToken generates a random bearer token for the HTTP transport.
func NewToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "air-token"
	}
	return "air-" + hex.EncodeToString(b)
}

// LogsDir returns <root>/.ai-r/logs (created on demand by callers).
func LogsDir(root string) string {
	return filepath.Join(root, SettingsDirName, "logs")
}
