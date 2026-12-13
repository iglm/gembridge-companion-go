// Package inspectortools ports inspector_tools.py: links, DOI syntax,
// decimal locale. Read-only, stdlib only, no network. These catch plain-text
// URLs that are not clickable, malformed DOIs, and decimal commas/points
// mixed in one document (which silently changes doses by 1000x).
//
// Go's RE2 has no lookbehind, so patterns that used (?<!...) in Python are
// matched without it and the preceding rune is checked manually, advancing
// one byte on rejection exactly as Python's engine advances one character.
package inspectortools

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	mdLinkRx      = regexp.MustCompile(`\[([^\]]*)\]\((https?://[^)\s]+|[^)\s]+)\)`)
	bareURLRx     = regexp.MustCompile(`(https?://[^\s)\]"'<>]+)`)
	plainDomainRx = regexp.MustCompile(
		`(?i)(?:www\.)?[a-z0-9-]+\.(?:cloud|com|org|net|io|co|edu|gov)` +
			`(?:/[^\s)\]"'<>]*)?`)
	doiRx     = regexp.MustCompile(`(?i)10\.\d{4,9}/[^\s"'<>)\]]+`)
	doiOKRx   = regexp.MustCompile(`^10\.\d{4,9}/\S+$`)
	doiURLRx  = regexp.MustCompile(`(?i)doi\.org/([^\s"'<>)\]]+)`)
	decimalRx = regexp.MustCompile(
		`(\d{1,3}(?:[.,]\d{3})*(?:[.,]\d+)?|\d+[.,]\d+)`)
)

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) ||
		unicode.IsMark(r)
}

// findAll is FindAllStringSubmatchIndex with a Python lookbehind: a match
// whose preceding rune satisfies forbidden is rejected and scanning resumes
// one byte after its start.
func findAll(rx *regexp.Regexp, text string, forbidden func(rune) bool) [][]int {
	var out [][]int
	pos := 0
	for pos <= len(text) {
		loc := rx.FindStringSubmatchIndex(text[pos:])
		if loc == nil {
			break
		}
		start, end := pos+loc[0], pos+loc[1]
		if forbidden != nil && start > 0 {
			prev, _ := utf8.DecodeLastRuneInString(text[:start])
			if forbidden(prev) {
				pos = start + 1
				continue
			}
		}
		absolute := make([]int, len(loc))
		for i, v := range loc {
			if v >= 0 {
				absolute[i] = pos + v
			} else {
				absolute[i] = -1
			}
		}
		out = append(out, absolute)
		if end == start {
			pos = end + 1
		} else {
			pos = end
		}
	}
	return out
}

func readText(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	// Python reads with errors="ignore"; invalid bytes simply never match.
	return string(data), true
}

// LinkIntegrityCheck flags non-clickable plain domains and relative links
// that miss. Bare https:// URLs count as clickable links.
func LinkIntegrityCheck(paths []string) map[string]any {
	issues := []map[string]any{}
	links := 0
	for _, p := range paths {
		text, ok := readText(p)
		if !ok {
			issues = append(issues, map[string]any{
				"path": p, "error": "missing_file"})
			continue
		}
		var covered [][2]int
		for _, m := range mdLinkRx.FindAllStringSubmatchIndex(text, -1) {
			links++
			covered = append(covered, [2]int{m[0], m[1]})
			target := text[m[4]:m[5]]
			if !strings.HasPrefix(target, "http://") &&
				!strings.HasPrefix(target, "https://") &&
				!strings.HasPrefix(target, "#") &&
				!strings.HasPrefix(target, "mailto:") {
				rel := strings.Split(target, "#")[0]
				candidate := rel
				if !filepath.IsAbs(candidate) {
					candidate = filepath.Join(filepath.Dir(p), rel)
				}
				if _, err := os.Stat(candidate); err != nil {
					issues = append(issues, map[string]any{
						"path": p, "error": "broken_relative_link",
						"target": target})
				}
			}
		}
		insideCovered := func(start int) bool {
			for _, span := range covered {
				if span[0] <= start && start < span[1] {
					return true
				}
			}
			return false
		}
		bareForbidden := func(r rune) bool { return isWordRune(r) || r == '/' }
		for _, m := range findAll(bareURLRx, text, bareForbidden) {
			if insideCovered(m[0]) {
				continue
			}
			links++ // bare https:// is clickable in most renderers
		}
		domainForbidden := func(r rune) bool {
			return isWordRune(r) || r == '/' || r == '@' || r == '.'
		}
		for _, m := range findAll(plainDomainRx, text, domainForbidden) {
			if insideCovered(m[0]) {
				continue
			}
			prefixStart := m[0] - 8
			if prefixStart < 0 {
				prefixStart = 0
			}
			before := text[prefixStart:m[0]]
			if strings.HasSuffix(before, "https://") ||
				strings.HasSuffix(before, "http://") {
				continue
			}
			issues = append(issues, map[string]any{
				"path": p, "error": "plain_text_domain_not_clickable",
				"value": text[m[0]:m[1]]})
		}
	}
	return map[string]any{
		"valid": len(issues) == 0, "links": links, "issues": issues}
}

// DOISyntaxCheck validates DOI syntax found in text; never resolves over
// the network.
func DOISyntaxCheck(paths []string) map[string]any {
	found := []map[string]any{}
	issues := []map[string]any{}
	for _, p := range paths {
		text, ok := readText(p)
		if !ok {
			issues = append(issues, map[string]any{
				"path": p, "error": "missing_file"})
			continue
		}
		for _, m := range doiRx.FindAllStringIndex(text, -1) {
			doi := strings.TrimRight(text[m[0]:m[1]], ".,;")
			valid := doiOKRx.MatchString(doi)
			found = append(found, map[string]any{
				"path": p, "doi": doi, "valid_syntax": valid})
			if !valid || strings.HasSuffix(doi, "/") ||
				strings.HasSuffix(doi, ".") {
				issues = append(issues, map[string]any{
					"path": p, "error": "malformed_doi", "value": doi})
			}
		}
		for _, m := range doiURLRx.FindAllStringSubmatchIndex(text, -1) {
			if !strings.HasPrefix(text[m[2]:m[3]], "10.") {
				issues = append(issues, map[string]any{
					"path": p, "error": "doi_url_without_prefix",
					"value": text[m[0]:m[1]]})
			}
		}
	}
	return map[string]any{
		"valid": len(issues) == 0, "dois": found,
		"count": len(found), "issues": issues}
}

// DecimalLocaleGuard flags documents mixing decimal comma and decimal
// point. In Spanish technical writing 1.234 can mean 1234 and 1,234 can
// mean 1.234; mixing both conventions in one file is a dose hazard. The
// guard reports, never rewrites.
func DecimalLocaleGuard(paths []string) map[string]any {
	issues := []map[string]any{}
	for _, p := range paths {
		text, ok := readText(p)
		if !ok {
			issues = append(issues, map[string]any{
				"path": p, "error": "missing_file"})
			continue
		}
		comma, point := 0, 0
		examples := map[string][]string{"comma": {}, "point": {}}
		// Python: (?<![\w])(...)(?![\w]); RE2 lacks both, so the trailing
		// check is manual too: a token glued to a word char is rejected
		// and scanning resumes one byte after its start.
		pos := 0
		for pos <= len(text) {
			loc := decimalRx.FindStringSubmatchIndex(text[pos:])
			if loc == nil {
				break
			}
			start, end := pos+loc[0], pos+loc[1]
			reject := false
			if start > 0 {
				prev, _ := utf8.DecodeLastRuneInString(text[:start])
				reject = isWordRune(prev)
			}
			if !reject && end < len(text) {
				next, _ := utf8.DecodeRuneInString(text[end:])
				reject = isWordRune(next)
			}
			if reject {
				pos = start + 1
				continue
			}
			pos = end
			tok := text[pos-(end-start) : end]
			hasComma := strings.Contains(tok, ",")
			hasPoint := strings.Contains(tok, ".")
			switch {
			case hasComma && hasPoint:
				// thousands+decimal, unambiguous enough
			case hasComma:
				comma++
				examples["comma"] = append(examples["comma"], tok)
			case hasPoint:
				point++
				examples["point"] = append(examples["point"], tok)
			}
		}
		if comma > 0 && point > 0 {
			trimmed := map[string]any{}
			for kind, list := range examples {
				if len(list) > 5 {
					list = list[:5]
				}
				trimmed[kind] = list
			}
			issues = append(issues, map[string]any{
				"path": p, "error": "mixed_decimal_locale",
				"comma_count": comma, "point_count": point,
				"examples": trimmed})
		}
	}
	return map[string]any{"valid": len(issues) == 0, "issues": issues}
}
