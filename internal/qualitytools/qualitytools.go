// Package qualitytools ports quality_tools.py: read-only quality gates —
// privacy guard, CSV schema, claim audit. Stdlib only, no network, no
// writes. Findings never echo secret values: only file, line and rule name
// are reported.
package qualitytools

import (
	"encoding/csv"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type secretPattern struct {
	rule string
	rx   *regexp.Regexp
	// mobile marks the Colombian-mobile pattern, whose Python lookarounds
	// (?<!\d)...(?!\d) RE2 cannot express; neighbours are checked manually.
	mobile bool
}

var secretPatterns = []secretPattern{
	{"openai-style-key", regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}\b`), false},
	{"github-token", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}\b`), false},
	{"google-api-key", regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{20,}\b`), false},
	{"google-oauth-client-secret", regexp.MustCompile(`\bGOCSPX-[A-Za-z0-9_-]{10,}\b`), false},
	{"google-oauth-access-token", regexp.MustCompile(`\bya29\.[A-Za-z0-9_-]{10,}\b`), false},
	{"bearer-token", regexp.MustCompile(`\bBearer\s+[A-Za-z0-9._-]{16,}\b`), false},
	{"private-key-block", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`), false},
	{"colombian-mobile", regexp.MustCompile(`3\d{9}`), true},
}

var textSuffixes = map[string]bool{
	".md": true, ".txt": true, ".csv": true, ".json": true,
	".py": true, ".yml": true, ".yaml": true, ".toml": true,
}

// NullTokens are the spellings of a numeric null in a CSV cell.
var NullTokens = map[string]bool{
	"na": true, "n/a": true, "null": true, "none": true, "-": true, "—": true}

var unverifiedStates = map[string]bool{
	"[por verificar]": true, "por verificar": true, "unverified": true}

var blockerRx = regexp.MustCompile(`\bB-[A-Z][A-Z0-9_-]*\b`)

func suffix(path string) string {
	base := filepath.Base(path)
	if strings.HasPrefix(base, ".") && strings.Count(base, ".") == 1 {
		return ""
	}
	return strings.ToLower(filepath.Ext(base))
}

// resolvePath mirrors Path.resolve() (non-strict): absolute, symlinks
// resolved where they exist, including a dangling final symlink target.
func resolvePath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	if info, err := os.Lstat(abs); err == nil &&
		info.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(abs); err == nil {
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(abs), target)
			}
			return resolvePath(target)
		}
	}
	return abs
}

// nullIsDeclared: a numeric null is honest only as unverified + coded
// blocker somewhere in the row.
func nullIsDeclared(row map[string]string, statusColumn string) bool {
	status := ""
	if statusColumn != "" {
		status = strings.ToLower(strings.TrimSpace(row[statusColumn]))
	}
	if status == "" {
		value := row["estado"]
		if value == "" {
			value = row["status"]
		}
		status = strings.ToLower(strings.TrimSpace(value))
	}
	if !unverifiedStates[status] {
		return false
	}
	for _, v := range row {
		if blockerRx.MatchString(v) {
			return true
		}
	}
	return false
}

func matchesMobile(line string, rx *regexp.Regexp) bool {
	for _, loc := range rx.FindAllStringIndex(line, -1) {
		if loc[0] > 0 && line[loc[0]-1] >= '0' && line[loc[0]-1] <= '9' {
			continue
		}
		if loc[1] < len(line) && line[loc[1]] >= '0' && line[loc[1]] <= '9' {
			continue
		}
		return true
	}
	return false
}

// PrivacyGuard scans files (or directories, recursively, text suffixes
// only) for secret-shaped strings and denylist terms. Symlinks escaping
// the scan root are reported, never followed. Findings carry file, line
// and rule only — never the matched value.
func PrivacyGuard(paths, denylist []string) map[string]any {
	findings := []map[string]any{}
	errors := []map[string]any{}
	scanned := 0
	deny := []string{}
	for _, d := range denylist {
		if strings.TrimSpace(d) != "" {
			deny = append(deny, d)
		}
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			// Python path.exists() is False for a dangling symlink too.
			errors = append(errors, map[string]any{
				"path": path, "error": "path_not_found"})
			continue
		}
		var root string
		var candidates []string
		if !info.IsDir() {
			root = resolvePath(filepath.Dir(path))
			candidates = []string{path}
		} else {
			root = resolvePath(path)
			_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					return nil
				}
				if textSuffixes[suffix(p)] {
					candidates = append(candidates, p)
				}
				return nil
			})
			sort.Strings(candidates)
		}
		files := []string{}
		for _, p := range candidates {
			resolved := resolvePath(p)
			if resolved != root &&
				!strings.HasPrefix(resolved, root+string(filepath.Separator)) {
				errors = append(errors, map[string]any{
					"path": p, "error": "symlink_escapes_scan_root"})
				continue
			}
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				files = append(files, p)
			}
		}
		for _, f := range files {
			scanned++
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			text := strings.ReplaceAll(string(data), "\r\n", "\n")
			text = strings.ReplaceAll(text, "\r", "\n")
			for i, line := range strings.Split(text, "\n") {
				for _, pattern := range secretPatterns {
					hit := false
					if pattern.mobile {
						hit = matchesMobile(line, pattern.rx)
					} else {
						hit = pattern.rx.MatchString(line)
					}
					if hit {
						findings = append(findings, map[string]any{
							"file": f, "line": i + 1, "rule": pattern.rule})
					}
				}
				for _, term := range deny {
					if strings.Contains(strings.ToLower(line),
						strings.ToLower(term)) {
						findings = append(findings, map[string]any{
							"file": f, "line": i + 1, "rule": "denylist"})
					}
				}
			}
		}
	}
	if scanned == 0 {
		errors = append(errors, map[string]any{
			"path": nil, "error": "nothing_scanned"})
	}
	return map[string]any{
		"clean":         len(findings) == 0 && len(errors) == 0 && scanned > 0,
		"scanned_files": scanned,
		"findings":      findings,
		"errors":        errors,
	}
}

type csvTable struct {
	fields []string
	rows   []map[string]string
	extra  []bool
}

func parseCSV(r io.Reader) (*csvTable, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	table := &csvTable{fields: []string{}}
	if len(records) == 0 {
		return table, nil
	}
	table.fields = records[0]
	if len(table.fields) > 0 {
		table.fields[0] = strings.TrimPrefix(table.fields[0], "\ufeff")
	}
	for _, record := range records[1:] {
		row := make(map[string]string, len(table.fields))
		for i, col := range table.fields {
			if i < len(record) {
				row[col] = record[i]
			} else if _, ok := row[col]; !ok {
				row[col] = ""
			}
		}
		table.rows = append(table.rows, row)
		table.extra = append(table.extra, len(record) > len(table.fields))
	}
	return table, nil
}

func readCSV(path string) (*csvTable, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	return parseCSV(fh)
}

var pyFloatRx = regexp.MustCompile(
	`^[+-]?(\d(_?\d)*(\.\d(_?\d)*)?|\.\d(_?\d)*)([eE][+-]?\d(_?\d)*)?$`)

// isPyFloat mirrors float() acceptance (decimal comma already swapped):
// underscores between digits, inf/infinity/nan, no hex.
func isPyFloat(s string) bool {
	lower := strings.ToLower(s)
	for _, word := range []string{"inf", "infinity", "nan"} {
		if lower == word || lower == "+"+word || lower == "-"+word {
			return true
		}
	}
	if !pyFloatRx.MatchString(s) {
		return false
	}
	_, err := strconv.ParseFloat(strings.ReplaceAll(s, "_", ""), 64)
	return err == nil
}

// CSVSchemaValidate checks required columns, numeric columns (declared
// nulls only) and verified-without-source. Empty statusColumn/sourceColumn
// mirror Python None.
func CSVSchemaValidate(path string, requiredColumns, numericColumns []string,
	statusColumn, sourceColumn string) (map[string]any, error) {
	errors := []map[string]any{}
	table, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(table.fields))
	for _, col := range table.fields {
		present[col] = true
	}
	for _, col := range requiredColumns {
		if !present[col] {
			errors = append(errors, map[string]any{
				"row": 0, "column": col, "error": "missing_column"})
		}
	}
	for i, row := range table.rows {
		idx := i + 2 // header is row 1
		if table.extra[i] {
			errors = append(errors, map[string]any{
				"row": idx, "column": nil,
				"error": "extra_fields_unquoted_commas"})
		}
		for _, col := range numericColumns {
			val := strings.TrimSpace(row[col])
			if NullTokens[strings.ToLower(val)] {
				if !nullIsDeclared(row, statusColumn) {
					errors = append(errors, map[string]any{
						"row": idx, "column": col,
						"error": "numeric_null_undeclared",
						"hint": "mark the row unverified and cite a " +
							"blocker code like B-DATA, or provide the number"})
				}
			} else if val != "" {
				if !isPyFloat(strings.ReplaceAll(val, ",", ".")) {
					errors = append(errors, map[string]any{
						"row": idx, "column": col, "error": "not_numeric"})
				}
			}
		}
		if statusColumn != "" && sourceColumn != "" {
			status := strings.ToLower(strings.TrimSpace(row[statusColumn]))
			if (status == "verificada" || status == "verified") &&
				strings.TrimSpace(row[sourceColumn]) == "" {
				errors = append(errors, map[string]any{
					"row": idx, "column": sourceColumn,
					"error": "verified_without_source"})
			}
		}
	}
	return map[string]any{
		"valid": len(errors) == 0, "rows": len(table.rows),
		"columns": table.fields, "errors": errors,
	}, nil
}

var unitRx = regexp.MustCompile(
	`(\d+(?:[.,]\d+)?)\s*(kg/ha|g/planta|g/árbol|g/arbol|L/ha|mL/L|ml/L|ppm|%|US\$|°C|dS/m|meq/100g)(?:[^A-Za-z]|$)`)

// ClaimLedgerAudit checks every value+unit claim in a text against the
// ledger CSV cells; untracked claims fail the audit.
func ClaimLedgerAudit(textPath, ledgerPath string) (map[string]any, error) {
	data, err := os.ReadFile(textPath)
	if err != nil {
		return nil, err
	}
	table, err := readCSV(ledgerPath)
	if err != nil {
		return nil, err
	}
	ledgerValues := map[string]bool{}
	for _, row := range table.rows {
		for _, v := range row {
			if v != "" {
				ledgerValues[strings.ReplaceAll(strings.TrimSpace(v), ",", ".")] = true
			}
		}
	}
	untracked := []map[string]any{}
	total := 0
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	for i, line := range strings.Split(text, "\n") {
		// The trailing (?:[^A-Za-z]|$) stands in for Python's (?![A-Za-z]);
		// rescan from one byte past each match end minus the lookahead
		// character so adjacent claims are not swallowed.
		pos := 0
		for pos <= len(line) {
			loc := unitRx.FindStringSubmatchIndex(line[pos:])
			if loc == nil {
				break
			}
			matchEnd := pos + loc[5] // end of unit group
			full := line[pos+loc[0] : matchEnd]
			total++
			value := strings.ReplaceAll(line[pos+loc[2]:pos+loc[3]], ",", ".")
			if !ledgerValues[value] &&
				!ledgerValues[strings.ReplaceAll(full, ",", ".")] {
				untracked = append(untracked, map[string]any{
					"line": i + 1, "match": full})
			}
			if matchEnd == pos+loc[0] {
				pos = matchEnd + 1
			} else {
				pos = matchEnd
			}
		}
	}
	coverage := 100.0
	if total > 0 {
		coverage = math.RoundToEven(
			1000.0*float64(total-len(untracked))/float64(total)) / 10
	}
	return map[string]any{
		"pass":         len(untracked) == 0,
		"total_claims": total,
		"untracked":    untracked,
		"coverage_pct": coverage,
	}, nil
}
