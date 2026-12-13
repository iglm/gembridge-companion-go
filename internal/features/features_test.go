package features

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeBytes(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAttachmentEntryTextAndPNG(t *testing.T) {
	dir := t.TempDir()
	md := writeBytes(t, dir, "nota.md", []byte("hola mundo\n"))
	entry, err := AttachmentEntry(md, "nota.md", "", "M-1")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("hola mundo\n"))
	if entry["media_type"] != "text" || entry["preview_status"] != "pending" ||
		entry["sha256"] != hex.EncodeToString(sum[:]) ||
		entry["mission_id"] != "M-1" {
		t.Fatalf("entry: %v", entry)
	}
	png := writeBytes(t, dir, "foto.png",
		append([]byte("\x89PNG\r\n\x1a\n"), 1, 2, 3))
	entry, err = AttachmentEntry(png, "foto.png", "confirmed", "")
	if err != nil || entry["media_type"] != "png" || entry["mission_id"] != nil {
		t.Fatalf("png entry: %v %v", entry, err)
	}
}

func TestAttachmentEntryFailClosed(t *testing.T) {
	dir := t.TempDir()
	secret := writeBytes(t, dir, ".env", []byte("X=1\n"))
	if _, err := AttachmentEntry(secret, ".env", "pending", ""); err == nil {
		t.Fatal("secret-looking name must be rejected")
	}
	empty := writeBytes(t, dir, "vacio.md", nil)
	if _, err := AttachmentEntry(empty, "vacio.md", "pending", ""); err == nil {
		t.Fatal("empty attachment must be rejected")
	}
	binary := writeBytes(t, dir, "raro.bin", []byte{0, 1, 2, 3})
	if _, err := AttachmentEntry(binary, "raro.bin", "pending", ""); err == nil {
		t.Fatal("unknown magic must be rejected")
	}
	real := writeBytes(t, dir, "real.md", []byte("x\n"))
	link := filepath.Join(dir, "enlace.md")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := AttachmentEntry(link, "enlace.md", "pending", ""); err == nil {
		t.Fatal("symlink attachment must be rejected")
	}
	if _, err := AttachmentEntry(real, "real.md", "inventado", ""); err == nil {
		t.Fatal("invalid preview_status must be rejected")
	}
}

func TestDetectMediaType(t *testing.T) {
	cases := []struct {
		path string
		head []byte
		want string
		ok   bool
	}{
		{"a.jpg", []byte("\xff\xd8\xff\xe0"), "jpeg", true},
		{"a.gif", []byte("GIF89a"), "gif", true},
		{"a.pdf", []byte("%PDF-1.7"), "pdf", true},
		{"a.webp", []byte("RIFF\x00\x00\x00\x00WEBP"), "webp", true},
		{"a.csv", []byte("a,b\n"), "text", true},
		{"a.csv", []byte{0xff, 0xfe}, "", false},
		{"a.bin", []byte("hola"), "", false},
	}
	for _, c := range cases {
		got, ok := DetectMediaType(c.path, c.head)
		if got != c.want || ok != c.ok {
			t.Fatalf("%s: got %q,%v want %q,%v", c.path, got, ok, c.want, c.ok)
		}
	}
}

func TestNormalizeFindings(t *testing.T) {
	out, err := NormalizeFindings([]any{
		map[string]any{"severity": "BLOCKER", "location": " a.md:3 ",
			"expected": "fuente", "found": "sin fuente", "correction": "citar"},
		map[string]any{"location": "b.md", "expected": "x", "found": "y",
			"correction": "z"},
	}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if out[0]["id"] != "R2-F1" || out[0]["severity"] != "blocker" ||
		out[0]["location"] != "a.md:3" || out[0]["status"] != "open" ||
		out[1]["severity"] != "major" {
		t.Fatalf("findings: %v", out)
	}
	if _, err := NormalizeFindings([]any{}, 1); err == nil {
		t.Fatal("empty findings must fail")
	}
	if _, err := NormalizeFindings([]any{map[string]any{
		"severity": "grave", "location": "a", "expected": "b",
		"found": "c", "correction": "d"}}, 1); err == nil {
		t.Fatal("unknown severity must fail")
	}
	if _, err := NormalizeFindings([]any{map[string]any{
		"location": "a", "expected": "b", "found": "c"}}, 1); err == nil {
		t.Fatal("missing correction must fail")
	}
}

func TestNormalizeCriteriaAndDependencies(t *testing.T) {
	criteria, err := NormalizeCriteria([]any{
		"revisar a mano",
		map[string]any{"type": "claims_unverified_max", "max": float64(2),
			"description": "máximo 2 sin verificar"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if criteria[0]["type"] != "manual" || criteria[0]["id"] != "C1" ||
		criteria[1]["max"] != float64(2) {
		t.Fatalf("criteria: %v", criteria)
	}
	if empty, err := NormalizeCriteria(nil); err != nil || len(empty) != 0 {
		t.Fatalf("nil criteria: %v %v", empty, err)
	}
	if _, err := NormalizeCriteria([]any{
		map[string]any{"type": "inventado"}}); err == nil {
		t.Fatal("unknown criterion type must fail")
	}
	deps, err := NormalizeDependencies([]any{
		"M-1", map[string]any{"mission_id": "M-2", "batch_id": "otra"},
	}, "base")
	if err != nil {
		t.Fatal(err)
	}
	if deps[0]["batch_id"] != "base" || deps[1]["batch_id"] != "otra" {
		t.Fatalf("deps: %v", deps)
	}
	if _, err := NormalizeDependencies([]any{
		map[string]any{"batch_id": "x"}}, "base"); err == nil {
		t.Fatal("dependency without mission_id must fail")
	}
}

func TestAgeSeconds(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	age, ok := AgeSeconds("2026-12-13T11:00:00Z", &now)
	if !ok || age != 3600 {
		t.Fatalf("age: %v %v", age, ok)
	}
	age, ok = AgeSeconds("2026-12-13 11:30:00", &now) // naive = UTC
	if !ok || age != 1800 {
		t.Fatalf("naive age: %v %v", age, ok)
	}
	age, ok = AgeSeconds("2026-12-14T00:00:00+00:00", &now)
	if !ok || age != 0 {
		t.Fatalf("future clamps to 0: %v %v", age, ok)
	}
	if _, ok := AgeSeconds("", &now); ok {
		t.Fatal("empty iso must be not-ok")
	}
	if _, ok := AgeSeconds("no-es-fecha", &now); ok {
		t.Fatal("garbage iso must be not-ok")
	}
}
