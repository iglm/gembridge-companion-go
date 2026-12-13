package delegatetools

import (
	"encoding/json"
	"strings"
	"testing"
)

func goodReport() map[string]any {
	return map[string]any{
		"outcome":       "in-verification",
		"summary":       "Fixed float rounding in pricing; Decimal everywhere.",
		"diff":          []any{"src/pricing.py: Decimal quantize"},
		"tests":         []any{"unittest: 42 passed"},
		"risks":         []any{"legacy invoices keep old rounding"},
		"next_step":     "verifier cold review",
		"files_changed": []any{"src/pricing.py", "tests/test_pricing.py"},
	}
}

func TestClampReportCap(t *testing.T) {
	if capValue, err := ClampReportCap(nil); err != nil || capValue != 4096 {
		t.Fatalf("default cap: %d %v", capValue, err)
	}
	if _, err := ClampReportCap(10); err == nil {
		t.Fatal("tiny cap must fail")
	}
	if capValue, err := ClampReportCap("2048"); err != nil || capValue != 2048 {
		t.Fatalf("string cap: %d %v", capValue, err)
	}
}

func TestBuildDelegation(t *testing.T) {
	built, err := BuildDelegation(BuildDelegationOptions{
		MissionID: "D1", BatchID: "delegated", Title: "Audit pricing",
		Objective: "Review rounding.", Worker: "worker-1",
		Verifier: "verifier-1", Host: "host-1",
		ContextRefs:      []string{"src/pricing.py"},
		Constraints:      []string{"No publishing"},
		AcceptanceChecks: []string{"unittest suite green"},
		MaxReportBytes:   4096, ReportPath: "informe.md",
	})
	if err != nil {
		t.Fatal(err)
	}
	meta := built["meta"].(map[string]any)
	if meta["protocol"] != "delegate-zero-wait/1" {
		t.Fatalf("meta: %v", meta)
	}
	prompt := built["dispatch_prompt"].(string)
	for _, want := range []string{"workflow__workflow_delegate_report",
		"4096", "verifier-1", "informe.md"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q", want)
		}
	}
	policy := built["wait_policy"].(map[string]any)
	if policy["host_tokens_while_waiting"] != 0 {
		t.Fatalf("wait policy: %v", policy)
	}
}

func TestBuildDelegationGuards(t *testing.T) {
	base := BuildDelegationOptions{
		MissionID: "X", BatchID: "B", Title: "t", Objective: "o",
		Worker: "w", Verifier: "v", AcceptanceChecks: []string{"c"}}
	same := base
	same.Verifier = "w"
	if _, err := BuildDelegation(same); err == nil {
		t.Fatal("worker==verifier must fail")
	}
	noChecks := base
	noChecks.AcceptanceChecks = nil
	if _, err := BuildDelegation(noChecks); err == nil {
		t.Fatal("missing acceptance checks must fail")
	}
	badCap := base
	badCap.MaxReportBytes = 999999
	if _, err := BuildDelegation(badCap); err == nil {
		t.Fatal("oversize cap must fail")
	}
}

func TestValidateDelegateReport(t *testing.T) {
	normalized, err := ValidateDelegateReport(goodReport(), 4096)
	if err != nil {
		t.Fatal(err)
	}
	if normalized["_bytes"].(int) > 4096 ||
		len(normalized["_sha256"].(string)) != 64 {
		t.Fatalf("normalized: %v", normalized)
	}
	unknown := goodReport()
	unknown["full_transcript"] = "..."
	if _, err := ValidateDelegateReport(unknown, 4096); err == nil ||
		!strings.Contains(err.Error(), "unknown report fields") {
		t.Fatalf("unknown field: %v", err)
	}
	noTests := goodReport()
	noTests["tests"] = []any{}
	if _, err := ValidateDelegateReport(noTests, 4096); err == nil {
		t.Fatal("empty tests must fail for in-verification")
	}
	bloated := goodReport()
	bloated["summary"] = strings.Repeat("x", 590)
	diff := make([]any, 12)
	for i := range diff {
		diff[i] = strings.Repeat("y", 290)
	}
	bloated["diff"] = diff
	if _, err := ValidateDelegateReport(bloated, 1024); err == nil ||
		!strings.Contains(err.Error(), "cap is 1024") {
		t.Fatalf("byte cap: %v", err)
	}
}

// Parity anchor: canonical JSON bytes/hash computed by the Python
// validate_delegate_report for this exact report (183 bytes).
func TestValidateDelegateReportPythonParityHash(t *testing.T) {
	normalized, err := ValidateDelegateReport(map[string]any{
		"outcome": "in-verification", "summary": "Fixed <rounding> & más.",
		"diff": []any{"a.py: Decimal"}, "tests": []any{"42 passed"},
		"risks": []any{"legacy"}, "next_step": "cold review",
		"files_changed": []any{"a.py"},
	}, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if normalized["_bytes"] != 183 || normalized["_sha256"] !=
		"0fa90b27790f32da7747a4b61ba7558c2b9ad66738a0de531441a65cd1ba8688" {
		t.Fatalf("parity drift: %v %v", normalized["_bytes"], normalized["_sha256"])
	}
}

func TestValidateBlockedReport(t *testing.T) {
	normalized, err := ValidateDelegateReport(map[string]any{
		"outcome": "blocked",
		"summary": "Context file missing from workspace.",
		"blocker": map[string]any{
			"reason":                 "src/pricing.py not in workspace",
			"unblocked_by":           "host seeds the file",
			"advances_while_blocked": []any{"read tests"},
		},
	}, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if normalized["next_step"] != "Unblock via host seeds the file" {
		t.Fatalf("next_step default: %v", normalized["next_step"])
	}
	if _, err := ValidateDelegateReport(map[string]any{
		"outcome": "blocked", "summary": "x"}, 4096); err == nil {
		t.Fatal("blocked without blocker object must fail")
	}
}

func TestCompactStatusAndReviewPrompt(t *testing.T) {
	mission := map[string]any{
		"mission_id": "D1", "batch_id": "delegated",
		"status": "in-verification", "owner": "worker-1",
		"parameters": map[string]any{
			"delegation": map[string]any{
				"worker": "worker-1", "verifier": "verifier-1",
				"acceptance_checks": []any{"unittest suite green"}},
			"delegate_report": map[string]any{
				"bytes": 321, "sha256": "abc", "summary": "done headline"},
		},
		"history": []any{map[string]any{"timestamp": "2026-12-13T00:00:00Z"}},
	}
	status := CompactStatus(mission)
	if status["wake_host"] != true || status["worker"] != "worker-1" ||
		status["report_bytes"] != 321 {
		t.Fatalf("status: %v", status)
	}
	raw, _ := json.Marshal(status)
	if len(raw) >= 700 {
		t.Fatalf("poll reply must stay tiny: %d bytes", len(raw))
	}
	meta := mission["parameters"].(map[string]any)["delegation"].(map[string]any)
	prompt := ReviewPrompt("D1", "delegated", meta, map[string]any{
		"summary": "done headline", "files_changed": []any{"src/pricing.py"}})
	for _, want := range []string{"COLD REVIEW", "must not trust its summary",
		"unittest suite green"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("review prompt missing %q", want)
		}
	}
}
