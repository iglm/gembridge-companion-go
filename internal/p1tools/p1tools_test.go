package p1tools

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Constants computed from gembridge_companion.p1_tools: hashes, token
// estimates and scores must match Python.
func TestEtagAndLineHashesParity(t *testing.T) {
	text := "uno\ndos\ntres\n"
	if got := EtagOf(text); got != "319bb1be368521f32a028d3827e65b9b" {
		t.Fatalf("etag = %v", got)
	}
	want := []string{"bf0ec3694e122e06", "c1299854f2b20963", "3d5f1d095f03cbea"}
	if got := LineHashes(text); !reflect.DeepEqual(got, want) {
		t.Fatalf("line hashes = %v, want %v", got, want)
	}
}

func TestDeltaReadUnchanged(t *testing.T) {
	text := "uno\ndos\ntres\n"
	out := DeltaRead(text, "a.md", EtagOf(text), nil, 200)
	if out["unchanged"] != true || out["saved_chars"] != len(text) ||
		out["tokens_est"] != 50 || out["lines_total"] != 3 || out["bytes"] != 13 {
		t.Fatalf("unchanged: %v", out)
	}
	if _, hasContent := out["content"]; hasContent {
		t.Fatalf("unchanged must not carry content: %v", out)
	}
}

func TestDeltaReadChangedLinesOnly(t *testing.T) {
	first := DeltaRead("uno\ndos\ntres\n", "a.md", "", nil, 200)
	out := DeltaRead("uno\nDOS\ntres\ncuatro\n", "a.md", "",
		first["line_hashes"].([]string), 200)
	changed := out["changed_lines"].([]map[string]any)
	if len(changed) != 2 || changed[0]["line"] != 2 || changed[1]["line"] != 4 {
		t.Fatalf("changed: %v", changed)
	}
	if out["saved_chars"].(int) <= 0 || out["changed_count"] != 2 ||
		out["removed_lines"] != 0 || out["truncated"] != false {
		t.Fatalf("delta: %v", out)
	}
	// Cap truncates and reports it.
	capped := DeltaRead("uno\nDOS\ntres\ncuatro\n", "a.md", "",
		first["line_hashes"].([]string), 1)
	if capped["truncated"] != true ||
		len(capped["changed_lines"].([]map[string]any)) != 1 {
		t.Fatalf("capped: %v", capped)
	}
	// Removed lines are counted.
	shorter := DeltaRead("uno\n", "a.md", "", first["line_hashes"].([]string), 200)
	if shorter["removed_lines"] != 2 {
		t.Fatalf("removed: %v", shorter)
	}
}

func TestDeltaReadMalformedEtagFailsSafe(t *testing.T) {
	text := "uno\ndos\ntres\n"
	out := DeltaRead(text, "a.md", "not-an-etag", nil, 200)
	if out["unchanged"] != false || out["content"] != text {
		t.Fatalf("malformed etag: %v", out)
	}
	// Well-formed but different etag also returns full content.
	out = DeltaRead(text, "a.md", strings.Repeat("0", 32), nil, 200)
	if out["unchanged"] != false || out["content"] != text {
		t.Fatalf("stale etag: %v", out)
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func item(key, text string, extra map[string]any) map[string]any {
	out := map[string]any{
		"key": key, "sha256": sha256Hex(text), "line_hashes": LineHashes(text),
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func TestVerifyIncrementalReuseRecordDelta(t *testing.T) {
	r1, err := VerifyIncremental([]map[string]any{
		item("a", "x\ny\n", nil), item("b", "p\n", nil),
	}, nil)
	if err != nil || r1["pending"] != 2 {
		t.Fatalf("r1: %v %v", r1, err)
	}
	r2, err := VerifyIncremental([]map[string]any{
		item("a", "x\ny\n", map[string]any{"verdict": "ok"}),
		item("b", "p\n", map[string]any{"verdict": "ok"}),
	}, r1["ledger"].(map[string]any))
	if err != nil || r2["recorded"] != 2 {
		t.Fatalf("r2: %v %v", r2, err)
	}
	r3, err := VerifyIncremental([]map[string]any{
		item("a", "x\ny\n", nil), item("b", "p\nq\n", nil),
	}, r2["ledger"].(map[string]any))
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]map[string]any{}
	for _, r := range r3["results"].([]map[string]any) {
		byKey[r["key"].(string)] = r
	}
	if byKey["a"]["status"] != "reused" || byKey["a"]["needs_model"] != false ||
		byKey["a"]["verdict"] != "ok" {
		t.Fatalf("reused: %v", byKey["a"])
	}
	if byKey["b"]["status"] != "changed" ||
		!reflect.DeepEqual(byKey["b"]["changed_lines"], []int{2}) ||
		byKey["b"]["previous_verdict"] != "ok" {
		t.Fatalf("changed: %v", byKey["b"])
	}
	if r3["needs_model_count"] != 1 || r3["reused"] != 1 {
		t.Fatalf("r3 counts: %v", r3)
	}
	// Input ledger is not mutated.
	if len(r1["ledger"].(map[string]any)) != 0 {
		t.Fatalf("input ledger mutated: %v", r1["ledger"])
	}
}

func TestVerifyIncrementalInvalidFailsClosed(t *testing.T) {
	if _, err := VerifyIncremental(nil, nil); err == nil {
		t.Fatal("empty items accepted")
	}
	if _, err := VerifyIncremental([]map[string]any{{"sha256": sha256Hex("x")}}, nil); err == nil {
		t.Fatal("keyless item accepted")
	}
	if _, err := VerifyIncremental([]map[string]any{
		{"key": "a", "sha256": "xyz"},
	}, nil); err == nil {
		t.Fatal("bad sha256 accepted")
	}
}

func TestDisposableContextParity(t *testing.T) {
	base := map[string]any{
		"phase": "production",
		"tool_profile": map[string]any{"tools": []any{
			map[string]any{"name": "t1"}, map[string]any{"name": "t2"},
		}},
	}
	a, err := DisposableContext(merge(base, map[string]any{"mission_id": "M1", "title": "A"}))
	if err != nil {
		t.Fatal(err)
	}
	b, err := DisposableContext(merge(base, map[string]any{"mission_id": "M2", "title": "B"}))
	if err != nil {
		t.Fatal(err)
	}
	if a["cache_key"] != "f0c4e40931601f0f4454ac711c2e6b4f" {
		t.Fatalf("cache_key = %v", a["cache_key"])
	}
	if a["cache_key"] != b["cache_key"] ||
		!reflect.DeepEqual(a["stable_prefix"], b["stable_prefix"]) ||
		reflect.DeepEqual(a["volatile_suffix"], b["volatile_suffix"]) {
		t.Fatalf("stable/volatile split: %v vs %v", a, b)
	}
	if a["stable_tokens_est"] != 110 || a["volatile_tokens_est"] != 78 {
		t.Fatalf("token estimates: %v", a)
	}
	if _, err := DisposableContext(map[string]any{
		"tool_profile": map[string]any{"tools": []any{map[string]any{}}},
	}); err == nil {
		t.Fatal("tool without name accepted")
	}
}

func TestRetrievalIndexParity(t *testing.T) {
	docs := []map[string]any{
		{"path": "cafe.md", "text": "La roya del cafeto se maneja con monitoreo.\n\n" +
			"El embolse del plátano protege el racimo.\n"},
		{"path": "suelo.md", "text": "La cal corrige acidez tras análisis de suelo.\n"},
	}
	index, err := BuildIndex(docs)
	if err != nil {
		t.Fatal(err)
	}
	if index["chunk_count"] != 3 || index["version"] != 1 {
		t.Fatalf("index: %v", index)
	}
	sources := index["sources"].(map[string]any)
	if sources["cafe.md"] != "3d6c069530c34d906d403fedd0baa97e0519057a9c5994833da34a3399e9db0b" {
		t.Fatalf("source hash: %v", sources)
	}
	chunks := index["chunks"].([]map[string]any)
	if chunks[1]["line"] != 3 || chunks[1]["sha256"] != "0730a42cc4b7fd9e" {
		t.Fatalf("chunk: %v", chunks[1])
	}
	// Accent folding: plátano/análisis index as platano/analisis.
	df := index["df"].(map[string]any)
	if df["platano"] != 1 || df["analisis"] != 1 || df["roya"] != 1 {
		t.Fatalf("df: %v", df)
	}
	out, err := QueryIndex(index, "roya cafeto monitoreo", 3)
	if err != nil {
		t.Fatal(err)
	}
	results := out["results"].([]map[string]any)
	if len(results) != 1 || results[0]["path"] != "cafe.md" ||
		results[0]["score"] != 2.749 || out["tokens_est"] != 34 ||
		out["chunks_searched"] != 3 {
		t.Fatalf("query: %v", out)
	}
	if !strings.Contains(results[0]["text"].(string), "roya") {
		t.Fatalf("cited text: %v", results[0])
	}
	if _, err := QueryIndex(map[string]any{}, "roya", 3); err == nil {
		t.Fatal("empty index accepted")
	}
	if _, err := QueryIndex(index, "de la el", 3); err == nil {
		t.Fatal("stop-word-only query accepted")
	}
	if _, err := BuildIndex([]map[string]any{{"path": "x.md"}}); err == nil {
		t.Fatal("document without text accepted")
	}
}

func TestChunkParagraphs(t *testing.T) {
	chunks := ChunkParagraphs("a.md", "uno\ndos\n\ntres\n", 1200)
	if len(chunks) != 2 || chunks[0]["line"] != 1 || chunks[0]["text"] != "uno\ndos" ||
		chunks[1]["line"] != 4 || chunks[1]["text"] != "tres" {
		t.Fatalf("chunks: %v", chunks)
	}
	// maxChars forces a cut mid-paragraph.
	cut := ChunkParagraphs("a.md", "aaaa\nbbbb\ncccc\n", 6)
	if len(cut) != 2 || cut[0]["text"] != "aaaa\nbbbb" || cut[1]["line"] != 3 {
		t.Fatalf("cut chunks: %v", cut)
	}
}

func TestRoutePhase(t *testing.T) {
	cases := []struct {
		kind      string
		sensitive bool
		failures  int
		tier      string
	}{
		{"extract", false, 0, "deterministic-or-cheapest"},
		{"extract", true, 0, "expensive-or-human"},
		{"synthesize", false, 2, "expensive"},
		{"judge", false, 0, "expensive"},
		{"judge", false, 5, "expensive"}, // already expensive: no escalation flag change of tier
		{"delegate-poll", false, 0, "deterministic"},
	}
	for _, c := range cases {
		out, err := RoutePhase(c.kind, "", c.sensitive, c.failures)
		if err != nil || out["tier"] != c.tier || out["phase"] != nil {
			t.Fatalf("route %+v: %v %v", c, out, err)
		}
	}
	out, err := RoutePhase(" Extract ", "production", false, 0)
	if err != nil || out["task_kind"] != "extract" || out["phase"] != "production" ||
		out["escalated"] != false {
		t.Fatalf("normalised route: %v %v", out, err)
	}
	if _, err := RoutePhase("unknown-kind", "", false, 0); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func TestQuotaCalendarParity(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	out, err := QuotaCalendar([]map[string]any{
		{"name": "later", "remaining_tokens": 1000,
			"expires_at": "2027-01-10T12:00:00+00:00", "reserve_percent": 20},
		{"name": "soon", "remaining_tokens": 500,
			"expires_at": "2026-12-12T12:00:00+00:00"},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if out["spend_first"] != "soon" || out["total_usable_tokens"] != 1300 ||
		out["total_reserve_tokens"] != 200 {
		t.Fatalf("calendar: %v", out)
	}
	pools := out["pools"].([]map[string]any)
	if pools[0]["name"] != "soon" || pools[0]["hours_to_expiry"] != 24.0 ||
		pools[1]["reserve_tokens"] != 200 || pools[1]["usable_tokens"] != 800 ||
		pools[1]["hours_to_expiry"] != 720.0 {
		t.Fatalf("pools: %v", pools)
	}
}

func TestQuotaCalendarExpiredAndUndated(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	out, err := QuotaCalendar([]map[string]any{
		{"name": "undated", "remaining_tokens": 100},
		{"name": "expired", "remaining_tokens": 100,
			"expires_at": "2026-12-01T12:00:00+00:00"},
		{"name": "dated", "remaining_tokens": 100,
			"expires_at": "2026-12-20T12:00:00+00:00", "reserve_percent": 95},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	pools := out["pools"].([]map[string]any)
	// Dated first, undated next, expired last with usable forced to 0.
	if pools[0]["name"] != "dated" || pools[1]["name"] != "undated" ||
		pools[2]["name"] != "expired" || pools[2]["usable_tokens"] != 0 ||
		pools[2]["expired"] != true {
		t.Fatalf("order: %v", pools)
	}
	// Reserve percent clamps to 90.
	if pools[0]["reserve_tokens"] != 90 || pools[0]["usable_tokens"] != 10 {
		t.Fatalf("reserve clamp: %v", pools[0])
	}
	if out["spend_first"] != "dated" {
		t.Fatalf("spend_first: %v", out)
	}
	if _, err := QuotaCalendar(nil, now); err == nil {
		t.Fatal("empty pools accepted")
	}
	if _, err := QuotaCalendar([]map[string]any{
		{"name": "x", "remaining_tokens": 1, "expires_at": "garbage"},
	}, now); err == nil {
		t.Fatal("bad expires_at accepted")
	}
	if _, err := QuotaCalendar([]map[string]any{
		{"remaining_tokens": 1},
	}, now); err == nil {
		t.Fatal("nameless pool accepted")
	}
}

func TestTerseDescription(t *testing.T) {
	if got := TerseDescription(
		"Primera frase corta. Segunda frase que no debe salir.", 90); got != "Primera frase corta." {
		t.Fatalf("terse = %q", got)
	}
	long := TerseDescription(strings.Repeat("x ", 60), 90)
	if len([]rune(long)) > 90 || !strings.HasSuffix(long, "…") {
		t.Fatalf("capped terse = %q (%d runes)", long, len([]rune(long)))
	}
	if got := TerseDescription("  espacios   múltiples\n aquí.  ", 90); got != "espacios múltiples aquí." {
		t.Fatalf("whitespace terse = %q", got)
	}
	if got := TerseDescription("", 90); got != "" {
		t.Fatalf("empty terse = %q", got)
	}
}
