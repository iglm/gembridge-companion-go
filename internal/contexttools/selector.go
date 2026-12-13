package contexttools

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// SkipDirs, SecretNamePatterns, TextSuffixes and MaxFileBytes mirror the
// Python selector constants.
var SkipDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true, "node_modules": true,
	"__pycache__": true, ".venv": true, "venv": true, ".tox": true,
	".mypy_cache": true, ".pytest_cache": true, "dist": true, "build": true,
	".gembridge-checkpoints": true,
}

var SecretNamePatterns = []string{
	"*.env", ".env*", "*.pem", "*.key", "id_rsa*",
	"*credentials*", "*secret*", "*.p12", "*.pfx",
}

var TextSuffixes = map[string]bool{
	".py": true, ".md": true, ".txt": true, ".json": true, ".toml": true,
	".yaml": true, ".yml": true, ".js": true, ".ts": true, ".tsx": true,
	".jsx": true, ".html": true, ".css": true, ".sh": true, ".cfg": true,
	".ini": true, ".csv": true, ".rst": true, ".sql": true, ".go": true,
	".rs": true, ".java": true, ".c": true, ".h": true, ".cpp": true,
	".rb": true, ".php": true,
}

const MaxFileBytes = 512_000

// EstimateTokens is a rough, deterministic estimate: ~4 chars per token.
// Length counts runes, like Python len(str).
func EstimateTokens(text string) int {
	n := (utf8.RuneCountInString(text) + 3) / 4
	if n < 1 {
		return 1
	}
	return n
}

// Candidate is one scored file considered by SelectContext.
type Candidate struct {
	Path    string
	Score   float64
	Tokens  int
	Reasons []string
}

func isSecretName(name string) bool {
	low := strings.ToLower(name)
	for _, p := range SecretNamePatterns {
		if ok, _ := path.Match(p, low); ok {
			return true
		}
	}
	return false
}

// iterFiles walks root yielding candidate files. Confinement: symlinked
// directories are never entered, symlinked files are skipped, and every
// yielded file resolves inside the resolved root.
func iterFiles(root string) []string {
	var out []string
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if e.Type()&os.ModeSymlink != 0 {
				continue // never follow symlinks, dir or file
			}
			if e.IsDir() {
				if !SkipDirs[e.Name()] {
					walk(p)
				}
				continue
			}
			if !e.Type().IsRegular() {
				continue
			}
			if !within(root, resolvePath(p)) {
				continue
			}
			if isSecretName(e.Name()) {
				continue
			}
			suffix := strings.ToLower(filepath.Ext(e.Name()))
			if !TextSuffixes[suffix] && e.Name() != "README" &&
				e.Name() != "Makefile" && e.Name() != "Dockerfile" {
				continue
			}
			info, err := e.Info()
			if err != nil || info.Size() > MaxFileBytes {
				continue
			}
			out = append(out, p)
		}
	}
	walk(root)
	return out
}

var termRx = regexp.MustCompile(`[a-z0-9_]+`)

// SelectContext returns {root, query, token_budget, total_tokens,
// selected:[{path,score,tokens,reasons}], candidates_seen}. Pinned
// relative paths come first (still budget-checked). Scoring: query term
// hits in path (x5) and content (x0.5, capped at 20 hits), plus a small
// bonus for README entry points; with no query terms every file gets a
// baseline score of 1.
func SelectContext(root, query string, tokenBudget int, pinned []string) map[string]any {
	root = resolvePath(root)
	var terms []string
	for _, t := range termRx.FindAllString(strings.ToLower(query), -1) {
		if len(t) > 2 {
			terms = append(terms, t)
		}
	}
	var candidates []Candidate
	for _, p := range iterFiles(root) {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		// Python reads utf-8 with errors="ignore": drop invalid bytes.
		text := strings.ToValidUTF8(string(data), "")
		head := text
		if r := []rune(text); len(r) > 4096 {
			head = string(r[:4096])
		}
		if strings.ContainsRune(head, '\x00') {
			continue
		}
		score := 0.0
		reasons := []string{}
		lowPath, lowText := strings.ToLower(rel), strings.ToLower(text)
		for _, t := range terms {
			if strings.Contains(lowPath, t) {
				score += 5.0
				reasons = append(reasons, "path matches '"+t+"'")
			}
			if hits := strings.Count(lowText, t); hits > 0 {
				capped := hits
				if capped > 20 {
					capped = 20
				}
				score += float64(capped) * 0.5
				reasons = append(reasons, itoa(hits)+" content hits for '"+t+"'")
			}
		}
		if strings.HasPrefix(strings.ToLower(filepath.Base(p)), "readme") {
			score += 2.0
			reasons = append(reasons, "readme entry point")
		}
		if len(terms) == 0 {
			score += 1.0
			reasons = append(reasons, "no query: baseline")
		}
		candidates = append(candidates, Candidate{
			Path: rel, Score: roundPy(score, 2),
			Tokens: EstimateTokens(text), Reasons: reasons,
		})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		return candidates[i].Path < candidates[j].Path
	})
	byPath := map[string]*Candidate{}
	for i := range candidates {
		byPath[candidates[i].Path] = &candidates[i]
	}
	selected := []map[string]any{}
	seen := map[string]bool{}
	used := 0
	add := func(c *Candidate) {
		seen[c.Path] = true
		used += c.Tokens
		reasons := c.Reasons
		if reasons == nil {
			reasons = []string{}
		}
		selected = append(selected, map[string]any{
			"path": c.Path, "score": c.Score,
			"tokens": c.Tokens, "reasons": reasons,
		})
	}
	for _, rel := range pinned {
		if c, ok := byPath[rel]; ok && !seen[rel] && used+c.Tokens <= tokenBudget {
			add(c)
		}
	}
	for i := range candidates {
		c := &candidates[i]
		if seen[c.Path] || c.Score <= 0 {
			continue
		}
		if used+c.Tokens <= tokenBudget {
			add(c)
		}
	}
	return map[string]any{
		"root": root, "query": query, "token_budget": tokenBudget,
		"total_tokens": used, "selected": selected,
		"candidates_seen": len(candidates),
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

// RenderSelectionMarkdown renders a SelectContext result as Markdown.
func RenderSelectionMarkdown(selection map[string]any) string {
	lines := []string{
		"# Context selection (" + itoa(asInt(selection["total_tokens"])) + "/" +
			itoa(asInt(selection["token_budget"])) + " est. tokens)", "",
	}
	if q, _ := selection["query"].(string); q != "" {
		lines = append(lines, "Query: `"+q+"`", "")
	}
	selected := selectionItems(selection["selected"])
	for _, item := range selected {
		var reasons []string
		switch r := item["reasons"].(type) {
		case []string:
			reasons = r
		case []any:
			for _, x := range r {
				reasons = append(reasons, pyStr(x))
			}
		}
		why := strings.Join(reasons, "; ")
		if why == "" {
			why = "pinned"
		}
		score, _ := asFloat(item["score"])
		lines = append(lines, "- `"+pyStr(item["path"])+"` — "+
			itoa(asInt(item["tokens"]))+" tok, score "+pyFloat(score)+
			" ("+why+")")
	}
	if len(selected) == 0 {
		lines = append(lines, "- (nothing fit the budget; raise it or pin files)")
	}
	return strings.Join(lines, "\n") + "\n"
}

func selectionItems(v any) []map[string]any {
	switch t := v.(type) {
	case []map[string]any:
		return t
	case []any:
		var out []map[string]any
		for _, x := range t {
			if m, ok := asMap(x); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}
