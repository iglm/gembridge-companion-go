package notas

import (
	"strings"
	"testing"
)

func TestAuditIndexTemplate(t *testing.T) {
	notes := []Note{
		Parse("a", "---\nid: a1\ntitulo: Alfa\ntipo: decision\netiquetas: cafe, clima\nalias: alfa\n---\n# Alfa\nVer [[b1]] y [[falta]].\n"),
		Parse("b", "---\nid: b1\ntitulo: Beta\ntipo: leccion\netiquetas: cafe\n---\n# Beta\n"),
		Parse("c", "# Suelta\n"),
	}
	a := AuditNotes(notes)
	if len(a.Broken) != 1 || a.Broken[0] != [2]string{"a1", "falta"} {
		t.Fatalf("rotos=%v", a.Broken)
	}
	if len(a.Orphans) != 1 || a.Orphans[0] != "c" {
		t.Fatalf("huerfanas=%v", a.Orphans)
	}
	if got := a.Backlinks["b1"]; len(got) != 1 || got[0] != "a1" {
		t.Fatalf("backlinks=%v", got)
	}
	if len(ByTag(notes, "#cafe")) != 2 {
		t.Fatal("busqueda por etiqueta")
	}
	if !strings.Contains(IndexMarkdown(notes), "a1 | Alfa") {
		t.Fatal("indice")
	}
	s, err := RenderTemplate("mision", "20261214-x", "X")
	if err != nil || !strings.Contains(s, "tipo: mision") {
		t.Fatalf("plantilla %v %q", err, s)
	}
	if _, err := RenderTemplate("inventado", "x", "X"); err == nil {
		t.Fatal("tipo desconocido debe fallar")
	}
}
