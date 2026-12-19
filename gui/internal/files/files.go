// Package files provides read-only and managed file operations inside the
// AI-R project, mirroring the R1-R4 task layout (working_place/<task>/...).
package files

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"air-gui/internal/workspace"
)

// Task is a task folder summary.
type Task struct {
	Name      string      `json:"name"`
	Path      string      `json:"path"` // working_place/<name>
	FileCount int         `json:"fileCount"`
	Updated   string      `json:"updated"`
	Files     []FileEntry `json:"files"`
}

// FileEntry is a file inside a task directory.
type FileEntry struct {
	Name     string `json:"name"` // path relative to task folder, forward slashes
	Ext      string `json:"ext"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	IsDir    bool   `json:"isDir"`
	Kind     string `json:"kind"` // image | text | r | spreadsheet | other
}

// Entry is an entry of a directory listing (relative to working_place).
type Entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"` // relative to project root, forward slashes
	IsDir    bool   `json:"isDir"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	Kind     string `json:"kind"`
}

func kindOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".svg":
		return "image"
	case ".csv", ".txt", ".md", ".tsv", ".log", ".json", ".xml", ".yaml", ".yml":
		return "text"
	case ".r", ".rmd":
		return "r"
	case ".xlsx", ".xls", ".ods":
		return "spreadsheet"
	default:
		return "other"
	}
}

func formatTime(t time.Time) string {
	return t.Format("2006-01-02 15:04:05")
}

// ListTasks lists task folders under working_place and their files.
func ListTasks(root string) ([]Task, error) {
	wp := filepath.Join(root, "working_place")
	entries, err := os.ReadDir(wp)
	if err != nil {
		if os.IsNotExist(err) {
			return []Task{}, nil
		}
		return nil, err
	}
	tasks := make([]Task, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(wp, e.Name())
		files, err := scanDir(dir)
		if err != nil {
			return nil, err
		}
		var latest time.Time
		if info, err := e.Info(); err == nil {
			latest = info.ModTime()
		}
		count := 0
		for _, f := range files {
			count++
			if t, err := time.Parse("2006-01-02 15:04:05", f.Modified); err == nil && t.After(latest) {
				latest = t
			}
		}
		tasks = append(tasks, Task{
			Name:      e.Name(),
			Path:      "working_place/" + e.Name(),
			FileCount: count,
			Updated:   formatTime(latest),
			Files:     files,
		})
	}
	sort.Slice(tasks, func(i, j int) bool { return strings.ToLower(tasks[i].Name) < strings.ToLower(tasks[j].Name) })
	return tasks, nil
}

func scanDir(dir string) ([]FileEntry, error) {
	var out []FileEntry
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if p != dir && strings.HasPrefix(info.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(info.Name(), ".") {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		out = append(out, FileEntry{
			Name:     rel,
			Ext:      strings.TrimPrefix(strings.ToLower(filepath.Ext(p)), "."),
			Size:     info.Size(),
			Modified: formatTime(info.ModTime()),
			Kind:     kindOf(p),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// ListDir lists immediate children of rel (relative to project root, must be
// inside working_place). Empty rel lists working_place itself.
func ListDir(root, rel string) ([]Entry, error) {
	abs, err := workspace.ResolveInsideWorkingPlace(root, rel)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		full := filepath.Join(abs, e.Name())
		out = append(out, Entry{
			Name:     e.Name(),
			Path:     workspace.ToRel(root, full),
			IsDir:    e.IsDir(),
			Size:     info.Size(),
			Modified: formatTime(info.ModTime()),
			Kind:     kindOf(e.Name()),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// TextContent is the response of ReadText.
type TextContent struct {
	Path     string `json:"path"`
	Content  string `json:"content"`
	Truncated bool  `json:"truncated"`
	Size     int64  `json:"size"`
}

const maxTextBytes = 512 * 1024

// ReadText reads a UTF-8 text-like file inside working_place (bounded size).
func ReadText(root, rel string) (TextContent, error) {
	abs, err := workspace.ResolveInsideWorkingPlace(root, rel)
	if err != nil {
		return TextContent{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return TextContent{}, err
	}
	if info.IsDir() {
		return TextContent{}, errors.New("目标是目录，不是文件")
	}
	if info.Size() > maxTextBytes {
		data, err := os.ReadFile(abs)
		if err != nil {
			return TextContent{}, err
		}
		// Trim to max bytes, keep it readable.
		content := string(data[:maxTextBytes])
		return TextContent{Path: rel, Content: content, Truncated: true, Size: info.Size()}, nil
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return TextContent{}, err
	}
	// strip UTF-8 BOM
	s := strings.TrimPrefix(string(data), "\ufeff")
	return TextContent{Path: rel, Content: s, Size: info.Size()}, nil
}

// ImageContent is the response of ReadImage (data URL, base64).
type ImageContent struct {
	Path string `json:"path"`
	MIME string `json:"mime"`
	Data string `json:"data"` // data:<mime>;base64,...
	Size int64  `json:"size"`
}

func mimeOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".bmp":
		return "image/bmp"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}

// ReadImage returns a data URL for an image inside working_place.
func ReadImage(root, rel string) (ImageContent, error) {
	abs, err := workspace.ResolveInsideWorkingPlace(root, rel)
	if err != nil {
		return ImageContent{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return ImageContent{}, err
	}
	if info.IsDir() {
		return ImageContent{}, errors.New("目标是目录，不是文件")
	}
	if info.Size() > maxTextBytes {
		return ImageContent{}, errors.New("图片过大，无法在预览中显示（> 512 KB 图片请用外部程序打开）")
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return ImageContent{}, err
	}
	mime := mimeOf(abs)
	return ImageContent{
		Path: rel,
		MIME: mime,
		Data: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data),
		Size: info.Size(),
	}, nil
}

// CreateDir creates a folder inside working_place at rel (relative path).
func CreateDir(root, parentRel, name string) (string, error) {
	if err := workspace.ValidateName(name); err != nil {
		return "", err
	}
	parent, err := workspace.ResolveInsideWorkingPlace(root, parentRel)
	if err != nil {
		return "", err
	}
	target := filepath.Join(parent, name)
	if !workspace.IsInside(filepath.Join(root, "working_place"), target) {
		return "", errors.New("路径超出 working_place")
	}
	if _, err := os.Stat(target); err == nil {
		return "", errors.New("同名文件或文件夹已存在: " + name)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return "", err
	}
	return workspace.ToRel(root, target), nil
}

// Rename renames a file/folder inside working_place.
func Rename(root, rel, newName string) (string, error) {
	if err := workspace.ValidateName(newName); err != nil {
		return "", err
	}
	abs, err := workspace.ResolveInsideWorkingPlace(root, rel)
	if err != nil {
		return "", err
	}
	wp := filepath.Join(root, "working_place")
	if abs == wp {
		return "", errors.New("不能重命名 working_place 本身")
	}
	target := filepath.Join(filepath.Dir(abs), newName)
	if !workspace.IsInside(wp, target) {
		return "", errors.New("路径超出 working_place")
	}
	if _, err := os.Stat(target); err == nil {
		return "", errors.New("目标名称已存在: " + newName)
	}
	if err := os.Rename(abs, target); err != nil {
		return "", err
	}
	return workspace.ToRel(root, target), nil
}

// Delete deletes a file or folder inside working_place.
func Delete(root, rel string) error {
	abs, err := workspace.ResolveInsideWorkingPlace(root, rel)
	if err != nil {
		return err
	}
	if abs == filepath.Join(root, "working_place") {
		return errors.New("不能删除 working_place 本身")
	}
	return os.RemoveAll(abs)
}

// ImportFile copies a file from outside the project into working_place at
// destDirRel (inside working_place). The original file is left untouched.
func ImportFile(root, sourcePath, destDirRel string) (string, error) {
	src, err := filepath.Abs(sourcePath)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("只能导入文件，不能导入文件夹")
	}
	destDir, err := workspace.ResolveInsideWorkingPlace(root, destDirRel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(destDir, filepath.Base(src))
	if _, err := os.Stat(target); err == nil {
		return "", errors.New("目标已存在同名文件: " + filepath.Base(src))
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return "", err
	}
	return workspace.ToRel(root, target), nil
}

// TaskScripts lists .R scripts inside a task folder (relative to project root).
func TaskScripts(root, taskName string) ([]string, error) {
	dir := filepath.Join(root, "working_place", taskName)
	if !workspace.IsInside(filepath.Join(root, "working_place"), dir) {
		return nil, errors.New("任务不存在")
	}
	entries, err := scanDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0)
	for _, f := range entries {
		if f.Kind == "r" {
			out = append(out, "working_place/"+taskName+"/"+f.Name)
		}
	}
	return out, nil
}

// AllScripts lists all .R scripts under working_place.
func AllScripts(root string) ([]string, error) {
	wp := filepath.Join(root, "working_place")
	entries, err := os.ReadDir(wp)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0)
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			scripts, err := TaskScripts(root, e.Name())
			if err == nil {
				out = append(out, scripts...)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// AbsPath resolves a working_place-relative path to an absolute path.
func AbsPath(root, rel string) (string, error) {
	return workspace.ResolveInsideWorkingPlace(root, rel)
}
