package missionqueue

import (
	"testing"
	"time"
)

func leasedMission(id, owner string, expires time.Time, recoveries int) *Mission {
	m := NewMission(id, "b1", "manual", "t", "o")
	m.Status = EnCurso
	m.Owner = owner
	m.LeaseRecoveries = recoveries
	m.ClaimLease = map[string]any{"owner": owner,
		"heartbeat_at": expires.Add(-time.Hour).Format(time.RFC3339Nano),
		"expires_at":   expires.Format(time.RFC3339Nano)}
	return m
}

func TestRecoverExpiredLeaseReturnsToReady(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	q := NewBatchQueue("q", "test")
	q.AddMission(leasedMission("M-expired", "w1", now.Add(-time.Hour), 0), false)
	q.AddMission(leasedMission("M-alive", "w2", now.Add(time.Hour), 0), false)
	q.AddMission(leasedMission("M-grace", "w3", now.Add(-time.Minute), 0), false)
	out := q.RecoverExpiredLeases(now, 5*time.Minute, 3)
	if len(out) != 1 || out[0].MissionID != "M-expired" || out[0].Outcome != "returned-to-ready" {
		t.Fatalf("out=%+v", out)
	}
	m, _ := q.GetMission("b1", "M-expired")
	if m.Status != Lista || m.ClaimLease != nil || m.LeaseRecoveries != 1 {
		t.Fatalf("mission=%+v", m)
	}
	if len(m.History) == 0 || m.History[len(m.History)-1]["event"] != "lease_expired_recovered" {
		t.Fatalf("no recovery event: %v", m.History)
	}
	// Idempotent sweep: nothing left to recover.
	if again := q.RecoverExpiredLeases(now, 5*time.Minute, 3); len(again) != 0 {
		t.Fatalf("second sweep=%+v", again)
	}
}

func TestRecoverExpiredLeaseBlocksAfterMaxAttempts(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	q := NewBatchQueue("q", "test")
	q.AddMission(leasedMission("M-bounce", "w1", now.Add(-2*time.Hour), 2), false)
	out := q.RecoverExpiredLeases(now, 5*time.Minute, 3)
	if len(out) != 1 || out[0].Outcome != "blocked-no-activity" || out[0].Attempts != 3 {
		t.Fatalf("out=%+v", out)
	}
	m, _ := q.GetMission("b1", "M-bounce")
	if m.Status != Bloqueada || m.Blocker == nil {
		t.Fatalf("mission=%+v blocker=%+v", m.Status, m.Blocker)
	}
}
