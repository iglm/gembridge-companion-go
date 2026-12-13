package missionqueue

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLifecycleAndPersistence(t *testing.T) {
	q := NewBatchQueue("companion", "generic")
	m := NewMission("M-1", "b1", "manual", "T", "Objective")
	m.Status = Lista
	if err := q.AddMission(m, true); err != nil {
		t.Fatal(err)
	}
	if err := q.AddMission(m, true); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, err := q.Transition("b1", "M-1", Terminada, nil, nil); err == nil {
		t.Fatal("illegal transition accepted")
	}
	q.Transition("b1", "M-1", EnCurso, nil, nil)
	if _, err := q.Transition("b1", "M-1", EnVerificacion, nil, nil); err == nil {
		t.Fatal("verification without result accepted")
	}
	res := map[string]any{"diff": []any{"d"}, "tests": []any{"t"}, "risks": []any{"r"}, "next_step": "n"}
	if _, err := q.Transition("b1", "M-1", EnVerificacion, nil, res); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Transition("b1", "M-1", Terminada, nil, nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "queue.json")
	if err := q.SaveJSON(path); err != nil {
		t.Fatal(err)
	}
	q2, err := LoadJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if q2.Revision != 1 || q2.SchemaVersion != SchemaVersion {
		t.Fatalf("revision/schema %d/%d", q2.Revision, q2.SchemaVersion)
	}
	got, _ := q2.GetMission("b1", "M-1")
	if got.Status != Terminada || got.Result == nil {
		t.Fatalf("loaded %+v", got)
	}
	// Reopen keeps original intact.
	nm, err := q2.ReopenCompleted("b1", "M-1", "M-2", "follow up", "", nil, "", Lista)
	if err != nil || nm.ReopenedFrom == nil || *nm.ReopenedFrom != "M-1" {
		t.Fatalf("reopen %v %+v", err, nm)
	}
}

func TestBlockerLegacyAndTemplate(t *testing.T) {
	b, err := BlockerFromMap(map[string]any{}, false)
	if err != nil || b.Reason == "" || len(b.AdvancesWhileBlocked) == 0 {
		t.Fatalf("legacy blocker %+v %v", b, err)
	}
	if _, err := BlockerFromMap(map[string]any{}, true); err == nil {
		t.Fatal("strict blocker accepted empty")
	}
	tpl := Template{TemplateID: "x", Title: "Do {{thing}}", ObjectiveTemplate: "Goal {{thing}}",
		RequiredParams: []string{"thing"}, DefaultOwner: "producer"}
	m, err := tpl.Instantiate("M-9", "b", map[string]any{"thing": "audit"}, "", Lista, "")
	if err != nil || m.Title != "Do audit" {
		t.Fatalf("template %v %+v", err, m)
	}
	if _, err := RenderTemplateText("{{missing}}", map[string]any{}); err == nil {
		t.Fatal("missing param accepted")
	}
}

func TestLoadRejectsNewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	os.WriteFile(path, []byte(`{"schema_version":99,"queue_id":"q","domain":"d","batches":{}}`), 0o644)
	if _, err := LoadJSON(path); err == nil {
		t.Fatal("newer schema accepted")
	}
}

func TestSaveBackupAndCorruptRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "queue.json")
	q := NewBatchQueue("companion", "generic")
	m := NewMission("M-1", "b1", "manual", "T", "Objective")
	m.Status = Lista
	if err := q.AddMission(m, true); err != nil {
		t.Fatal(err)
	}
	if err := q.SaveJSON(path); err != nil {
		t.Fatal(err)
	}
	rev1 := q.Revision
	if err := q.SaveJSON(path); err != nil {
		t.Fatal(err)
	}
	if q.Revision != rev1+1 {
		t.Fatalf("revision %d want %d", q.Revision, rev1+1)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	// Torn/corrupt main file recovers from the previous good save.
	if err := os.WriteFile(path, []byte("{corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadJSON(path)
	if err != nil {
		t.Fatalf("recovery failed: %v", err)
	}
	if _, err := got.GetMission("b1", "M-1"); err != nil {
		t.Fatalf("recovered queue lost mission: %v", err)
	}
}

func TestFileLockStaleRecovery(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, ".queue.json.lock")
	if err := os.WriteFile(lock, []byte("pid=999999 orphan"), 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * staleLockAfter)
	if err := os.Chtimes(lock, past, past); err != nil {
		t.Fatal(err)
	}
	unlock, err := FileLock(lock, 2*time.Second)
	if err != nil {
		t.Fatalf("stale lock not reclaimed: %v", err)
	}
	unlock()
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Fatalf("lock not removed on unlock: %v", err)
	}
}

func TestHistoryBoundedWithDeclaredDrop(t *testing.T) {
	m := NewMission("M-1", "b1", "manual", "T", "Objective")
	m.RecordEvent("created", "start")
	for i := 0; i < 250; i++ {
		m.RecordEvent("note", "churn")
	}
	if len(m.History) != MaxHistoryEvents {
		t.Fatalf("history=%d want %d", len(m.History), MaxHistoryEvents)
	}
	if m.History[0]["event"] != "created" {
		t.Fatalf("creation event lost: %v", m.History[0])
	}
	if m.HistoryDropped != 151 {
		t.Fatalf("dropped=%d want 151", m.HistoryDropped)
	}
}
