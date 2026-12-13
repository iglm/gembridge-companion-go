package ecosystem

import (
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 13, 6, 4, 0, 0, time.UTC)

func TestIgnitionHonestSingleNotice(t *testing.T) {
	workers := []Worker{
		{ID: "w-sleep", LastActivity: now.Add(-4 * time.Hour), ReadyMission: "M-1", Authorized: true},
		{ID: "w-free", LastActivity: now.Add(-9 * time.Hour), Authorized: true}, // no mission: free
		{ID: "w-fresh", LastActivity: now.Add(-10 * time.Minute), ReadyMission: "M-2", Authorized: true},
		{ID: "w-unauth", LastActivity: now.Add(-9 * time.Hour), ReadyMission: "M-3"},
	}
	got := IgnitionNotices(workers, now, 3*time.Hour)
	if len(got) != 1 || got[0].Worker != "w-sleep" {
		t.Fatalf("notices = %+v", got)
	}
	if got[0].Autonomous {
		t.Fatal("ignition must never claim autonomous wakeup")
	}
	if !strings.Contains(got[0].Prompt, "M-1") || got[0].DedupKey == "" {
		t.Fatalf("prompt/dedup missing: %+v", got[0])
	}
}

func TestReassignStaleVerificationToActiveDistinct(t *testing.T) {
	pending := []PendingVerification{
		{Mission: "M-1", Producer: "prod", Verifier: "stale", AssignedAt: now.Add(-5 * time.Hour)},
		{Mission: "M-2", Producer: "prod", Verifier: "alive", AssignedAt: now.Add(-time.Hour)},
	}
	agents := []AgentActivity{
		{ID: "stale", LastActivity: now.Add(-6 * time.Hour)},
		{ID: "alive", LastActivity: now.Add(-5 * time.Minute), Load: 2},
		{ID: "prod", LastActivity: now},
		{ID: "free", LastActivity: now.Add(-time.Minute), Load: 0},
	}
	got := ReassignStaleVerifications(pending, agents, now, 3*time.Hour)
	if len(got) != 1 || got[0].Mission != "M-1" || got[0].To != "free" || got[0].Pending {
		t.Fatalf("reassignments = %+v", got)
	}
}

func TestReassignNoActiveVerifierStaysPending(t *testing.T) {
	pending := []PendingVerification{{Mission: "M-1", Producer: "prod", Verifier: "stale"}}
	agents := []AgentActivity{
		{ID: "stale", LastActivity: now.Add(-6 * time.Hour)},
		{ID: "prod", LastActivity: now},
	}
	got := ReassignStaleVerifications(pending, agents, now, 3*time.Hour)
	if len(got) != 1 || !got[0].Pending || got[0].To != "" {
		t.Fatalf("must stay explicitly pending: %+v", got)
	}
}

func TestContainAvalancheOrderWIPOneDecision(t *testing.T) {
	burst := []Incoming{
		{ID: "L1", Size: "L", ArrivedAt: now, NeedsHuman: true},
		{ID: "S2", Size: "S", ArrivedAt: now.Add(time.Minute)},
		{ID: "S1", Size: "S", ArrivedAt: now},
		{ID: "M1", Size: "M", ArrivedAt: now, NeedsHuman: true},
	}
	c := Contain(burst, 1, 3) // 2 slots
	if len(c.Admitted) != 2 || c.Admitted[0].ID != "S1" || c.Admitted[1].ID != "S2" {
		t.Fatalf("admitted = %+v", c.Admitted)
	}
	if len(c.Queued) != 2 || c.Queued[0].ID != "M1" || c.Queued[1].ID != "L1" {
		t.Fatalf("queued = %+v", c.Queued)
	}
	if c.Decision == nil || c.Decision.ID != "M1" {
		t.Fatalf("exactly one decision, first needing human: %+v", c.Decision)
	}
	if got := Contain(burst, 5, 2); len(got.Admitted) != 0 || len(got.Queued) != 4 {
		t.Fatalf("over WIP must queue all, drop none: %+v", got)
	}
}

func TestNoiseFilterSilenceWithoutNovelty(t *testing.T) {
	f := NewNoiseFilter(4*time.Hour, -1, -1)
	a := Alert{Key: "worker:idle:w1", Hash: HashState("idle", "4h")}
	if !f.ShouldSend(a, now) {
		t.Fatal("first alert must pass")
	}
	if f.ShouldSend(a, now.Add(24*time.Hour)) {
		t.Fatal("same hash = no novelty = silence, even after window")
	}
	changed := Alert{Key: a.Key, Hash: HashState("idle", "8h")}
	if f.ShouldSend(changed, now.Add(time.Hour)) {
		t.Fatal("changed but inside suppression window must wait")
	}
	if !f.ShouldSend(changed, now.Add(5*time.Hour)) {
		t.Fatal("changed and window passed must send")
	}
}

func TestNoiseFilterQuietHoursDeferNotLose(t *testing.T) {
	f := NewNoiseFilter(0, 22, 6) // 22:00-06:00 wraps midnight
	night := time.Date(2026, 12, 13, 2, 0, 0, 0, time.UTC)
	a := Alert{Key: "k", Hash: HashState("x")}
	if f.ShouldSend(a, night) {
		t.Fatal("quiet hours must suppress")
	}
	morning := time.Date(2026, 12, 13, 7, 0, 0, 0, time.UTC)
	if !f.ShouldSend(a, morning) {
		t.Fatal("deferred alert must pass after quiet hours")
	}
}

func TestStartupPackBudgetAndPointers(t *testing.T) {
	rules := []string{"cola primero", "verificador distinto del productor"}
	pointers := []Pointer{{Title: "Cerebro", Ref: "repo/cerebro"}, {Title: "Cola", Ref: "cola.json"}}
	pack := BuildStartupPack(rules, "40 completadas, 2 bloqueadas", pointers, 40000)
	if pack.Bytes > pack.Budget || pack.SHA256 == "" {
		t.Fatalf("pack = %+v", pack)
	}
	for _, want := range []string{"cola primero", "repo/cerebro", "cola.json"} {
		if !strings.Contains(pack.Text, want) {
			t.Fatalf("pack missing %q", want)
		}
	}
	big := BuildStartupPack(rules, strings.Repeat("resumen largo\n", 5000), pointers, 2000)
	if big.Bytes > 2000 || !strings.Contains(big.Text, "recortado") {
		t.Fatalf("over-budget pack must trim and declare it: bytes=%d", big.Bytes)
	}
}

func TestStartupPackDedupesRulesAndPointers(t *testing.T) {
	pack := BuildStartupPack(
		[]string{"Verificador distinto", "verificador distinto ", "Cola primero"},
		"1 en curso",
		[]Pointer{{Title: "Cerebro", Ref: "repo/cerebro"}, {Title: "Cerebro bis", Ref: "repo/cerebro"}},
		40000)
	if len(pack.Pointers) != 1 {
		t.Fatalf("pointers=%v", pack.Pointers)
	}
	if n := strings.Count(strings.ToLower(pack.Text), "verificador distinto"); n != 1 {
		t.Fatalf("rule duplicated %d times in pack", n)
	}
	if pack.Bytes > pack.Budget {
		t.Fatalf("bytes=%d budget=%d", pack.Bytes, pack.Budget)
	}
}
