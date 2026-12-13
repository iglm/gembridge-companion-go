package missionqueue

import (
	"os"
	"path/filepath"
	"testing"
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
