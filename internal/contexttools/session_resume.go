package contexttools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// loadJSONSnapshot reads a JSON snapshot; missing or corrupt files become
// warnings instead of crashes, like the Python original. Empty path means
// "not provided" and warns about nothing.
func loadJSONSnapshot(path string, warnings *[]string) any {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			*warnings = append(*warnings, "missing: "+filepath.Base(path))
		} else {
			*warnings = append(*warnings,
				"unreadable "+filepath.Base(path)+": OSError")
		}
		return nil
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		*warnings = append(*warnings,
			"unreadable "+filepath.Base(path)+": JSONDecodeError")
		return nil
	}
	return value
}

// missionsFromQueue flattens batches/missions (dict-of-lists,
// dict-of-dicts, or a plain list) into mission dicts with batch_id filled
// in. Batch iteration is sorted for determinism (Python keeps insertion
// order, which JSON objects in Go maps do not preserve).
func missionsFromQueue(queue any) []map[string]any {
	q, ok := asMap(queue)
	if !ok {
		return nil
	}
	batches := q["batches"]
	if !truthy(batches) {
		batches = q["missions"]
	}
	if !truthy(batches) {
		return nil
	}
	var out []map[string]any
	switch b := batches.(type) {
	case map[string]any:
		ids := make([]string, 0, len(b))
		for id := range b {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, batchID := range ids {
			items := missionItems(b[batchID])
			for _, m := range items {
				merged := map[string]any{}
				for k, v := range m {
					merged[k] = v
				}
				if _, ok := merged["batch_id"]; !ok {
					merged["batch_id"] = batchID
				}
				out = append(out, merged)
			}
		}
	case []any:
		for _, item := range b {
			if m, ok := asMap(item); ok {
				out = append(out, m)
			}
		}
	}
	return out
}

func missionItems(v any) []map[string]any {
	switch t := v.(type) {
	case []any:
		var out []map[string]any
		for _, item := range t {
			if m, ok := asMap(item); ok {
				out = append(out, m)
			}
		}
		return out
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var out []map[string]any
		for _, k := range keys {
			if m, ok := asMap(t[k]); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

// BuildResumeCards recovers session state from queue/memory JSON snapshots
// (either may be ""), tolerating missing or corrupt files with warnings.
// recentDecisions mirrors the Python slice entries[-recentDecisions:],
// including recentDecisions == 0 meaning "all".
func BuildResumeCards(queueJSON, memoryJSON string, recentDecisions int) map[string]any {
	warnings := []string{}
	missions := missionsFromQueue(loadJSONSnapshot(queueJSON, &warnings))
	memory := loadJSONSnapshot(memoryJSON, &warnings)

	byStatus := map[string]any{}
	var active, blocked []map[string]any
	for _, m := range missions {
		status := "unknown"
		if v, ok := m["status"]; ok {
			status = pyStr(v)
		}
		byStatus[status] = asInt(byStatus[status]) + 1
		switch m["status"] {
		case "en-curso", "en-verificacion", "lista":
			active = append(active, m)
		case "bloqueada":
			blocked = append(blocked, m)
		}
	}

	var decisions []map[string]any
	if mem, ok := asMap(memory); ok {
		if entries, ok := mem["entries"].([]any); ok {
			for _, e := range entries {
				if entry, ok := asMap(e); ok &&
					(entry["kind"] == "decision" || entry["kind"] == "decisión") {
					decisions = append(decisions, entry)
				}
			}
		}
	}
	decisions = pyTail(decisions, recentDecisions)

	statusParts := []string{}
	statusKeys := make([]string, 0, len(byStatus))
	for k := range byStatus {
		statusKeys = append(statusKeys, k)
	}
	sort.Strings(statusKeys)
	for _, k := range statusKeys {
		statusParts = append(statusParts, k+": "+itoa(asInt(byStatus[k])))
	}

	activeTitles := []string{}
	for _, m := range firstN(active, 8) {
		title := m["title"]
		if !truthy(title) {
			title = m["mission_id"]
		}
		activeTitles = append(activeTitles, pyStr(title))
	}
	blockedParts := []string{}
	for _, m := range firstN(blocked, 8) {
		reason := "see queue"
		if blocker, ok := asMap(m["blocker"]); ok {
			if r, ok := blocker["reason"]; ok {
				reason = pyStr(r)
			}
		}
		blockedParts = append(blockedParts, pyStr(m["mission_id"])+": "+reason)
	}
	decisionSummaries := []string{}
	for _, d := range decisions {
		if s, ok := d["summary"]; ok {
			decisionSummaries = append(decisionSummaries, pyStr(s))
		} else {
			decisionSummaries = append(decisionSummaries, "")
		}
	}

	orDefault := func(s, fallback string) string {
		if s == "" {
			return fallback
		}
		return s
	}
	cards := []map[string]any{
		{"title": "Missions by status",
			"body": orDefault(strings.Join(statusParts, ", "), "no queue snapshot found")},
		{"title": "Active (" + itoa(len(active)) + ")",
			"body": orDefault(strings.Join(activeTitles, "; "), "none")},
		{"title": "Blocked (" + itoa(len(blocked)) + ")",
			"body": orDefault(strings.Join(blockedParts, "; "), "none")},
		{"title": "Recent decisions",
			"body": orDefault(strings.Join(decisionSummaries, "; "), "none recorded")},
	}
	return map[string]any{
		"cards": cards, "by_status": byStatus,
		"active": len(active), "blocked": len(blocked),
		"warnings": warnings,
	}
}

// pyTail mirrors Python seq[-n:] including n == 0 (whole sequence) and
// negative n (seq[-n:] with n<0 drops from the front).
func pyTail[T any](seq []T, n int) []T {
	start := -n // Python slice index in seq[-n:]
	if start < 0 {
		start += len(seq)
	}
	if start < 0 {
		start = 0
	}
	if start > len(seq) {
		start = len(seq)
	}
	return seq[start:]
}

func firstN[T any](seq []T, n int) []T {
	if len(seq) > n {
		return seq[:n]
	}
	return seq
}

func resumeCards(resume map[string]any) []map[string]any {
	return selectionItems(resume["cards"])
}

func resumeWarnings(resume map[string]any) []string {
	switch w := resume["warnings"].(type) {
	case []string:
		return w
	case []any:
		out := []string{}
		for _, x := range w {
			out = append(out, pyStr(x))
		}
		return out
	}
	return nil
}

// RenderCardsMarkdown renders resume cards as Markdown.
func RenderCardsMarkdown(resume map[string]any) string {
	lines := []string{"# Session resume", ""}
	for _, card := range resumeCards(resume) {
		lines = append(lines, "## "+pyStr(card["title"]), "", pyStr(card["body"]), "")
	}
	for _, w := range resumeWarnings(resume) {
		lines = append(lines, "> warning: "+w)
	}
	return strings.TrimRight(strings.Join(lines, "\n"), " \t\r\n") + "\n"
}

var htmlEscaper = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#x27;",
)

// RenderCardsHTML renders resume cards as a small self-contained HTML
// fragment for /ui embedding.
func RenderCardsHTML(resume map[string]any) string {
	parts := []string{`<section class="gembridge-resume-cards">`}
	for _, card := range resumeCards(resume) {
		parts = append(parts, `<article class="resume-card"><h3>`+
			htmlEscaper.Replace(pyStr(card["title"]))+"</h3><p>"+
			htmlEscaper.Replace(pyStr(card["body"]))+"</p></article>")
	}
	parts = append(parts, "</section>")
	return strings.Join(parts, "\n")
}

// OpeningBriefText is one paragraph an agent can ingest at session start.
func OpeningBriefText(resume map[string]any) string {
	parts := []string{}
	for _, card := range resumeCards(resume) {
		parts = append(parts, pyStr(card["title"])+": "+pyStr(card["body"])+".")
	}
	return "Resuming session. " + strings.Join(parts, " ")
}
