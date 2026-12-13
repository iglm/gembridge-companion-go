package quotatools

import (
	"reflect"
	"testing"
)

// Constants computed from gembridge_companion.quota_tools: token
// estimates and digests must match Python byte for byte.
func TestEstimateTokensParity(t *testing.T) {
	if got := EstimateTokens(map[string]any{"b": 1, "a": "ñ"}); got != 5 {
		t.Fatalf("map estimate = %d, want 5", got)
	}
	if got := EstimateTokens("hola ñ"); got != 2 {
		t.Fatalf("string estimate = %d, want 2", got)
	}
	if got := EstimateTokens(""); got != 1 {
		t.Fatalf("empty estimate = %d, want 1", got)
	}
	// Code points, not bytes: 4 two-byte runes -> (4+3)/4 = 1.
	if got := EstimateTokens("ññññ"); got != 1 {
		t.Fatalf("unicode estimate = %d, want 1", got)
	}
}

func TestToolProfileParity(t *testing.T) {
	tools := []map[string]any{
		{"name": "workflow_mission_next", "description": "Next.",
			"inputSchema": map[string]any{"type": "object"}},
		{"name": "other_tool", "description": "Other.",
			"inputSchema": map[string]any{}},
	}
	p, err := ToolProfile(tools, "claim")
	if err != nil {
		t.Fatal(err)
	}
	if p["tool_count"] != 1 || p["schema_tokens_est"] != 23 ||
		p["all_tools_schema_tokens_est"] != 40 ||
		p["saved_tokens_est_per_round"] != 17 ||
		p["saved_percent_est"] != 42.5 {
		t.Fatalf("profile: %v", p)
	}
	wantMissing := []string{"workflow_mission_list", "workflow_mission_dossier",
		"workflow_mission_preflight", "workflow_tool_profile",
		"workflow_session_disposable"}
	if !reflect.DeepEqual(p["missing_from_registry"], wantMissing) {
		t.Fatalf("missing: %v", p["missing_from_registry"])
	}
	// Empty phase = admin = all tools; nothing saved.
	admin, err := ToolProfile(tools, "")
	if err != nil || admin["phase"] != "admin" || admin["tool_count"] != 2 ||
		admin["saved_percent_est"] != 0.0 {
		t.Fatalf("admin: %v %v", admin, err)
	}
	// Whitespace-only phase strips to "" and is unknown, as in Python.
	if _, err := ToolProfile(tools, "  "); err == nil {
		t.Fatal("whitespace phase accepted")
	}
	if _, err := ToolProfile(tools, "nope"); err == nil {
		t.Fatal("unknown phase accepted")
	}
	if _, err := ToolProfile([]map[string]any{{"name": "x"}}, "admin"); err == nil {
		t.Fatal("tool missing schema keys accepted")
	}
}

func TestReceiptParity(t *testing.T) {
	errors := make([]any, 20)
	for i := range errors {
		errors[i] = "a"
	}
	r := Receipt(map[string]any{"ok": false, "errors": errors}, 5, "")
	if r["verdict"] != "attention" {
		t.Fatalf("verdict: %v", r)
	}
	if got := len(r["first_failures"].([]any)); got != 5 {
		t.Fatalf("first_failures len = %d, want 5", got)
	}
	want := "be24157c56b56c6bea472f7b6f9bbb2cb3f95e76ae456722ca3e71397c78a7d8"
	if r["sha256"] != want {
		t.Fatalf("sha256 = %v, want %v", r["sha256"], want)
	}
	if r["receipt_tokens_est"] != 24 || r["payload_tokens_est"] != 32 ||
		r["detail_path"] != nil {
		t.Fatalf("receipt: %v", r)
	}
	counts := r["counts"].(map[string]any)
	if counts["errors"] != 20 {
		t.Fatalf("counts: %v", counts)
	}
}

func TestReceiptVerdictRules(t *testing.T) {
	if r := Receipt(map[string]any{"valid": true}, 5, "d.md"); r["verdict"] != "ok" ||
		r["detail_path"] != "d.md" {
		t.Fatalf("ok receipt: %v", r)
	}
	// Explicit verdict wins over attention, as in Python.
	r := Receipt(map[string]any{"ok": false, "verdict": "rejected"}, 5, "")
	if r["verdict"] != "rejected" {
		t.Fatalf("explicit verdict: %v", r)
	}
	// List payload counts items; maxItems 0 means 5, clamped to [1,50].
	if r := Receipt([]any{1, 2, 3}, 0, ""); r["counts"].(map[string]any)["items"] != 3 {
		t.Fatalf("list receipt: %v", r)
	}
	many := make([]any, 60)
	r = Receipt(map[string]any{"failures": many}, 100, "")
	if got := len(r["first_failures"].([]any)); got != 50 {
		t.Fatalf("clamped first_failures = %d, want 50", got)
	}
}

func TestInvoiceSummaryParity(t *testing.T) {
	s, err := InvoiceSummary([]map[string]any{
		{"tokens": 100, "phase": "a", "category": "x", "measured": true},
		{"tokens": 50, "phase": "a", "category": "y"},
	}, 1000, 2)
	if err != nil {
		t.Fatal(err)
	}
	if s["entries"] != 2 || s["total_tokens"] != 150 ||
		s["measured_tokens"] != 100 || s["estimated_tokens"] != 50 ||
		s["budget_tokens"] != 1000 || s["budget_used_percent"] != 15.0 ||
		s["alert_80_percent"] != false || s["over_budget"] != false ||
		s["cost_per_verified_deliverable"] != 75.0 {
		t.Fatalf("invoice: %v", s)
	}
	if !reflect.DeepEqual(s["by_phase"], map[string]any{"a": 150}) ||
		!reflect.DeepEqual(s["by_category"], map[string]any{"x": 100, "y": 50}) {
		t.Fatalf("breakdown: %v", s)
	}
}

func TestInvoiceSummaryBudgetRules(t *testing.T) {
	// No budget: None fields, no alerts (Python parity).
	s, err := InvoiceSummary([]map[string]any{
		{"tokens": 100, "phase": "a", "category": "x"},
	}, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if s["budget_tokens"] != nil || s["budget_used_percent"] != nil ||
		s["cost_per_verified_deliverable"] != 50.0 {
		t.Fatalf("no-budget invoice: %v", s)
	}
	// 80% alert and over-budget; missing phase/category -> unknown.
	s, err = InvoiceSummary([]map[string]any{{"tokens": 850}}, 1000, 0)
	if err != nil {
		t.Fatal(err)
	}
	if s["alert_80_percent"] != true || s["over_budget"] != false ||
		s["cost_per_verified_deliverable"] != nil {
		t.Fatalf("alert invoice: %v", s)
	}
	if !reflect.DeepEqual(s["by_phase"], map[string]any{"unknown": 850}) {
		t.Fatalf("unknown phase: %v", s)
	}
	s, err = InvoiceSummary([]map[string]any{{"tokens": 1001}}, 1000, 0)
	if err != nil || s["over_budget"] != true {
		t.Fatalf("over budget: %v %v", s, err)
	}
	if _, err := InvoiceSummary([]map[string]any{{"tokens": "lots"}}, 0, 0); err == nil {
		t.Fatal("non-numeric tokens accepted")
	}
	// Python int("500") parses; int(10.9) truncates.
	s, err = InvoiceSummary([]map[string]any{
		{"tokens": "500"}, {"tokens": 10.9},
	}, 0, 0)
	if err != nil || s["total_tokens"] != 510 {
		t.Fatalf("loose tokens: %v %v", s, err)
	}
}

func TestPhaseProfilesAndStatusMap(t *testing.T) {
	if len(PhaseProfiles["claim"]) != 6 || len(PhaseProfiles["production"]) != 12 ||
		len(PhaseProfiles["verification"]) != 10 || len(PhaseProfiles["delegate"]) != 4 ||
		len(PhaseProfiles["admin"]) != 0 {
		t.Fatalf("profiles: %v", PhaseProfiles)
	}
	if StatusToPhase["ready"] != "claim" || StatusToPhase["in-progress"] != "production" ||
		StatusToPhase["in-verification"] != "verification" || StatusToPhase["done"] != "admin" {
		t.Fatalf("status map: %v", StatusToPhase)
	}
}
