package server

import "testing"

// One call returns exact counts, declared omission and one decision.
func TestQueueBriefOneCall(t *testing.T) {
	s, _ := newTestServer(t)
	for _, id := range []string{"M-a", "M-b", "M-c"} {
		call(t, s, "workflow_mission_create", map[string]any{
			"mission_id": id, "batch_id": "b1", "title": "Brief " + id,
			"objective": "Synthetic brief objective", "owner": "producer"})
	}
	brief := call(t, s, "workflow_queue_brief", map[string]any{"max_per_status": 2})
	if brief["total"].(float64) != 3 || brief["read_only"] != true {
		t.Fatalf("brief=%v", brief)
	}
	counts := brief["counts"].(map[string]any)
	if counts["lista"].(float64) != 3 {
		t.Fatalf("counts=%v", counts)
	}
	if brief["omitted"].(float64) != 1 || brief["truncated"] != true {
		t.Fatalf("omission not declared: %v", brief)
	}
	if brief["one_decision"] != nil {
		t.Fatalf("no human decision expected: %v", brief["one_decision"])
	}
	if md, _ := brief["markdown"].(string); md == "" {
		t.Fatal("markdown missing")
	}
}
