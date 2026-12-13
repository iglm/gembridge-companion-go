package coordination

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

func TestClaimRejectsOverlapByAnotherAgent(t *testing.T) {
	var r Registry
	if _, err := r.Claim("M-1", "agent-a", []string{"internal/server/"}, time.Hour, t0); err != nil {
		t.Fatal(err)
	}
	_, err := r.Claim("M-2", "agent-b", []string{"internal/server/handlers.go"}, time.Hour, t0)
	if err == nil || !strings.Contains(err.Error(), "agent-a") {
		t.Fatalf("expected conflict naming holder, got %v", err)
	}
	// Non-overlapping paths are fine.
	if _, err := r.Claim("M-2", "agent-b", []string{"docs/reglas.md"}, time.Hour, t0); err != nil {
		t.Fatal(err)
	}
}

func TestClaimExpiryAndRelease(t *testing.T) {
	var r Registry
	if _, err := r.Claim("M-1", "agent-a", []string{"a.go"}, time.Minute, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Release("M-1", "agent-b", t0); err == nil {
		t.Fatal("releasing another agent's claim must fail")
	}
	released, err := r.Release("M-1", "agent-a", t0)
	if err != nil || len(released) != 1 {
		t.Fatalf("release: %v %v", released, err)
	}
	if _, err := r.Claim("M-2", "agent-b", []string{"a.go"}, time.Minute, t0); err != nil {
		t.Fatal(err)
	}
	// After expiry the path is claimable again.
	if _, err := r.Claim("M-3", "agent-c", []string{"a.go"}, time.Minute, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizePathRejectsEscapes(t *testing.T) {
	for _, p := range []string{"", "/etc/passwd", "../secret", "a/../../b"} {
		if _, err := NormalizePath(p); err == nil {
			t.Fatalf("path %q must be rejected", p)
		}
	}
	n, err := NormalizePath("internal//server/./x.go")
	if err != nil || n != "internal/server/x.go" {
		t.Fatalf("normalize: %q %v", n, err)
	}
}

func TestValidateHandoffRequiresAllFields(t *testing.T) {
	_, err := ValidateHandoff(Handoff{MissionID: "M-1", Agent: "a"})
	if err == nil {
		t.Fatal("empty handoff must fail")
	}
	for _, field := range []string{"files_touched", "tests_run", "risks", "next_step"} {
		if !strings.Contains(err.Error(), field) {
			t.Fatalf("error must list %s: %v", field, err)
		}
	}
	ok, err := ValidateHandoff(Handoff{
		MissionID: "M-1", Agent: "a",
		FilesTouched: []string{"x.go"}, TestsRun: []string{"go test ./... ok"},
		Risks: []string{"none known"}, NextStep: "verifier reviews",
	})
	if err != nil || ok.NextStep == "" {
		t.Fatalf("valid handoff: %+v %v", ok, err)
	}
}

func TestValidateBlockerRequiresOwnerAndProgress(t *testing.T) {
	if _, err := ValidateBlocker(Blocker{Reason: "waiting"}); err == nil {
		t.Fatal("ambiguous blocker must fail")
	}
	if _, err := ValidateBlocker(Blocker{
		Reason: "route down", UnblockedBy: "route recovery",
		AdvancesWhileBlocked: []string{"docs lane continues"},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCheckVerifierProducerMustDiffer(t *testing.T) {
	if err := CheckVerifier("a", "a", "a", "a"); err == nil {
		t.Fatal("self-verification must fail")
	}
	if err := CheckVerifier("a", "b", "c", ""); err == nil {
		t.Fatal("unnamed verifier must fail")
	}
	if err := CheckVerifier("a", "b", "c", "d"); err != nil {
		t.Fatal(err)
	}
}
