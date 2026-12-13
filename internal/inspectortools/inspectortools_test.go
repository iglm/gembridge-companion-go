package inspectortools

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlainDomainFlaggedClickableOK(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "a.md",
		"Ver ejemplo.cloud y [web](https://ejemplo.cloud/) y https://doi.org/10.5281/zenodo.123")
	r := LinkIntegrityCheck([]string{p})
	if r["valid"] != false {
		t.Fatalf("plain domain must flag: %v", r)
	}
	issues := r["issues"].([]map[string]any)
	if len(issues) != 1 || issues[0]["error"] != "plain_text_domain_not_clickable" ||
		issues[0]["value"] != "ejemplo.cloud" {
		t.Fatalf("issues: %v", issues)
	}
	if r["links"] != 2 {
		t.Fatalf("md link + bare url count: %v", r["links"])
	}
}

func TestBrokenRelativeAndMissingFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "existe.md", "x\n")
	p := write(t, dir, "a.md", "[x](no-existe.md) y [y](existe.md) y [z](#ancla)")
	r := LinkIntegrityCheck([]string{p, filepath.Join(dir, "falta.md")})
	issues := r["issues"].([]map[string]any)
	if len(issues) != 2 || issues[0]["error"] != "broken_relative_link" ||
		issues[1]["error"] != "missing_file" {
		t.Fatalf("issues: %v", issues)
	}
}

func TestDOI(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "a.md", "DOI 10.5281/zenodo.24884937 y doi.org/malo")
	r := DOISyntaxCheck([]string{p})
	if r["count"] != 1 || r["valid"] != false {
		t.Fatalf("doi result: %v", r)
	}
	dois := r["dois"].([]map[string]any)
	if dois[0]["valid_syntax"] != true {
		t.Fatalf("dois: %v", dois)
	}
	issues := r["issues"].([]map[string]any)
	if len(issues) != 1 || issues[0]["error"] != "doi_url_without_prefix" {
		t.Fatalf("issues: %v", issues)
	}
	p2 := write(t, dir, "b.md", "Cita (10.5281/zenodo.123).")
	r2 := DOISyntaxCheck([]string{p2})
	if r2["valid"] != true || r2["count"] != 1 {
		t.Fatalf("trailing punctuation stripped: %v", r2)
	}
}

func TestDecimalMixed(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "a.md", "Dosis 1,5 kg y 2.5 L")
	r := DecimalLocaleGuard([]string{p})
	if r["valid"] != false {
		t.Fatalf("mixed locale must flag: %v", r)
	}
	issue := r["issues"].([]map[string]any)[0]
	if issue["error"] != "mixed_decimal_locale" ||
		issue["comma_count"] != 1 || issue["point_count"] != 1 {
		t.Fatalf("issue: %v", issue)
	}
	p2 := write(t, dir, "b.md", "Dosis 1,5 kg y 2,5 L en 2024")
	if DecimalLocaleGuard([]string{p2})["valid"] != true {
		t.Fatal("single convention must pass")
	}
	p3 := write(t, dir, "c.md", "Total 1.234,5 kg y 2,5 L")
	if DecimalLocaleGuard([]string{p3})["valid"] != true {
		t.Fatal("thousands+decimal token is unambiguous, must pass")
	}
}
