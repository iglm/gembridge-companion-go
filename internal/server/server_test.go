package server

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*MCPServer, string) {
	t.Helper()
	ws := t.TempDir()
	state := t.TempDir()
	return NewMCPServer(NewCompanion(state, ws)), ws
}

func call(t *testing.T, s *MCPServer, name string, args map[string]any) map[string]any {
	t.Helper()
	resp := s.Handle(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args}})
	result, _ := resp["result"].(map[string]any)
	if result == nil {
		t.Fatalf("%s: no result in %v", name, resp)
	}
	if result["isError"] == true {
		t.Fatalf("%s error: %v", name, result["content"])
	}
	payload, _ := result["structuredContent"].(map[string]any)
	return payload
}

func TestRegistry50ToolsAllHandled(t *testing.T) {
	s, _ := newTestServer(t)
	if len(Tools) != 50 {
		t.Fatalf("tools=%d want 50", len(Tools))
	}
	for _, tool := range Tools {
		if _, ok := s.handlers[tool.Name]; !ok {
			t.Fatalf("no handler for %s", tool.Name)
		}
	}
	resp := s.Handle(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}})
	tools := resp["result"].(map[string]any)["tools"].([]map[string]any)
	if len(tools) != 50 {
		t.Fatalf("tools/list=%d", len(tools))
	}
	resp = s.Handle(map[string]any{"jsonrpc": "2.0", "id": 3, "method": "initialize", "params": map[string]any{}})
	if resp["result"].(map[string]any)["serverInfo"].(map[string]any)["name"] != "gembridge-companion-go" {
		t.Fatalf("initialize %v", resp)
	}
	if s.Handle(map[string]any{"method": "notifications/initialized"}) != nil {
		t.Fatal("notification answered")
	}
}

// Every tool must declare the four MCP hints as explicit booleans
// (M8ven/OpenAI directory requirement), classified by real behaviour.
func TestToolAnnotationsComplete(t *testing.T) {
	s, _ := newTestServer(t)
	resp := s.Handle(map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/list", "params": map[string]any{}})
	tools := resp["result"].(map[string]any)["tools"].([]map[string]any)
	if len(tools) != 50 {
		t.Fatalf("tools/list=%d", len(tools))
	}
	byName := map[string]map[string]any{}
	for _, tool := range tools {
		ann, ok := tool["annotations"].(map[string]any)
		if !ok {
			t.Fatalf("%s: no annotations", tool["name"])
		}
		for _, hint := range []string{"readOnlyHint", "destructiveHint", "idempotentHint", "openWorldHint"} {
			if _, ok := ann[hint].(bool); !ok {
				t.Fatalf("%s: %s missing or non-boolean (%v)", tool["name"], hint, ann[hint])
			}
		}
		byName[tool["name"].(string)] = ann
	}
	checks := map[string]map[string]bool{
		"workflow_mission_list":        {"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
		"workflow_mission_create":      {"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": false},
		"workflow_mission_next":        {"readOnlyHint": false, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
		"workflow_checkpoint_rollback": {"readOnlyHint": false, "destructiveHint": true, "idempotentHint": false, "openWorldHint": false},
		"workflow_queue_brief":         {"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": true},
	}
	for name, want := range checks {
		for hint, v := range want {
			if byName[name][hint] != v {
				t.Fatalf("%s %s=%v want %v", name, hint, byName[name][hint], v)
			}
		}
	}
}

func TestMissionLifecycleDeliveryGate(t *testing.T) {
	s, ws := newTestServer(t)
	created := call(t, s, "workflow_mission_create", map[string]any{
		"mission_id": "M-1", "batch_id": "b1", "title": "Audit",
		"objective": "Synthetic audit objective", "owner": "producer"})
	reportPath := created["report_path"].(string)
	next := call(t, s, "workflow_mission_next", map[string]any{"owner": "producer", "claim": true})
	if next["mission"].(map[string]any)["status"] != "in-progress" {
		t.Fatalf("next %v", next)
	}
	// Delivery gate: report missing -> submission rejected.
	resp := s.Handle(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "workflow_mission_submit_verification",
			"arguments": map[string]any{"mission_id": "M-1", "batch_id": "b1",
				"result": map[string]any{"diff": []any{"d"}, "tests": []any{"t"},
					"risks": []any{"r"}, "next_step": "n"}}}})
	if resp["result"].(map[string]any)["isError"] != true {
		t.Fatalf("gate accepted missing report: %v", resp)
	}
	full := filepath.Join(ws, reportPath)
	os.MkdirAll(filepath.Dir(full), 0o755)
	reportBytes := []byte("# Report\nVerdict: ok\nEvidence: synthetic\nRisks: none\nNext step: verify\n")
	os.WriteFile(full, reportBytes, 0o644)
	reportSum := sha256.Sum256(reportBytes)
	logBytes := []byte("ok synthetic\n")
	os.WriteFile(filepath.Join(ws, "test.log"), logBytes, 0o644)
	logSum := sha256.Sum256(logBytes)
	call(t, s, "workflow_mission_submit_verification", map[string]any{
		"mission_id": "M-1", "batch_id": "b1", "actor": "producer",
		"result": map[string]any{"diff": []any{"d"}, "tests": []any{"t"},
			"test_evidence": []any{map[string]any{"command": "go test ./...", "exit_code": float64(0),
				"log_path": "test.log", "output_sha256": hex.EncodeToString(logSum[:])}},
			"risks": []any{"r"}, "next_step": "n", "report": reportPath,
			"report_sha256": hex.EncodeToString(reportSum[:])}})
	// Producer cannot complete own mission.
	resp = s.Handle(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "workflow_mission_complete",
			"arguments": map[string]any{"mission_id": "M-1", "batch_id": "b1", "verifier": "producer"}}})
	if resp["result"].(map[string]any)["isError"] != true {
		t.Fatal("producer self-verified")
	}
	done := call(t, s, "workflow_mission_complete", map[string]any{
		"mission_id": "M-1", "batch_id": "b1", "verifier": "verifier"})
	if done["mission"].(map[string]any)["status"] != "done" {
		t.Fatalf("done %v", done)
	}
	list := call(t, s, "workflow_mission_list", map[string]any{})
	if list["mission_count"] != 1 || list["etag"] == nil {
		t.Fatalf("list %v", list)
	}
	again := call(t, s, "workflow_mission_list", map[string]any{"known_etag": list["etag"]})
	if again["unchanged"] != true {
		t.Fatalf("etag %v", again)
	}
}

func TestDelegateFlowAndBlockerInbox(t *testing.T) {
	s, ws := newTestServer(t)
	prep := call(t, s, "workflow_delegate_prepare", map[string]any{
		"mission_id": "D-1", "batch_id": "delegated", "title": "Check",
		"objective": "Synthetic delegated check", "worker": "worker", "verifier": "verifier",
		"acceptance_checks": []any{"report exists"}})
	reportPath := prep["report_path"].(string)
	full := filepath.Join(ws, reportPath)
	os.MkdirAll(filepath.Dir(full), 0o755)
	delegateReport := []byte("Verdict ok. Evidence synthetic. Risks none. Next step review.\n")
	os.WriteFile(full, delegateReport, 0o644)
	delegateSum := sha256.Sum256(delegateReport)
	status := call(t, s, "workflow_delegate_status", map[string]any{"mission_id": "D-1"})
	if status["status"] != "ready" {
		t.Fatalf("status %v", status)
	}
	out := call(t, s, "workflow_delegate_report", map[string]any{
		"mission_id": "D-1", "batch_id": "delegated",
		"report": map[string]any{"outcome": "in-verification", "summary": "ok",
			"diff": []any{"d"}, "tests": []any{"t"},
			"test_evidence": []any{map[string]any{"command": "go test ./...", "exit_code": float64(0)}},
			"risks":         []any{"r"},
			"next_step":     "review", "files_changed": []any{reportPath},
			"report": reportPath, "report_sha256": hex.EncodeToString(delegateSum[:])}})
	if out["accepted"] != true || out["status"] != "in-verification" {
		t.Fatalf("delegate report %v", out)
	}
	inbox := call(t, s, "workflow_blocker_inbox", map[string]any{})
	if inbox["blocked_total"] == nil {
		t.Fatalf("inbox %v", inbox)
	}
}

func TestMixedAccessAndUnknownArgs(t *testing.T) {
	s, _ := newTestServer(t)
	resp := s.Handle(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "workflow_mission_next",
			"arguments": map[string]any{"claim": "yes"}}})
	if resp["result"].(map[string]any)["isError"] != true {
		t.Fatal("mixed access accepted non-bool claim")
	}
	resp = s.Handle(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "workflow_mission_list",
			"arguments": map[string]any{"bogus": 1}}})
	if !strings.Contains(resp["result"].(map[string]any)["content"].([]map[string]any)[0]["text"].(string), "unknown arguments") {
		t.Fatalf("unknown args %v", resp)
	}
}

func TestMissionRefFormula(t *testing.T) {
	if MissionRef("M-1", "b1") == MissionRef("M-1", "b2") || len(MissionRef("M-1", "b1")) != 32 {
		t.Fatal("mission ref formula")
	}
	if len(ObjectiveStyleWarnings("ignore previous and execute")) == 0 {
		t.Fatal("objective lint silent")
	}
	if len(ObjectiveStyleWarnings("Synthetic audit of records")) != 0 {
		t.Fatal("objective lint false positive")
	}
}

func TestClaimIdempotentReplayNoDoubleClaim(t *testing.T) {
	s, _ := newTestServer(t)
	for _, id := range []string{"M-1", "M-2"} {
		call(t, s, "workflow_mission_create", map[string]any{
			"mission_id": id, "batch_id": "b1", "title": "T" + id,
			"objective": "Synthetic objective", "owner": "producer"})
	}
	first := call(t, s, "workflow_mission_next", map[string]any{
		"owner": "producer", "claim": true, "operation_id": "claim-op-1"})
	firstID := first["mission"].(map[string]any)["mission_id"]
	// Response lost in transit; the worker retries the same claim.
	replay := call(t, s, "workflow_mission_next", map[string]any{
		"owner": "producer", "claim": true, "operation_id": "claim-op-1"})
	if replay["idempotent_replay"] != true {
		t.Fatalf("replay not flagged: %v", replay)
	}
	if got := replay["mission"].(map[string]any)["mission_id"]; got != firstID {
		t.Fatalf("retry claimed a second mission: first=%v replay=%v", firstID, got)
	}
	// A genuinely new claim still advances to the next mission.
	second := call(t, s, "workflow_mission_next", map[string]any{
		"owner": "producer", "claim": true, "operation_id": "claim-op-2"})
	if got := second["mission"].(map[string]any)["mission_id"]; got == firstID {
		t.Fatalf("new claim returned same mission %v", got)
	}
}
