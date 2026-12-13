// Package contexttools is a faithful Go port of the Python
// gembridge_companion.context_tools package: a token-budget context
// selector, checkpoint diff/rollback, session-resume cards and generic
// CSV profiling / cited-range comparison. Standard library only; results
// are map[string]any values mirroring the Python dicts key for key.
package contexttools

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// pyStr renders a value the way Python str() would for the JSON-shaped
// values these tools handle (None, True/False, 1.0, ...).
func pyStr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return t
	case bool:
		if t {
			return "True"
		}
		return "False"
	case float64:
		return pyFloat(t)
	case float32:
		return pyFloat(float64(t))
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case json.Number:
		if f, err := t.Float64(); err == nil {
			return pyFloat(f)
		}
		return t.String()
	default:
		return fmt.Sprintf("%v", t)
	}
}

// pyFloat formats like Python str(float): integral values keep ".0".
func pyFloat(f float64) string {
	if math.IsNaN(f) {
		return "nan"
	}
	if math.IsInf(f, 1) {
		return "inf"
	}
	if math.IsInf(f, -1) {
		return "-inf"
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

// truthy mirrors Python truthiness for JSON-shaped values.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case float64:
		return t != 0
	case int:
		return t != 0
	case []any:
		return len(t) > 0
	case []string:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	default:
		return true
	}
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func asFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}

func asInt(v any) int {
	if f, ok := asFloat(v); ok {
		return int(f)
	}
	return 0
}

// roundPy rounds half-to-even like Python round(x, ndigits).
func roundPy(x float64, ndigits int) float64 {
	p := math.Pow(10, float64(ndigits))
	return math.RoundToEven(x*p) / p
}

// resolvePath returns the absolute, symlink-resolved form of p. When p (or
// a suffix of it) does not exist yet, the nearest existing ancestor is
// resolved and the remainder appended, so confinement checks still see
// through symlinked parents. This is the confinement primitive shared by
// the selector and the checkpoint store.
func resolvePath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	rest := []string{}
	cur := abs
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		rest = append([]string{filepath.Base(cur)}, rest...)
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(append([]string{resolved}, rest...)...)
		}
	}
}

// within reports whether target is root itself or lives under root. Both
// must already be resolved absolute paths.
func within(root, target string) bool {
	if target == root {
		return true
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
