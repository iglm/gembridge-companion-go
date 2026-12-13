package contexttools

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func selectedPaths(sel map[string]any) []string {
	var paths []string
	for _, item := range selectionItems(sel["selected"]) {
		paths = append(paths, item["path"].(string))
	}
	return paths
}

func TestSelectorRanksRelevantAndSkipsSecrets(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "auth.py"), strings.Repeat("def login():\n    return 'auth token'\n", 5))
	writeFile(t, filepath.Join(root, "notes.md"), "unrelated shopping list\n")
	writeFile(t, filepath.Join(root, ".env"), "SECRET=x\n")
	writeFile(t, filepath.Join(root, "api_secret.txt"), "auth token\n")
	if err := os.WriteFile(filepath.Join(root, "blob.bin"), []byte{0, 1, 2}, 0o644); err != nil {
		t.Fatal(err)
	}
	sel := SelectContext(root, "auth token", 10_000, nil)
	paths := selectedPaths(sel)
	if len(paths) == 0 || paths[0] != "auth.py" {
		t.Fatalf("expected auth.py first, got %v", paths)
	}
	for _, p := range paths {
		if p == ".env" || p == "blob.bin" || p == "api_secret.txt" {
			t.Fatalf("secret/binary leaked into selection: %v", paths)
		}
	}
	md := RenderSelectionMarkdown(sel)
	if !strings.Contains(md, "`auth.py`") || !strings.Contains(md, "Query: `auth token`") {
		t.Fatalf("unexpected markdown:\n%s", md)
	}
}

func TestSelectorBudgetAndPinning(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "auth.py"), strings.Repeat("def login():\n    return 'auth token'\n", 5))
	writeFile(t, filepath.Join(root, "notes.md"), "unrelated shopping list\n")
	writeFile(t, filepath.Join(root, "big.py"), strings.Repeat("auth ", 5000))
	sel := SelectContext(root, "auth", 50, nil)
	if sel["total_tokens"].(int) > 50 {
		t.Fatalf("budget exceeded: %v", sel["total_tokens"])
	}
	pinned := SelectContext(root, "auth", 10_000, []string{"notes.md"})
	if paths := selectedPaths(pinned); len(paths) == 0 || paths[0] != "notes.md" {
		t.Fatalf("pinned file must come first, got %v", paths)
	}
	if EstimateTokens("x") < 1 || EstimateTokens("") != 1 {
		t.Fatal("estimate_tokens must be >= 1")
	}
}

func TestSelectorDoesNotFollowSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "leaked.py"), "auth token auth token\n")
	writeFile(t, filepath.Join(root, "ok.py"), "auth\n")
	if err := os.Symlink(filepath.Join(outside, "leaked.py"), filepath.Join(root, "link.py")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}
	sel := SelectContext(root, "auth token", 10_000, nil)
	for _, p := range selectedPaths(sel) {
		if strings.Contains(p, "link") || strings.Contains(p, "leaked") {
			t.Fatalf("symlink escape leaked: %v", selectedPaths(sel))
		}
	}
	if sel["candidates_seen"].(int) != 1 {
		t.Fatalf("expected 1 candidate, got %v", sel["candidates_seen"])
	}
}

func TestCheckpointDiffRollbackRoundtrip(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	ck, err := CreateCheckpoint(root, []string{"a.txt", "new.txt"}, "base")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "two\n")
	writeFile(t, filepath.Join(root, "new.txt"), "created later\n")
	diff, err := DiffCheckpoint(root, ck["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff, "-one") || !strings.Contains(diff, "+two") ||
		!strings.Contains(diff, "--- checkpoint/a.txt") {
		t.Fatalf("unexpected diff:\n%s", diff)
	}
	result, err := Rollback(root, ck["id"].(string), nil)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(data) != "one\n" {
		t.Fatalf("rollback did not restore a.txt: %q", data)
	}
	if _, err := os.Stat(filepath.Join(root, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("rollback must remove files created after the checkpoint")
	}
	if restored := result["restored"].([]string); len(restored) != 1 || restored[0] != "a.txt" {
		t.Fatalf("unexpected restored: %v", restored)
	}
	// Rollback itself is reversible via its safety checkpoint.
	if _, err := Rollback(root, result["safety_checkpoint"].(string), nil); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(data) != "two\n" {
		t.Fatalf("safety rollback did not restore two: %q", data)
	}
	// No differences after rolling back to the current state.
	ck2, err := CreateCheckpoint(root, []string{"a.txt"}, "")
	if err != nil {
		t.Fatal(err)
	}
	diff, err = DiffCheckpoint(root, ck2["id"].(string))
	if err != nil || diff != "(no differences)\n" {
		t.Fatalf("expected no differences, got %q err %v", diff, err)
	}
	if listed := ListCheckpoints(root); len(listed) < 3 {
		t.Fatalf("expected >=3 checkpoints listed, got %d", len(listed))
	}
}

func TestCheckpointConfinement(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "outside.txt"), "secret\n")
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")

	if _, err := CreateCheckpoint(root, []string{"../outside.txt"}, ""); err == nil {
		t.Fatal("path escape must be refused")
	}
	if _, err := CreateCheckpoint(root, []string{filepath.Join(outside, "outside.txt")}, ""); err == nil {
		t.Fatal("absolute path must be refused")
	}
	if err := os.Symlink(filepath.Join(outside, "outside.txt"), filepath.Join(root, "link.txt")); err == nil {
		if _, err := CreateCheckpoint(root, []string{"link.txt"}, ""); err == nil {
			t.Fatal("symlink escaping the root must be refused")
		}
	}
	if _, err := DiffCheckpoint(root, "nope"); err == nil {
		t.Fatal("unknown checkpoint must fail loud")
	}
	if _, err := DiffCheckpoint(root, "../escape"); err == nil {
		t.Fatal("traversal checkpoint id must be refused")
	}

	// A tampered manifest pointing outside must be refused on load.
	ck, err := CreateCheckpoint(root, []string{"a.txt"}, "tamper")
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(root, StoreDir, ck["id"].(string), "manifest.json")
	tampered := map[string]any{
		"id": ck["id"], "label": "tamper",
		"files": map[string]any{"../outside.txt": map[string]any{"exists": false}},
	}
	encoded, _ := json.Marshal(tampered)
	if err := os.WriteFile(manifestPath, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Rollback(root, ck["id"].(string), nil); err == nil {
		t.Fatal("tampered manifest path must be refused")
	}
	if data, _ := os.ReadFile(filepath.Join(outside, "outside.txt")); string(data) != "secret\n" {
		t.Fatal("outside file must be untouched")
	}
}

func TestResumeCards(t *testing.T) {
	root := t.TempDir()
	queue := map[string]any{"batches": map[string]any{"B1": []any{
		map[string]any{"mission_id": "M1", "title": "Ship it", "status": "en-curso"},
		map[string]any{"mission_id": "M2", "title": "Wait", "status": "bloqueada",
			"blocker": map[string]any{"reason": "needs review"}},
	}}}
	memory := map[string]any{"entries": []any{
		map[string]any{"kind": "decision", "summary": "Use SQLite later"}}}
	qJSON, _ := json.Marshal(queue)
	mJSON, _ := json.Marshal(memory)
	writeFile(t, filepath.Join(root, "q.json"), string(qJSON))
	writeFile(t, filepath.Join(root, "m.json"), string(mJSON))

	resume := BuildResumeCards(filepath.Join(root, "q.json"), filepath.Join(root, "m.json"), 5)
	if resume["active"].(int) != 1 || resume["blocked"].(int) != 1 {
		t.Fatalf("unexpected counts: %v", resume)
	}
	if !strings.Contains(OpeningBriefText(resume), "Use SQLite later") {
		t.Fatal("opening brief must carry the decision")
	}
	if !strings.Contains(RenderCardsHTML(resume), "resume-card") {
		t.Fatal("html must contain resume-card")
	}
	if !strings.Contains(RenderCardsMarkdown(resume), "## Blocked (1)") {
		t.Fatal("markdown must contain blocked card")
	}

	writeFile(t, filepath.Join(root, "bad.json"), "{nope")
	broken := BuildResumeCards(filepath.Join(root, "bad.json"), filepath.Join(root, "missing.json"), 5)
	if len(broken["warnings"].([]string)) != 2 || broken["active"].(int) != 0 {
		t.Fatalf("corrupt/missing must warn, not crash: %v", broken)
	}
}

func TestCSVProfileAndCompare(t *testing.T) {
	const csvText = "metric_a,metric_b,note\n5,50,hello\n7,,world\n"
	profile, err := ProfileCSV(csvText, 3)
	if err != nil {
		t.Fatal(err)
	}
	if profile["rows"].(int) != 2 {
		t.Fatalf("rows: %v", profile["rows"])
	}
	cols := profile["profile"].(map[string]any)
	if cols["metric_a"].(map[string]any)["mean"].(float64) != 6.0 {
		t.Fatalf("mean: %v", cols["metric_a"])
	}
	if cols["metric_b"].(map[string]any)["empty"].(int) != 1 {
		t.Fatalf("empty: %v", cols["metric_b"])
	}

	out, err := CompareCSVToRanges(csvText, map[string]map[string]any{
		"metric_a": {"min": 1, "max": 10, "source": "Example Manual 2026, table 2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	byCol := map[string]map[string]any{}
	for _, r := range out["results"].([]map[string]any) {
		byCol[r["column"].(string)] = r
	}
	if byCol["metric_a"]["status"] != "within" || byCol["metric_b"]["status"] != "unverified" {
		t.Fatalf("unexpected statuses: %v", byCol)
	}
	if byCol["metric_b"]["recommendation"] != nil {
		t.Fatal("unverified columns get no recommendation")
	}
	if _, err := CompareCSVToRanges(csvText, map[string]map[string]any{
		"metric_a": {"min": 1, "max": 10},
	}); err == nil {
		t.Fatal("range without source citation must be rejected")
	}
	if _, err := ProfileCSV("a,b\n1\n", 3); err == nil {
		t.Fatal("malformed CSV must fail loud")
	}
	if _, err := ProfileCSV("a,b\n", 3); err == nil {
		t.Fatal("header-only CSV must fail loud")
	}
}

func TestCLI(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	var stdout, stderr bytes.Buffer
	if code := Main([]string{"checkpoint", root, "a.txt", "--label", "base"}, &stdout, &stderr); code != 0 {
		t.Fatalf("checkpoint exit %d: %s", code, stderr.String())
	}
	var manifest map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "two\n")
	stdout.Reset()
	if code := Main([]string{"diff", root, manifest["id"].(string)}, &stdout, &stderr); code != 0 {
		t.Fatalf("diff exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "+two") {
		t.Fatalf("cli diff: %s", stdout.String())
	}
	stdout.Reset()
	if code := Main([]string{"resume"}, &stdout, &stderr); code != 0 ||
		!strings.Contains(stdout.String(), "Resuming session.") {
		t.Fatalf("resume exit %d out %q", code, stdout.String())
	}
	if code := Main([]string{"bogus"}, &stdout, &stderr); code != 2 {
		t.Fatalf("unknown command must exit 2, got %d", code)
	}
}

func TestUnifiedDiffMultiHunkMatchesDifflibShape(t *testing.T) {
	var oldLines, newLines []string
	for i := 0; i < 20; i++ {
		oldLines = append(oldLines, "line"+itoa(i)+"\n")
		newLines = append(newLines, "line"+itoa(i)+"\n")
	}
	newLines[2] = "changed\n"
	newLines[17] = "other\n"
	want := "--- checkpoint/a.txt\n+++ worktree/a.txt\n" +
		"@@ -1,6 +1,6 @@\n line0\n line1\n-line2\n+changed\n line3\n line4\n line5\n" +
		"@@ -15,6 +15,6 @@\n line14\n line15\n line16\n-line17\n+other\n line18\n line19\n"
	if got := unifiedDiff(oldLines, newLines, "checkpoint/a.txt", "worktree/a.txt"); got != want {
		t.Fatalf("diff mismatch:\n%s\nwant:\n%s", got, want)
	}
}
