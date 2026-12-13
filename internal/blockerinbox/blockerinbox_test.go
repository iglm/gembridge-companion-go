package blockerinbox

import (
	"strings"
	"testing"
	"time"
)

func blockedMission(id, since string) map[string]any {
	return map[string]any{
		"mission_id": id, "batch_id": "B1", "title": id,
		"status": "bloqueada", "owner": "agent-a",
		"blocker": map[string]any{
			"reason": "waiting review", "unblocked_by": "reviewer",
			"advances_while_blocked": []any{"docs"}, "since": since,
		},
	}
}

func TestSortedByAgeWithOwnerAndUnblocker(t *testing.T) {
	queue := map[string]any{"batches": map[string]any{"B1": []any{
		blockedMission("M-new", "2026-12-09T00:00:00+00:00"),
		blockedMission("M-old", "2026-12-07T00:00:00+00:00"),
		map[string]any{"mission_id": "M-ok", "status": "lista"},
	}}}
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	inbox := BuildBlockerInbox(queue, now)
	if inbox["blocked_total"].(int) != 2 {
		t.Fatalf("blocked_total: %v", inbox["blocked_total"])
	}
	items := inbox["items"].([]map[string]any)
	if items[0]["mission_id"] != "M-old" {
		t.Fatalf("oldest blocker first, got %v", items[0]["mission_id"])
	}
	if items[0]["age_hours"].(float64) <= 48 {
		t.Fatalf("age_hours: %v", items[0]["age_hours"])
	}
	if items[0]["unblocked_by"] != "reviewer" || items[0]["complete"] != true {
		t.Fatalf("unexpected item: %v", items[0])
	}
	if inbox["generated_at"] != "2026-12-09T12:00:00+00:00" {
		t.Fatalf("generated_at: %v", inbox["generated_at"])
	}
	md := RenderBlockerInboxMarkdown(inbox)
	if !strings.Contains(md, "M-old") || !strings.Contains(md, "## Next actions") {
		t.Fatalf("unexpected markdown:\n%s", md)
	}
}

func TestEmptyAndIncompleteSnapshot(t *testing.T) {
	empty := BuildBlockerInbox(map[string]any{"batches": map[string]any{}}, time.Time{})
	if empty["blocked_total"].(int) != 0 {
		t.Fatalf("empty inbox: %v", empty)
	}
	if !strings.Contains(RenderBlockerInboxMarkdown(empty), "- No blockers.") {
		t.Fatal("empty markdown must say no blockers")
	}
	snap := map[string]any{"batches": map[string]any{"B": []any{
		map[string]any{"mission_id": "X", "title": "x", "owner": "o",
			"status": "bloqueada", "blocker": map[string]any{"reason": "r"}},
	}}}
	inbox := BuildBlockerInbox(snap, time.Time{})
	if inbox["incomplete_blockers"].(int) != 1 {
		t.Fatalf("incomplete_blockers: %v", inbox["incomplete_blockers"])
	}
	item := inbox["items"].([]map[string]any)[0]
	if item["age_hours"] != nil || item["since"] != nil {
		t.Fatalf("missing since must stay nil: %v", item)
	}
	if actions := inbox["next_actions"].([]string); len(actions) != 1 ||
		!strings.Contains(actions[0], "assign an unblocker") {
		t.Fatalf("next_actions: %v", actions)
	}
}
