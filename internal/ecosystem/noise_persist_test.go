package ecosystem

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNoiseFilterPersistsAcrossRestart(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "noise.json")
	f := NewNoiseFilter(4*time.Hour, -1, -1)
	a := Alert{Key: "worker:idle:w1", Hash: HashState("idle"), Message: "idle"}
	if !f.ShouldSend(a, now) {
		t.Fatal("first alert suppressed")
	}
	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}
	// Simulated restart: same fact, same hash -> still silence.
	g, err := LoadNoiseFilter(path, 4*time.Hour, -1, -1)
	if err != nil {
		t.Fatal(err)
	}
	if g.ShouldSend(a, now.Add(24*time.Hour)) {
		t.Fatal("unchanged alert re-announced after restart")
	}
	// Changed hash after window -> announced again.
	b := Alert{Key: a.Key, Hash: HashState("idle", "mission-2")}
	if !g.ShouldSend(b, now.Add(24*time.Hour)) {
		t.Fatal("changed alert suppressed after window")
	}
	// Missing file = fresh filter; corrupt file = error, not reset.
	if _, err := LoadNoiseFilter(filepath.Join(t.TempDir(), "nope.json"), time.Hour, -1, -1); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(bad, []byte("{corrupt"), 0o600)
	if _, err := LoadNoiseFilter(bad, time.Hour, -1, -1); err == nil {
		t.Fatal("corrupt state silently reset")
	}
}
