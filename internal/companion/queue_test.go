package companion

import (
	"errors"
	"testing"
	"time"
)

func TestLifecycleProducerCannotVerify(t *testing.T) {
	q := NewQueue()
	if _, err := q.Create("M-1", "demo", SizeS); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Claim("M-1", "agent-a", time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := q.SubmitForVerification("M-1", nil); !errors.Is(err, ErrEvidenceRequired) {
		t.Fatalf("expected ErrEvidenceRequired, got %v", err)
	}
	if _, err := q.SubmitForVerification("M-1", []string{"sha256:abc"}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Verify("M-1", "agent-a", true); !errors.Is(err, ErrSameVerifier) {
		t.Fatalf("expected ErrSameVerifier, got %v", err)
	}
	m, err := q.Verify("M-1", "agent-b", true)
	if err != nil {
		t.Fatal(err)
	}
	if m.Status != StatusDone || m.Verifier != "agent-b" {
		t.Fatalf("unexpected mission: %+v", m)
	}
}

func TestLeaseHeldAndHeartbeat(t *testing.T) {
	q := NewQueue()
	_, _ = q.Create("M-2", "lease", SizeM)
	if _, err := q.Claim("M-2", "agent-a", time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Claim("M-2", "agent-b", time.Minute); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("expected ErrLeaseHeld, got %v", err)
	}
	if _, err := q.Heartbeat("M-2", "agent-b", time.Minute); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("expected ErrLeaseHeld on heartbeat, got %v", err)
	}
	if _, err := q.Heartbeat("M-2", "agent-a", time.Minute); err != nil {
		t.Fatal(err)
	}
}

func TestBlockerMustBeCoded(t *testing.T) {
	q := NewQueue()
	_, _ = q.Create("M-3", "blocked", SizeL)
	if _, err := q.Block("M-3", "waiting"); !errors.Is(err, ErrBlockerRequired) {
		t.Fatalf("expected ErrBlockerRequired, got %v", err)
	}
	m, err := q.Block("M-3", "B-DATOS")
	if err != nil {
		t.Fatal(err)
	}
	if m.Status != StatusBlocked || m.BlockerCode != "B-DATOS" {
		t.Fatalf("unexpected mission: %+v", m)
	}
}

func TestNextSmallestFirst(t *testing.T) {
	q := NewQueue()
	_, _ = q.Create("M-big", "big", SizeL)
	_, _ = q.Create("M-small", "small", SizeS)
	next, ok := q.Next()
	if !ok || next.ID != "M-small" {
		t.Fatalf("expected M-small first, got %+v ok=%v", next, ok)
	}
}
