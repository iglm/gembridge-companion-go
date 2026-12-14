// Package notas implementa notas Markdown enlazadas para reportes de
// misiones: ID unico, enlaces [[id]], plantillas por tipo, busqueda por
// etiquetas, enlaces rotos/huerfanas, backlinks e indice generado.
// Ideas cosechadas de zk; codigo propio MIT, cero codigo GPL.
package notas

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type Note struct {
	ID, Title, Type string
	Tags, Aliases   []string
	Links           []string
}

var linkRe = regexp.MustCompile(`\[\[([A-Za-z0-9][A-Za-z0-9_-]*)(\|[^\]]*)?\]\]`)

// Parse reads simple frontmatter (id/titulo/tipo/etiquetas/alias) and links.
func Parse(fallbackID, text string) Note {
	n := Note{ID: fallbackID, Type: "nota"}
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for _, l := range lines[1:] {
			if strings.TrimSpace(l) == "---" {
				break
			}
			k, v, ok := strings.Cut(l, ":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch strings.TrimSpace(k) {
			case "id":
				n.ID = v
			case "titulo":
				n.Title = v
			case "tipo":
				n.Type = v
			case "etiquetas":
				n.Tags = splitList(v)
			case "alias":
				n.Aliases = splitList(v)
			}
		}
	}
	if n.Title == "" {
		for _, l := range lines {
			if strings.HasPrefix(l, "# ") {
				n.Title = strings.TrimSpace(l[2:])
				break
			}
		}
	}
	for _, m := range linkRe.FindAllStringSubmatch(text, -1) {
		n.Links = append(n.Links, m[1])
	}
	return n
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
		if p = strings.TrimPrefix(strings.TrimSpace(p), "#"); p != "" {
			out = append(out, p)
		}
	}
	return out
}

type Audit struct {
	Broken     [][2]string
	Orphans    []string
	Duplicates []string
	Backlinks  map[string][]string
}

func AuditNotes(notes []Note) Audit {
	ids := map[string]bool{}
	count := map[string]int{}
	for _, n := range notes {
		ids[n.ID] = true
		count[n.ID]++
		for _, a := range n.Aliases {
			ids[a] = true
		}
	}
	a := Audit{Backlinks: map[string][]string{}}
	linked := map[string]bool{}
	for _, n := range notes {
		for _, l := range n.Links {
			linked[l] = true
			a.Backlinks[l] = append(a.Backlinks[l], n.ID)
			if !ids[l] {
				a.Broken = append(a.Broken, [2]string{n.ID, l})
			}
		}
		if !linked[n.ID] && len(n.Links) == 0 {
			a.Orphans = append(a.Orphans, n.ID)
		}
	}
	// Orphan check must see all links, so recompute after the loop.
	a.Orphans = nil
	for _, n := range notes {
		if !linked[n.ID] && len(n.Links) == 0 {
			a.Orphans = append(a.Orphans, n.ID)
		}
	}
	for id, c := range count {
		if c > 1 {
			a.Duplicates = append(a.Duplicates, id)
		}
	}
	sort.Strings(a.Orphans)
	sort.Strings(a.Duplicates)
	return a
}

func ByTag(notes []Note, tag string) []Note {
	tag = strings.TrimPrefix(tag, "#")
	var out []Note
	for _, n := range notes {
		for _, t := range n.Tags {
			if t == tag {
				out = append(out, n)
			}
		}
	}
	return out
}

// IndexMarkdown renders the automatic index; do not edit its output by hand.
func IndexMarkdown(notes []Note) string {
	a := AuditNotes(notes)
	sorted := append([]Note(nil), notes...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	var b strings.Builder
	b.WriteString("# Indice generado automaticamente\n\n| ID | Titulo | Tipo | Etiquetas | Enlaza a | Enlazada desde |\n|---|---|---|---|---|---|\n")
	for _, n := range sorted {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", n.ID, n.Title, n.Type,
			strings.Join(n.Tags, ", "), strings.Join(n.Links, ", "),
			strings.Join(a.Backlinks[n.ID], ", "))
	}
	fmt.Fprintf(&b, "\nNotas: %d. Enlaces rotos: %d. Huerfanas: %d. IDs duplicados: %d.\n",
		len(notes), len(a.Broken), len(a.Orphans), len(a.Duplicates))
	return b.String()
}

var templates = map[string]string{
	"mision":   "## Objetivo\n\n## Evidencia\n\n## Verificacion\n\n## Cierre\n",
	"decision": "## Opciones\n\n## Criterio\n\n## Decision y porque\n\n## Opcion perdedora\n",
	"friccion": "## Que paso\n\n## Reproduccion minima\n\n## Parche o salida\n",
	"leccion":  "## Leccion\n\n## Cuando aplica\n\n## Cuando no aplica\n",
	"nota":     "## Nota\n",
}

// RenderTemplate creates a note with unique ID frontmatter for its type.
func RenderTemplate(tipo, id, titulo string) (string, error) {
	body, ok := templates[tipo]
	if !ok {
		return "", fmt.Errorf("tipo desconocido: %s", tipo)
	}
	return fmt.Sprintf("---\nid: %s\ntitulo: %s\ntipo: %s\netiquetas: \nalias: \n---\n\n# %s\n\n%s",
		id, titulo, tipo, titulo, body), nil
}
