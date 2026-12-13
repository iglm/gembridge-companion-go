package retention

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
)

func mission(id string, status missionqueue.Status, updated string) *missionqueue.Mission {
	m := missionqueue.NewMission(id, "b1", "", "Title "+id, "objective")
	m.Status = status
	m.CreatedAt = "2026-01-01T00:00:00Z"
	m.UpdatedAt = updated
	return m
}

func TestPlanArchiveAgeAndCountProtectsNonCompleted(t *testing.T) {
	q := missionqueue.NewBatchQueue("q", "d")
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	for _, m := range []*missionqueue.Mission{
		mission("old-done", missionqueue.Terminada, "2026-01-02T00:00:00Z"),
		mission("recent-done", missionqueue.Terminada, "2026-12-12T00:00:00Z"),
		mission("old-blocked", missionqueue.Bloqueada, "2026-01-02T00:00:00Z"),
		mission("old-running", missionqueue.EnCurso, "2026-01-02T00:00:00Z"),
	} {
		if err := q.AddMission(m, false); err != nil {
			t.Fatal(err)
		}
	}
	plan := PlanArchive(q, Policy{ArchiveAfterDays: 90, MaxCompletedLive: 200}, now, "/tmp/a.json")
	if len(plan.Candidates) != 1 || plan.Candidates[0].MissionID != "old-done" {
		t.Fatalf("candidates=%+v", plan.Candidates)
	}
	if plan.ProtectedByRule != 2 || plan.CompletedKept != 1 {
		t.Fatalf("plan=%+v", plan)
	}
	// Count rule: keep only 1 completed live, oldest excess goes.
	plan = PlanArchive(q, Policy{ArchiveAfterDays: 0, MaxCompletedLive: 1}, now, "/tmp/a.json")
	if len(plan.Candidates) != 1 || plan.Candidates[0].MissionID != "old-done" {
		t.Fatalf("count candidates=%+v", plan.Candidates)
	}
}

func TestApplyArchiveVerifiesAndRemovesOnlyCompleted(t *testing.T) {
	dir := t.TempDir()
	q := missionqueue.NewBatchQueue("q", "d")
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	_ = q.AddMission(mission("old-done", missionqueue.Terminada, "2026-01-02T00:00:00Z"), false)
	_ = q.AddMission(mission("blocked", missionqueue.Bloqueada, "2026-01-02T00:00:00Z"), false)
	archive := filepath.Join(dir, "archive.json")
	index := filepath.Join(dir, "index.jsonl")
	plan := PlanArchive(q, DefaultPolicy(), now, archive)
	res, err := ApplyArchive(q, plan, archive, index)
	if err != nil {
		t.Fatal(err)
	}
	if res.RemovedLive != 1 || res.ArchiveSHA256 == "" {
		t.Fatalf("res=%+v", res)
	}
	if _, err := q.FindMission("old-done"); err == nil {
		t.Fatal("archived mission still live")
	}
	if _, err := q.FindMission("blocked"); err != nil {
		t.Fatal("blocked mission lost")
	}
	if _, err := os.Stat(index); err != nil {
		t.Fatal(err)
	}
	// Refuses to overwrite an existing archive.
	plan2 := PlanArchive(q, Policy{ArchiveAfterDays: 1}, now, archive)
	_ = plan2
	q2 := missionqueue.NewBatchQueue("q", "d")
	_ = q2.AddMission(mission("x", missionqueue.Terminada, "2026-01-02T00:00:00Z"), false)
	if _, err := ApplyArchive(q2, PlanArchive(q2, DefaultPolicy(), now, archive), archive, index); err == nil {
		t.Fatal("expected overwrite refusal")
	}
}

func writeFile(t *testing.T, path, content string, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func TestCleanupDryRunDuplicatesAndSupersededReportOnly(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	writeFile(t, filepath.Join(dir, "app-1.0.apk"), "same-bytes", now.AddDate(0, 0, -10))
	writeFile(t, filepath.Join(dir, "copy", "app-1.0.apk"), "same-bytes", now.AddDate(0, 0, -1))
	writeFile(t, filepath.Join(dir, "app-2.0.apk"), "newer-different", now)
	writeFile(t, filepath.Join(dir, "unique.zip"), "unique", now)
	arts, err := Inventory([]string{dir}, now)
	if err != nil {
		t.Fatal(err)
	}
	plan := PlanCleanup([]string{dir}, arts, nil)
	if len(plan.Candidates) != 1 || plan.Candidates[0].Reason != "duplicate_exact" {
		t.Fatalf("candidates=%+v", plan.Candidates)
	}
	if plan.ReclaimableBytes != int64(len("same-bytes")) {
		t.Fatalf("reclaimable=%d", plan.ReclaimableBytes)
	}
	if len(plan.Superseded) != 1 {
		t.Fatalf("superseded=%+v", plan.Superseded)
	}
	// Dry-run deletes nothing.
	res, err := ApplyCleanup(plan, filepath.Join(dir, "manifest.jsonl"), true)
	if err != nil || len(res.Deleted) != 0 {
		t.Fatalf("dry res=%+v err=%v", res, err)
	}
	if _, err := os.Stat(plan.Candidates[0].Path); err != nil {
		t.Fatal("dry-run deleted a file")
	}
	// Apply deletes only the duplicate, keeps newest + unique + superseded.
	res, err = ApplyCleanup(plan, filepath.Join(dir, "manifest.jsonl"), false)
	if err != nil || len(res.Deleted) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	for _, keep := range []string{"copy/app-1.0.apk", "app-2.0.apk", "unique.zip", "manifest.jsonl"} {
		if _, err := os.Stat(filepath.Join(dir, keep)); err != nil {
			t.Fatalf("kept file missing %s: %v", keep, err)
		}
	}
}

func TestCleanupArchivedHashAndHashChangeGuard(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	writeFile(t, filepath.Join(dir, "old.msix"), "archived-bytes", now.AddDate(0, 0, -30))
	arts, err := Inventory([]string{dir}, now)
	if err != nil {
		t.Fatal(err)
	}
	// Without archive proof: no candidate (unique copy protected).
	if plan := PlanCleanup([]string{dir}, arts, nil); len(plan.Candidates) != 0 {
		t.Fatalf("unique copy marked: %+v", plan.Candidates)
	}
	plan := PlanCleanup([]string{dir}, arts, map[string]bool{arts[0].SHA256: true})
	if len(plan.Candidates) != 1 || plan.Candidates[0].Reason != "archived_copy_verified" {
		t.Fatalf("candidates=%+v", plan.Candidates)
	}
	// File changes after inventory: deletion must be skipped.
	writeFile(t, filepath.Join(dir, "old.msix"), "tampered", now)
	res, err := ApplyCleanup(plan, filepath.Join(dir, "m.jsonl"), false)
	if err != nil || len(res.Deleted) != 0 || len(res.Skipped) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
