package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
	"time"
)

// Expired lease wiring: a claimed mission whose lease dies returns
// to ready inside the next claim transaction instead of hanging.
func TestClaimRecoversExpiredLease(t *testing.T) {
	s, _ := newTestServer(t)
	call(t, s, "workflow_mission_create", map[string]any{
		"mission_id": "M-lease", "batch_id": "b1", "title": "Lease",
		"objective": "Synthetic lease objective", "owner": "producer"})
	call(t, s, "workflow_mission_next", map[string]any{"owner": "producer", "claim": true, "actor": "w1"})
	// Backdate the lease past expiry+grace directly in the queue file.
	state := s.Companion.StateDir
	path := filepath.Join(state, "queue.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	json.Unmarshal(raw, &doc)
	mission := doc["batches"].(map[string]any)["b1"].([]any)[0].(map[string]any)
	mission["claim_lease"].(map[string]any)["expires_at"] =
		time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano)
	raw, _ = json.Marshal(doc)
	os.WriteFile(path, raw, 0o600)
	next := call(t, s, "workflow_mission_next", map[string]any{"owner": "producer", "claim": true, "actor": "w2"})
	if next["mission"].(map[string]any)["mission_id"] != "M-lease" {
		t.Fatalf("recovered mission not reclaimed: %v", next)
	}
	recs, _ := next["lease_recoveries"].([]missionqueue.LeaseRecovery)
	if len(recs) != 1 {
		t.Fatalf("lease_recoveries=%v", next["lease_recoveries"])
	}
	// Ecosystem evaluation runs over the live queue, read-only.
	eval, err := s.Companion.EvaluateNow(map[string]bool{"producer": true}, false)
	if err != nil {
		t.Fatal(err)
	}
	if eval["startup_pack_bytes"].(int) <= 0 || eval["queue_summary"] == "" {
		t.Fatalf("eval=%v", eval)
	}
	// ops_observe carries the ecosystem evaluation.
	obs := call(t, s, "workflow_ops_observe", map[string]any{})
	if _, ok := obs["ecosystem"].(map[string]any); !ok {
		t.Fatalf("ops_observe without ecosystem: %v", obs)
	}
}
