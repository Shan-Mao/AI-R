package rpkg

import (
	"compress/gzip"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	diskIndexCacheTTL    = 24 * time.Hour
	diskTaskViewCacheTTL = 7 * 24 * time.Hour
)

var (
	cacheDirMu sync.RWMutex
	cacheDir   string
	tvFileMu   sync.Mutex
)

// SetCacheDir configures the directory for persistent compressed R package caches.
func SetCacheDir(dir string) {
	cacheDirMu.Lock()
	cacheDir = dir
	cacheDirMu.Unlock()
}

// GetCacheDir returns the currently configured cache directory.
func GetCacheDir() string {
	cacheDirMu.RLock()
	defer cacheDirMu.RUnlock()
	return cacheDir
}

func indexCacheFilePath(cacheKey string) string {
	dir := GetCacheDir()
	if dir == "" {
		return ""
	}
	sum := sha1.Sum([]byte(cacheKey))
	return filepath.Join(dir, "index-"+hex.EncodeToString(sum[:])[:12]+".json.gz")
}

type diskIndexCache struct {
	FetchedAt time.Time  `json:"fetchedAt"`
	Items     []StorePkg `json:"items"`
}

func readDiskIndexCache(cacheKey string, ttl time.Duration) ([]StorePkg, bool) {
	p := indexCacheFilePath(cacheKey)
	if p == "" {
		return nil, false
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, false
	}
	defer gz.Close()
	var payload diskIndexCache
	if err := json.NewDecoder(gz).Decode(&payload); err != nil {
		return nil, false
	}
	if len(payload.Items) == 0 || time.Since(payload.FetchedAt) > ttl {
		return nil, false
	}
	return payload.Items, true
}

func writeDiskIndexCache(cacheKey string, items []StorePkg) {
	p := indexCacheFilePath(cacheKey)
	if p == "" || len(items) == 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	tmp := p + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return
	}
	gz := gzip.NewWriter(f)
	err = json.NewEncoder(gz).Encode(diskIndexCache{
		FetchedAt: time.Now(),
		Items:     items,
	})
	gzErr := gz.Close()
	fErr := f.Close()
	if err != nil || gzErr != nil || fErr != nil {
		_ = os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
	}
}

type diskTaskViewEntry struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Pkgs      []string  `json:"pkgs"`
}

type diskTaskViewCache struct {
	Entries map[string]diskTaskViewEntry `json:"entries"`
}

func taskViewCachePath() string {
	dir := GetCacheDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "taskviews.json")
}

func readDiskTaskView(key string, ttl time.Duration) (map[string]bool, bool) {
	p := taskViewCachePath()
	if p == "" {
		return nil, false
	}
	tvFileMu.Lock()
	defer tvFileMu.Unlock()
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	var cache diskTaskViewCache
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, false
	}
	entry, ok := cache.Entries[key]
	if !ok || len(entry.Pkgs) == 0 || time.Since(entry.FetchedAt) > ttl {
		return nil, false
	}
	out := make(map[string]bool, len(entry.Pkgs))
	for _, name := range entry.Pkgs {
		out[name] = true
	}
	return out, true
}

func writeDiskTaskView(key string, pkgs map[string]bool) {
	p := taskViewCachePath()
	if p == "" || len(pkgs) == 0 {
		return
	}
	tvFileMu.Lock()
	defer tvFileMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	cache := diskTaskViewCache{Entries: map[string]diskTaskViewEntry{}}
	if data, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(data, &cache)
		if cache.Entries == nil {
			cache.Entries = map[string]diskTaskViewEntry{}
		}
	}
	list := make([]string, 0, len(pkgs))
	for name := range pkgs {
		list = append(list, name)
	}
	cache.Entries[key] = diskTaskViewEntry{
		FetchedAt: time.Now(),
		Pkgs:      list,
	}
	data, err := json.Marshal(cache)
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
	}
}
