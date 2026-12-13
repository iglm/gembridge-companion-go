package qualitytools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func TestPrivacyGuardDetectsWithoutEchoing(t *testing.T) {
	dir := t.TempDir()
	// Synthetic secret-shaped string, assembled so no literal lands in repo.
	fake := "sk-" + strings.Repeat("A", 20)
	write(t, dir, "a.md", "token "+fake+" here\n")
	write(t, dir, "b.md", "Cita APA limpia (Autor, 2024).\n")
	out := PrivacyGuard([]string{dir}, nil)
	if out["clean"] != false || out["scanned_files"] != 2 {
		t.Fatalf("guard: %v", out)
	}
	findings := out["findings"].([]map[string]any)
	if len(findings) != 1 || findings[0]["rule"] != "openai-style-key" ||
		findings[0]["line"] != 1 {
		t.Fatalf("findings: %v", findings)
	}
	if strings.Contains(fmt.Sprintf("%v", out), fake) {
		t.Fatal("finding must never echo the secret value")
	}
}

func TestPrivacyGuardCleanDenylistAndMissing(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "x.md", "limpio\n")
	if out := PrivacyGuard([]string{dir}, nil); out["clean"] != true {
		t.Fatalf("clean dir: %v", out)
	}
	write(t, dir, "y.md", "menciona TerminoReservado aqui\n")
	out := PrivacyGuard([]string{dir}, []string{"terminoreservado"})
	if out["clean"] != false {
		t.Fatalf("denylist hit: %v", out)
	}
	missing := PrivacyGuard([]string{filepath.Join(dir, "no-esta")}, nil)
	if missing["clean"] != false || missing["scanned_files"] != 0 {
		t.Fatalf("missing path: %v", missing)
	}
	errs := missing["errors"].([]map[string]any)
	if errs[0]["error"] != "path_not_found" ||
		errs[len(errs)-1]["error"] != "nothing_scanned" {
		t.Fatalf("errors: %v", errs)
	}
}

func TestPrivacyGuardSymlinkEscapes(t *testing.T) {
	outside := t.TempDir()
	secret := write(t, outside, "fuera.md", "contenido\n")
	dir := t.TempDir()
	write(t, dir, "dentro.md", "ok\n")
	if err := os.Symlink(secret, filepath.Join(dir, "enlace.md")); err != nil {
		t.Fatal(err)
	}
	out := PrivacyGuard([]string{dir}, nil)
	if out["clean"] != false || out["scanned_files"] != 1 {
		t.Fatalf("symlink escape: %v", out)
	}
	errs := out["errors"].([]map[string]any)
	if len(errs) != 1 || errs[0]["error"] != "symlink_escapes_scan_root" {
		t.Fatalf("errors: %v", errs)
	}
}

func TestCSVSchemaVerifiedWithoutSourceAndCorruptRow(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "claims.csv",
		"afirmacion,valor,estado,fuente\n"+
			"dosis,120,verificada,libro.md\n"+
			"otra,50,verificada,\n"+
			"rota,10,por verificar,,extra\n")
	out, err := CSVSchemaValidate(p,
		[]string{"afirmacion", "valor", "estado", "fuente"},
		[]string{"valor"}, "estado", "fuente")
	if err != nil {
		t.Fatal(err)
	}
	if out["valid"] != false {
		t.Fatalf("schema: %v", out)
	}
	got := map[string]bool{}
	for _, e := range out["errors"].([]map[string]any) {
		got[fmt.Sprintf("%d:%s", e["row"], e["error"])] = true
	}
	if !got["3:verified_without_source"] || !got["4:extra_fields_unquoted_commas"] {
		t.Fatalf("errors: %v", out["errors"])
	}
}

func TestCSVSchemaNumericNulls(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "n.csv",
		"valor,estado,observacion\n"+
			"NA,[por verificar],B-DATOS pendiente\n"+
			"-,verificada,sin declarar\n"+
			"abc,verificada,no numerico\n"+
			"\"1,5\",verificada,decimal coma\n")
	out, err := CSVSchemaValidate(p, []string{"valor", "estado"},
		[]string{"valor"}, "estado", "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range out["errors"].([]map[string]any) {
		got[fmt.Sprintf("%d:%s", e["row"], e["error"])] = true
	}
	if got["2:numeric_null_undeclared"] {
		t.Fatalf("declared null must pass: %v", out["errors"])
	}
	if !got["3:numeric_null_undeclared"] || !got["4:not_numeric"] {
		t.Fatalf("errors: %v", out["errors"])
	}
	if len(out["errors"].([]map[string]any)) != 2 {
		t.Fatalf("decimal comma value must pass: %v", out["errors"])
	}
}

func TestClaimAuditUntracked(t *testing.T) {
	dir := t.TempDir()
	text := write(t, dir, "g.md", "Aplicar 120 kg/ha y luego 35 % de pérdida.\n")
	ledger := write(t, dir, "l.csv", "valor,estado\n120,verificada\n")
	out, err := ClaimLedgerAudit(text, ledger)
	if err != nil {
		t.Fatal(err)
	}
	if out["pass"] != false || out["total_claims"] != 2 ||
		out["coverage_pct"] != 50.0 {
		t.Fatalf("audit: %v", out)
	}
	untracked := out["untracked"].([]map[string]any)
	if len(untracked) != 1 ||
		!strings.HasPrefix(untracked[0]["match"].(string), "35") {
		t.Fatalf("untracked: %v", untracked)
	}
	clean := write(t, dir, "h.md", "Sin cifras con unidad.\n")
	out, err = ClaimLedgerAudit(clean, ledger)
	if err != nil || out["pass"] != true || out["coverage_pct"] != 100.0 {
		t.Fatalf("clean audit: %v %v", out, err)
	}
}
