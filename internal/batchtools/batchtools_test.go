package batchtools

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const header = "afirmacion,valor,unidad,base,condicion,fuente_en_workspace,estado,observacion\n"

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func errorKinds(out map[string]any) map[string]bool {
	kinds := map[string]bool{}
	for _, e := range out["errors"].([]map[string]any) {
		kinds[e["error"].(string)] = true
	}
	return kinds
}

func TestClaimsValidateCountsAndCorruptRow(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "datos.csv", header+
		"Cafe vivero AF,100,mL/10 L,agua,drench,cap.md,verificada,ok\n"+
		"Dosis sin fuente,50,mL/L,planta,drench,,[por verificar],falta\n"+
		"Rota,10,kg/ha,suelo,lluvia,cap.md,verificada,extra,sin-comillas\n")
	out, err := ClaimsValidate(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if out["valid"] != false || out["verified"] != 1 || out["unverified"] != 1 {
		t.Fatalf("unexpected counts: %v", out)
	}
	if !errorKinds(out)["extra_fields_unquoted_commas"] {
		t.Fatalf("corrupt row not flagged: %v", out["errors"])
	}
}

func TestClaimsValidateNumericMissingFields(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "c.csv", header+"Dosis,120,,,,cap.md,verificada,\n")
	out, err := ClaimsValidate(p, "")
	if err != nil {
		t.Fatal(err)
	}
	missing := map[string]bool{}
	for _, e := range out["errors"].([]map[string]any) {
		if e["error"] == "numeric_claim_missing_field" {
			missing[e["column"].(string)] = true
		}
	}
	for _, col := range []string{"unidad", "base", "condicion"} {
		if !missing[col] {
			t.Fatalf("missing %s in %v", col, missing)
		}
	}
}

func TestClaimsValidateNullDuplicateAndWorkspaceSource(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "cap.md", "fuente\n")
	p := write(t, dir, "c.csv", header+
		"Con fuente,10,kg/ha,suelo,lluvia,cap.md,verificada,ok\n"+
		"Con fuente,10,kg/ha,suelo,lluvia,cap.md,verificada,ok\n"+
		"Nulo declarado,NA,,,,,[por verificar],B-DATOS pendiente\n"+
		"Nulo sin declarar,-,,,,,verificada,cap.md\n"+
		"Fuente ausente,5,kg/ha,suelo,lluvia,no-esta.md,verificada,ok\n"+
		"Fuente escapa,5,kg/ha,suelo,lluvia,../fuera.md,verificada,ok\n")
	out, err := ClaimsValidate(p, dir)
	if err != nil {
		t.Fatal(err)
	}
	kinds := errorKinds(out)
	for _, want := range []string{"duplicate_claim", "numeric_null_undeclared",
		"preserved_source_missing", "source_escapes_workspace"} {
		if !kinds[want] {
			t.Fatalf("expected %s, got %v", want, out["errors"])
		}
	}
}

func TestEvidencePackHashesAndStatus(t *testing.T) {
	dir := t.TempDir()
	md := write(t, dir, "guion.md", "uno dos tres\n")
	js := write(t, dir, "resultado.json",
		`{"mission_id":"M-1","status":"in-verification"}`)
	out := EvidencePack([]string{md, js, filepath.Join(dir, "falta.md")}, "M-1")
	if out["ready_for_verification"] != false {
		t.Fatalf("missing file must block readiness: %v", out)
	}
	issues := out["issues"].([]map[string]any)
	if issues[0]["error"] != "missing_file" {
		t.Fatalf("first issue: %v", issues)
	}
	files := out["files"].([]map[string]any)
	sum := sha256.Sum256([]byte("uno dos tres\n"))
	if files[0]["sha256"] != hex.EncodeToString(sum[:]) || files[0]["words"] != 3 {
		t.Fatalf("hash/words: %v", files[0])
	}
	ok := EvidencePack([]string{js}, "M-1")
	if ok["ready_for_verification"] != true || ok["mission_id"] != "M-1" {
		t.Fatalf("clean pack: %v", ok)
	}
	bad := EvidencePack([]string{js}, "M-OTRA")
	if bad["ready_for_verification"] != false {
		t.Fatalf("mission mismatch must block: %v", bad)
	}
}

func TestPromptRenderUsesLiveToolNames(t *testing.T) {
	out := PromptRender(PromptRenderOptions{
		ToolNames:   []string{"workflow_claims_validate", "workflow_evidence_pack"},
		ChapterPath: "libros/x/cap.md", BookTitle: "Libro", ChapterTitle: "Cap",
		Verifier: "verifier-1", OutputDir: "mision-tanda4", Author: "Autor Completo",
	})
	prompt := out["prompt"].(string)
	for _, want := range []string{"workflow__workflow_claims_validate",
		"workflow__workflow_evidence_pack", "verifier-1", "in-verification",
		"Autor siempre completo: Autor Completo."} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q", want)
		}
	}
	// Parity anchor: sha256 of the Python prompt_render output for the
	// same arguments.
	parity := PromptRender(PromptRenderOptions{
		ToolNames: []string{"workflow_claims_validate"}, ChapterPath: "x/cap.md",
		BookTitle: "Libro", ChapterTitle: "Cap", Verifier: "v-1",
		OutputDir: "salida", Author: "Autor Completo"})
	psum := sha256.Sum256([]byte(parity["prompt"].(string)))
	if hex.EncodeToString(psum[:]) !=
		"ad396924b3fec94e2ba25ac34280b3970a6d39a4d2dc231903ece2f5511e0647" {
		t.Fatal("prompt_render parity drift vs Python")
	}
	generic := PromptRenderGeneric(PromptRenderGenericOptions{
		ToolNames: []string{"workflow_mission_create"}, Objective: "hacer X",
		MissionID: "M-9", ReportPath: "informe.md"})
	gp := generic["prompt"].(string)
	if !strings.Contains(gp, "<data name=\"objective\">\nhacer X\n</data>") ||
		!strings.Contains(gp, "workflow__workflow_mission_create") {
		t.Fatalf("generic prompt: %s", gp)
	}
}
