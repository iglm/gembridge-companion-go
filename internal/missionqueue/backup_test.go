package missionqueue

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeBackup(t *testing.T, dir, name string, mtime time.Time) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("queue-"+name), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(dir, name), mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func TestPlanQueueBackupsPolicy(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	// 30 snapshots today (keep newest 20), one 5 days ago (daily),
	// one 30 days ago (weekly), one 200 days ago (archive).
	for i := 0; i < 30; i++ {
		writeBackup(t, dir, fmt.Sprintf("queue.json.bak-watchdog-%02d", i), now.Add(-time.Duration(i)*time.Minute))
	}
	writeBackup(t, dir, "queue.json.bak-daily", now.AddDate(0, 0, -5))
	writeBackup(t, dir, "queue.json.bak-weekly", now.AddDate(0, 0, -30))
	writeBackup(t, dir, "queue.json.bak-ancient", now.AddDate(0, 0, -200))
	// Never candidates: live file and single recovery copy.
	writeBackup(t, dir, "queue.json", now.AddDate(0, 0, -300))
	writeBackup(t, dir, "queue.json.bak", now.AddDate(0, 0, -300))

	plan, err := PlanQueueBackups(dir, "queue.json", DefaultBackupPolicy(), now)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Total != 33 {
		t.Fatalf("total=%d want 33", plan.Total)
	}
	kept := map[string]bool{}
	for _, f := range plan.Keep {
		kept[f.Name] = true
	}
	if !kept["queue.json.bak-daily"] || !kept["queue.json.bak-weekly"] {
		t.Fatalf("daily/weekly snapshots must be kept: %+v", plan.Keep)
	}
	if kept["queue.json.bak-ancient"] {
		t.Fatal("ancient snapshot must be archived")
	}
	// 20 recent + daily + weekly kept; 10 of today's + ancient archived.
	if len(plan.Keep) != 22 || len(plan.Archive) != 11 {
		t.Fatalf("keep=%d archive=%d want 22/11", len(plan.Keep), len(plan.Archive))
	}
}

func TestApplyQueueBackupRotationVerifiesAndRemoves(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	for i := 0; i < 25; i++ {
		writeBackup(t, dir, fmt.Sprintf("queue.json.bak-%02d", i), now.Add(-time.Duration(i)*time.Hour))
	}
	writeBackup(t, dir, "queue.json", now)
	plan, err := PlanQueueBackups(dir, "queue.json", BackupPolicy{KeepRecent: 20}, now)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ApplyQueueBackupRotation(dir, "queue.json", plan, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Archived != 5 || res.Kept != 20 || res.ArchiveSHA == "" {
		t.Fatalf("result=%+v", res)
	}
	if _, err := os.Stat(res.ArchivePath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(res.ManifestPath); err != nil {
		t.Fatal(err)
	}
	left, err := listQueueBackups(dir, "queue.json")
	if err != nil || len(left) != 20 {
		t.Fatalf("left=%d err=%v", len(left), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "queue.json")); err != nil {
		t.Fatal("live queue must survive rotation")
	}
	// Second run: nothing due, no new archive.
	plan2, err := PlanQueueBackups(dir, "queue.json", BackupPolicy{KeepRecent: 20}, now)
	if err != nil {
		t.Fatal(err)
	}
	res2, err := ApplyQueueBackupRotation(dir, "queue.json", plan2, now.Add(time.Hour))
	if err != nil || res2.Archived != 0 {
		t.Fatalf("second run res=%+v err=%v", res2, err)
	}
}

func TestBackupPolicyEnvOverride(t *testing.T) {
	t.Setenv("GEMBRIDGE_BACKUP_KEEP_RECENT", "5")
	t.Setenv("GEMBRIDGE_BACKUP_DAILY_DAYS", "0")
	t.Setenv("GEMBRIDGE_BACKUP_WEEKLY_WEEKS", "bad")
	p := BackupPolicyFromEnv()
	if p.KeepRecent != 5 || p.DailyDays != 0 || p.WeeklyWeeks != 8 {
		t.Fatalf("policy=%+v", p)
	}
}
