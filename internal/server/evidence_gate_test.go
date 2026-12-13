package server

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
)

func callErr(t *testing.T, s *MCPServer, name string, args map[string]any) string {
	t.Helper()
	resp := s.Handle(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args}})
	result, _ := resp["result"].(map[string]any)
	if result == nil || result["isError"] != true {
		t.Fatalf("%s: expected error, got %v", name, resp)
	}
	return result["content"].([]map[string]any)[0]["text"].(string)
}

func boundResult(reportPath string, reportBytes []byte) map[string]any {
	sum := sha256.Sum256(reportBytes)
	return map[string]any{
		"diff": []any{"d"}, "tests": []any{"t"},
		"test_evidence": []any{map[string]any{"command": "go test ./...", "exit_code": float64(0)}},
		"risks":         []any{"r"}, "next_step": "n",
		"report": reportPath, "report_sha256": hex.EncodeToString(sum[:]),
	}
}

func submitReady(t *testing.T, s *MCPServer, ws, missionID string) string {
	t.Helper()
	created := call(t, s, "workflow_mission_create", map[string]any{
		"mission_id": missionID, "batch_id": "b1", "title": "T",
		"objective": "Synthetic objective", "owner": "producer"})
	reportPath := created["report_path"].(string)
	call(t, s, "workflow_mission_next", map[string]any{
		"owner": "producer", "claim": true, "actor": "producer"})
	full := filepath.Join(ws, reportPath)
	os.MkdirAll(filepath.Dir(full), 0o755)
	body := []byte("Verdict ok\nEvidence synthetic\nRisks none\nNext step verify\n")
	os.WriteFile(full, body, 0o644)
	call(t, s, "workflow_mission_submit_verification", map[string]any{
		"mission_id": missionID, "batch_id": "b1", "actor": "producer",
		"result": boundResult(reportPath, body)})
	return reportPath
}

func TestGateRejectsDeclaredOnlyEvidence(t *testing.T) {
	s, ws := newTestServer(t)
	created := call(t, s, "workflow_mission_create", map[string]any{
		"mission_id": "M-1", "batch_id": "b1", "title": "T",
		"objective": "Synthetic objective", "owner": "producer"})
	reportPath := created["report_path"].(string)
	call(t, s, "workflow_mission_next", map[string]any{"owner": "producer", "claim": true})
	full := filepath.Join(ws, reportPath)
	os.MkdirAll(filepath.Dir(full), 0o755)
	body := []byte("Verdict ok\nEvidence synthetic\nRisks none\nNext step verify\n")
	os.WriteFile(full, body, 0o644)
	// Report exists but result binds neither hash nor executed test.
	msg := callErr(t, s, "workflow_mission_submit_verification", map[string]any{
		"mission_id": "M-1", "batch_id": "b1",
		"result": map[string]any{"diff": []any{"d"}, "tests": []any{"all green, trust me"},
			"risks": []any{"r"}, "next_step": "n", "report": reportPath}})
	if !strings.Contains(msg, "report_sha256") || !strings.Contains(msg, "test_evidence") {
		t.Fatalf("gate message: %s", msg)
	}
	// Failing executed test does not pass either.
	bad := boundResult(reportPath, body)
	bad["test_evidence"] = []any{map[string]any{"command": "go test ./...", "exit_code": float64(1)}}
	msg = callErr(t, s, "workflow_mission_submit_verification", map[string]any{
		"mission_id": "M-1", "batch_id": "b1", "result": bad})
	if !strings.Contains(msg, "exit_code=1") {
		t.Fatalf("failing test accepted: %s", msg)
	}
}

func TestVerifierDistinctFromLeaseAndSubmitterAliases(t *testing.T) {
	s, ws := newTestServer(t)
	submitReady(t, s, ws, "M-1")
	for _, alias := range []string{"producer", " Producer ", "PRODUCER"} {
		msg := callErr(t, s, "workflow_mission_complete", map[string]any{
			"mission_id": "M-1", "batch_id": "b1", "verifier": alias})
		if !strings.Contains(msg, "cannot verify") {
			t.Fatalf("alias %q: %s", alias, msg)
		}
	}
	done := call(t, s, "workflow_mission_complete", map[string]any{
		"mission_id": "M-1", "batch_id": "b1", "verifier": "verifier"})
	if done["mission"].(map[string]any)["status"] != "done" {
		t.Fatalf("done %v", done)
	}
}

func TestLegacyMissionWithoutDeliverablesNeedsBoundReport(t *testing.T) {
	s, ws := newTestServer(t)
	companion := s.Companion
	legacy := missionqueue.NewMission("M-old", "b1", "manual", "Old", "Synthetic legacy objective")
	legacy.Status = missionqueue.EnCurso
	legacy.Owner = "producer"
	legacy.Deliverables = nil
	if _, err := companion.transaction(func(q *missionqueue.BatchQueue) (map[string]any, error) {
		return nil, q.AddMission(legacy, true)
	}); err != nil {
		t.Fatal(err)
	}
	msg := callErr(t, s, "workflow_mission_submit_verification", map[string]any{
		"mission_id": "M-old", "batch_id": "b1", "actor": "producer",
		"result": map[string]any{"diff": []any{"d"}, "tests": []any{"t"},
			"risks": []any{"r"}, "next_step": "n"}})
	if !strings.Contains(msg, "legacy") {
		t.Fatalf("legacy declared-only accepted: %s", msg)
	}
	body := []byte("Verdict ok\nEvidence synthetic\nRisks none\nNext step verify\n")
	os.WriteFile(filepath.Join(ws, "legacy-report.md"), body, 0o644)
	call(t, s, "workflow_mission_submit_verification", map[string]any{
		"mission_id": "M-old", "batch_id": "b1", "actor": "producer",
		"result": boundResult("legacy-report.md", body)})
}

func TestListCompactLimitDeclaredOmission(t *testing.T) {
	s, _ := newTestServer(t)
	for _, id := range []string{"M-1", "M-2", "M-3"} {
		call(t, s, "workflow_mission_create", map[string]any{
			"mission_id": id, "batch_id": "b1", "title": "T" + id,
			"objective": "Synthetic objective", "owner": "producer"})
	}
	out := call(t, s, "workflow_mission_list", map[string]any{"compact": true, "limit": float64(2)})
	if out["mission_count"] != 2 || out["matched_total"] != 3 || out["omitted"] != 1 {
		t.Fatalf("list %v", out)
	}
	first := out["missions"].([]map[string]any)[0]
	if _, hasHistory := first["history"]; hasHistory {
		t.Fatalf("compact form carries history: %v", first)
	}
}

func TestPackagePreflightToolSeparatesStages(t *testing.T) {
	s, _ := newTestServer(t)
	hash := strings.Repeat("a", 64)
	out := call(t, s, "workflow_package_preflight", map[string]any{
		"platform": "xbox", "package_name": "LucasMateo.CerezaRoja",
		"publisher": "Lucas Mateo Tabares Franco", "version": "1.0.1",
		"version_code": float64(2), "previous_version": "1.0.0", "previous_version_code": float64(1),
		"artifact_name": "CerezaRoja.msix", "artifact_bytes": float64(123456),
		"artifact_sha256": hash,
		"assets": []any{
			map[string]any{"kind": "icon", "name": "icon.png", "width": float64(512), "height": float64(512), "bytes": float64(100), "sha256": hash},
			map[string]any{"kind": "splash", "name": "splash.png", "width": float64(1920), "height": float64(1080), "bytes": float64(100), "sha256": hash},
			map[string]any{"kind": "screenshot", "name": "shot.png", "width": float64(1920), "height": float64(1080), "bytes": float64(100), "sha256": hash},
		}})
	if out["server_ok"] != true || out["device_ok"] != false || out["stage"] != "device-proof" {
		t.Fatalf("preflight %v", out)
	}
}
