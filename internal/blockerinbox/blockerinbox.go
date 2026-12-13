// Package blockerinbox is a faithful Go port of the Python
// gembridge_companion.blocker_inbox package: one read-only view of every
// blocked mission in a queue snapshot, sorted by blocker age, with owner,
// who unblocks, and what still advances. Standard library only; results
// are map[string]any values mirroring the Python dicts key for key.
package blockerinbox

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// parseTS parses an ISO-8601 timestamp like Python datetime.fromisoformat
// after replacing "Z" with "+00:00". Naive timestamps are read as UTC.
func parseTS(value any) (time.Time, bool) {
	s, ok := value.(string)
	if !ok {
		if value == nil {
			return time.Time{}, false
		}
		s = fmt.Sprintf("%v", value)
	}
	s = strings.ReplaceAll(s, "Z", "+00:00")
	layouts := []string{
		"2006-01-02T15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02T15:04-07:00",
		"2006-01-02T15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if dt, err := time.Parse(layout, s); err == nil {
			if !strings.Contains(layout, "-07:00") {
				dt = time.Date(dt.Year(), dt.Month(), dt.Day(), dt.Hour(),
					dt.Minute(), dt.Second(), dt.Nanosecond(), time.UTC)
			}
			return dt, true
		}
	}
	return time.Time{}, false
}

func ageHours(since any, now time.Time) any {
	dt, ok := parseTS(since)
	if !ok {
		return nil
	}
	hours := now.Sub(dt).Seconds() / 3600.0
	if hours < 0 {
		hours = 0
	}
	return math.RoundToEven(hours*100) / 100 // Python round(x, 2)
}

// formatISO renders now like Python datetime.isoformat(): fractional
// seconds (6 digits) only when microseconds are non-zero.
func formatISO(t time.Time) string {
	base := t.Format("2006-01-02T15:04:05")
	if us := t.Nanosecond() / 1000; us != 0 {
		base += fmt.Sprintf(".%06d", us)
	}
	return base + t.Format("-07:00")
}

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

// pyStr renders a value the way Python str() would; a missing key read
// with default "" stays "", unlike str(None).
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

func strField(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		return pyStr(v)
	}
	return ""
}

// BuildBlockerInbox builds the inbox from a queue snapshot dict
// {"batches": {batch_id: [mission, ...] or {id: mission}}}. A zero now
// means the current UTC time. Only missions with status "bloqueada" are
// listed, oldest blocker first (unknown ages last).
func BuildBlockerInbox(queue map[string]any, now time.Time) map[string]any {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var batches map[string]any
	if queue != nil {
		batches, _ = queue["batches"].(map[string]any)
	}
	batchIDs := make([]string, 0, len(batches))
	for id := range batches {
		batchIDs = append(batchIDs, id)
	}
	sort.Strings(batchIDs) // deterministic; Python keeps insertion order

	items := []map[string]any{}
	for _, batchID := range batchIDs {
		for _, mission := range missionList(batches[batchID]) {
			if strField(mission, "status") != "bloqueada" {
				continue
			}
			blocker, _ := mission["blocker"].(map[string]any)
			if blocker == nil {
				blocker = map[string]any{}
			}
			advances := []any{}
			switch a := blocker["advances_while_blocked"].(type) {
			case []any:
				advances = append(advances, a...)
			case []string:
				for _, s := range a {
					advances = append(advances, s)
				}
			}
			since := blocker["since"] // nil when absent, like Python .get
			items = append(items, map[string]any{
				"batch_id":               batchID,
				"mission_id":             strField(mission, "mission_id"),
				"title":                  strField(mission, "title"),
				"owner":                  strField(mission, "owner"),
				"reason":                 strField(blocker, "reason"),
				"unblocked_by":           strField(blocker, "unblocked_by"),
				"advances_while_blocked": advances,
				"since":                  since,
				"age_hours":              ageHours(since, now),
				"complete": truthy(blocker["reason"]) &&
					truthy(blocker["unblocked_by"]) &&
					truthy(blocker["advances_while_blocked"]),
			})
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		ai, aj := items[i]["age_hours"], items[j]["age_hours"]
		if (ai == nil) != (aj == nil) {
			return aj == nil // known ages first
		}
		fi, _ := ai.(float64)
		fj, _ := aj.(float64)
		if fi != fj {
			return fi > fj // oldest first
		}
		if items[i]["batch_id"] != items[j]["batch_id"] {
			return items[i]["batch_id"].(string) < items[j]["batch_id"].(string)
		}
		return items[i]["mission_id"].(string) < items[j]["mission_id"].(string)
	})
	incomplete := 0
	nextActions := []string{}
	for _, item := range items {
		if item["complete"] != true {
			incomplete++
		}
		unblocker := item["unblocked_by"].(string)
		if unblocker == "" {
			unblocker = "assign an unblocker"
		}
		nextActions = append(nextActions, fmt.Sprintf("Unblock %s/%s: %s",
			item["batch_id"], item["mission_id"], unblocker))
	}
	if len(nextActions) == 0 {
		nextActions = []string{"No blockers: produce the next verifiable batch."}
	}
	return map[string]any{
		"generated_at":        formatISO(now),
		"blocked_total":       len(items),
		"incomplete_blockers": incomplete,
		"items":               items,
		"next_actions":        nextActions,
	}
}

func missionList(v any) []map[string]any {
	switch t := v.(type) {
	case []any:
		var out []map[string]any
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	case []map[string]any:
		return t
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var out []map[string]any
		for _, k := range keys {
			if m, ok := t[k].(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

func inboxItems(inbox map[string]any) []map[string]any {
	switch t := inbox["items"].(type) {
	case []map[string]any:
		return t
	case []any:
		var out []map[string]any
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

func stringList(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := []string{}
		for _, item := range t {
			out = append(out, pyStr(item))
		}
		return out
	}
	return nil
}

// RenderBlockerInboxMarkdown renders an inbox as Markdown.
func RenderBlockerInboxMarkdown(inbox map[string]any) string {
	lines := []string{
		"# Blocker inbox", "",
		fmt.Sprintf("Generated: %s | Blocked: %s | Incomplete blockers: %s",
			pyStr(inbox["generated_at"]), pyStr(inbox["blocked_total"]),
			pyStr(inbox["incomplete_blockers"])), "",
	}
	items := inboxItems(inbox)
	if len(items) == 0 {
		lines = append(lines, "- No blockers.")
	}
	for _, item := range items {
		age := "unknown age"
		if item["age_hours"] != nil {
			if f, ok := item["age_hours"].(float64); ok {
				age = pyFloat(f) + "h"
			} else {
				age = pyStr(item["age_hours"]) + "h"
			}
		}
		advances := strings.Join(stringList(item["advances_while_blocked"]), ", ")
		if advances == "" {
			advances = "nothing declared"
		}
		unblockedBy := strField(item, "unblocked_by")
		if unblockedBy == "" {
			unblockedBy = "UNASSIGNED"
		}
		lines = append(lines, fmt.Sprintf(
			"- [%s] %s/%s (%s): %s | unblocked by: %s | still advances: %s",
			age, strField(item, "batch_id"), strField(item, "mission_id"),
			strField(item, "owner"), strField(item, "reason"),
			unblockedBy, advances))
	}
	lines = append(lines, "", "## Next actions", "")
	for _, action := range stringList(inbox["next_actions"]) {
		lines = append(lines, "- "+action)
	}
	return strings.Join(lines, "\n") + "\n"
}
