package rpkg

import (
	"regexp"
	"strconv"
	"strings"
	"sync"

	"air-gui/internal/renv"
)

var (
	localRVerRe      = regexp.MustCompile(`(\d+\.\d+(?:\.\d+)?)`)
	rConstraintRe    = regexp.MustCompile(`R\s*\(\s*(>=|<=|>|<|==|=)\s*([0-9]+(?:\.[0-9]+)*)\s*\)`)
	localRVerCacheMu sync.Mutex
	localRVerCache   = map[string]string{}
)

// ParseLocalRVersion extracts a pure numeric version like "4.6.1" from Rscript --version output.
func ParseLocalRVersion(raw string) string {
	return localRVerRe.FindString(raw)
}

// DetectLocalRVersion returns the installed local R version (e.g. "4.6.1") or "".
// Results are cached in memory per rscriptOverride to avoid repeated subprocess spawns.
func DetectLocalRVersion(rscriptOverride string) string {
	key := strings.TrimSpace(rscriptOverride)
	localRVerCacheMu.Lock()
	if v, ok := localRVerCache[key]; ok {
		localRVerCacheMu.Unlock()
		return v
	}
	localRVerCacheMu.Unlock()

	st := renv.Detect(key)
	ver := ""
	if st.Installed {
		ver = ParseLocalRVersion(st.Version)
	}
	localRVerCacheMu.Lock()
	localRVerCache[key] = ver
	localRVerCacheMu.Unlock()
	return ver
}

// CachedLocalRVersion returns the cached local R version without spawning Rscript.
func CachedLocalRVersion(rscriptOverride string) string {
	key := strings.TrimSpace(rscriptOverride)
	localRVerCacheMu.Lock()
	defer localRVerCacheMu.Unlock()
	return localRVerCache[key]
}

// ClearLocalRVersionCache clears the cached local R version so the next detection refreshes it.
func ClearLocalRVersionCache() {
	localRVerCacheMu.Lock()
	defer localRVerCacheMu.Unlock()
	localRVerCache = map[string]string{}
}

func splitVersionParts(v string) []int {
	v = strings.TrimSpace(v)
	fields := strings.FieldsFunc(v, func(r rune) bool {
		return r == '.' || r == '-'
	})
	parts := make([]int, 0, len(fields))
	for _, f := range fields {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil {
			n = 0
		}
		parts = append(parts, n)
	}
	return parts
}

// CompareVersions compares two numeric R versions segment-by-segment.
// Returns -1 if a < b, 0 if equal, 1 if a > b.
func CompareVersions(a, b string) int {
	pa, pb := splitVersionParts(a), splitVersionParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

// IsRVersionCompatible checks whether localVer satisfies all R version constraints.
// When localVer is empty or constraint is empty/"通用", returns true.
func IsRVersionCompatible(localVer, constraint string) bool {
	lv := strings.TrimSpace(localVer)
	cs := strings.TrimSpace(constraint)
	if lv == "" || cs == "" || cs == "通用" {
		return true
	}
	matches := rConstraintRe.FindAllStringSubmatch(cs, -1)
	if len(matches) == 0 {
		return true
	}
	for _, m := range matches {
		op := m[1]
		target := m[2]
		cmp := CompareVersions(lv, target)
		switch op {
		case ">=":
			if cmp < 0 {
				return false
			}
		case ">":
			if cmp <= 0 {
				return false
			}
		case "<=":
			if cmp > 0 {
				return false
			}
		case "<":
			if cmp >= 0 {
				return false
			}
		case "==", "=":
			if cmp != 0 {
				return false
			}
		}
	}
	return true
}
