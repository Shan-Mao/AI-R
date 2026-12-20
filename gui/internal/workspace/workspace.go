// Package workspace locates the AI-R project root and keeps every file
// operation inside it.
package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// FindRoot walks up from startDir looking for a directory that contains the
// AI-R markers (core/mcp_server.py and working_place). Returns "" if not found.
func FindRoot(startDir string) string {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return ""
	}
	for i := 0; i < 8; i++ {
		if isRoot(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

// isRoot reports whether dir looks like an AI-R project root.
// working_place/ is local user data and may not exist in a fresh clone,
// so the AGENTS.md marker is also accepted.
func isRoot(dir string) bool {
	if !fileExists(filepath.Join(dir, "core", "mcp_server.py")) {
		return false
	}
	if fileExists(filepath.Join(dir, "working_place")) {
		return true
	}
	return fileExists(filepath.Join(dir, "AGENTS.md"))
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ResolveInside resolves rel against root and guarantees the result stays
// inside root. rel may be relative (slash or backslash) or an absolute path
// already inside root.
func ResolveInside(root, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" {
		return filepath.Clean(root), nil
	}
	clean := filepath.Clean(filepath.FromSlash(strings.TrimSpace(rel)))
	var abs string
	if filepath.IsAbs(clean) {
		abs = clean
	} else {
		abs = filepath.Join(root, clean)
	}
	abs, err := filepath.Abs(abs)
	if err != nil {
		return "", err
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if !IsInside(rootAbs, abs) {
		return "", errors.New("路径超出项目目录: " + rel)
	}
	return abs, nil
}

// IsInside reports whether target is root itself or a descendant of root.
func IsInside(root, target string) bool {
	rr, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rr == "." {
		return true
	}
	if rr == ".." || strings.HasPrefix(rr, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// ResolveInsideWorkingPlace resolves rel against <root>/working_place and
// guarantees the result is inside it. rel "" maps to working_place itself.
func ResolveInsideWorkingPlace(root, rel string) (string, error) {
	wp := filepath.Join(root, "working_place")
	abs, err := ResolveInside(root, rel)
	if err != nil {
		return "", err
	}
	if !IsInside(wp, abs) {
		return "", errors.New("操作仅允许在 working_place 内: " + rel)
	}
	return abs, nil
}

// ToRel returns the forward-slash path of target relative to root.
func ToRel(root, target string) string {
	rr, err := filepath.Rel(root, target)
	if err != nil {
		return target
	}
	return filepath.ToSlash(rr)
}

// ValidateName checks a single path segment (no separators, not . or ..).
func ValidateName(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("名称不能为空")
	}
	if name == "." || name == ".." {
		return errors.New("无效的名称")
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return errors.New("名称不能包含路径分隔符或非法字符")
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return errors.New("名称不能以点号或空格结尾")
	}
	return nil
}
