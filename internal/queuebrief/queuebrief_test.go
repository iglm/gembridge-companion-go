package queuebrief

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func fixture() []Mission {
	now := time.Date(2026, 12, 13, 13, 20, 0, 0, time.UTC)
	var ms []Mission
	for i := 0; i < 10; i++ { // the Gemini case: more ready than shown
		ms = append(ms, Mission{ID: fmt.Sprintf("M-ready-%d", i), Status: "lista",
			Owner: "w-claude6", Title: "ready mission",
			CreatedAt: now.Add(-time.Duration(10-i) * time.Hour).Format(time.RFC3339)})
	}
	ms = append(ms,
		Mission{ID: "M-blocked", Status: "bloqueada", Owner: "w-claude8",
			BlockerReason: "B-LEASE tras 3 reanuncios", UnblockedBy: "Lucas",
			CreatedAt: now.Add(-48 * time.Hour).Format(time.RFC3339)},
		Mission{ID: "M-stale", Status: "en-curso", Owner: "w-claude6",
			LeaseExpiresAt: now.Add(-time.Hour).Format(time.RFC3339),
			CreatedAt:      now.Add(-72 * time.Hour).Format(time.RFC3339)},
		Mission{ID: "M-verify", Status: "en-verificacion", Owner: "producer", Verifier: "w-claude9",
			CreatedAt: now.Add(-24 * time.Hour).Format(time.RFC3339),
			UpdatedAt: now.Add(-24 * time.Hour).Format(time.RFC3339)},
		Mission{ID: "M-done", Status: "terminada", Owner: "w-claude7",
			UpdatedAt: now.Format(time.RFC3339)},
	)
	return ms
}

func TestBriefExactCountsDeclaredOmissionOneDecision(t *testing.T) {
	now := time.Date(2026, 12, 13, 13, 20, 0, 0, time.UTC)
	b := Build(fixture(), Options{Now: now, MaxPerStatus: 8})
	if b.Total != 14 || b.Counts["lista"] != 10 || b.Counts["bloqueada"] != 1 {
		t.Fatalf("counts=%v total=%d", b.Counts, b.Total)
	}
	var ready Section
	for _, s := range b.Sections {
		if s.Status == "lista" {
			ready = s
		}
	}
	if ready.Shown != 8 || ready.Omitted != 2 || !b.Truncated {
		t.Fatalf("ready=%+v truncated=%v", ready, b.Truncated)
	}
	if len(b.StaleLeases) != 1 || b.StaleLeases[0] != "M-stale" {
		t.Fatalf("stale=%v", b.StaleLeases)
	}
	// Stale lease outranks blocked and verification; the rest queue.
	if b.OneDecision == nil || b.OneDecision.Kind != "stale-lease" || b.QueuedDecisions != 2 {
		t.Fatalf("decision=%+v queued=%d", b.OneDecision, b.QueuedDecisions)
	}
	if !strings.Contains(b.Markdown, "y 2 más en lista") ||
		!strings.Contains(b.Markdown, "Decisión única: M-stale") {
		t.Fatalf("markdown:\n%s", b.Markdown)
	}
}

func TestBriefByteBudgetEnforced(t *testing.T) {
	now := time.Date(2026, 12, 13, 13, 20, 0, 0, time.UTC)
	var ms []Mission
	for i := 0; i < 84; i++ {
		ms = append(ms, Mission{ID: fmt.Sprintf("M-%03d", i), Status: "terminada",
			Owner: "w", Title: strings.Repeat("titulo largo ", 10),
			UpdatedAt: now.Format(time.RFC3339)})
	}
	b := Build(ms, Options{Now: now, MaxPerStatus: 50, MaxBytes: 3000})
	if b.Bytes > 3000 {
		t.Fatalf("bytes=%d > 3000", b.Bytes)
	}
	if b.Counts["terminada"] != 84 || b.Omitted == 0 {
		t.Fatalf("counts must stay exact: %v omitted=%d", b.Counts, b.Omitted)
	}
	if b.OneDecision != nil {
		t.Fatalf("no decision expected: %+v", b.OneDecision)
	}
}

func TestBriefEmptyQueue(t *testing.T) {
	b := Build(nil, Options{})
	if b.Total != 0 || b.OneDecision != nil || !strings.Contains(b.Markdown, "Sin decisión") {
		t.Fatalf("empty brief=%+v", b)
	}
}
