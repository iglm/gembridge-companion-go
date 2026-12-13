// Package queuebrief builds the one-call queue summary a client such
// as Gemini needs: exact counts, compact entries per status, stale
// leases and exactly one human decision, all under a hard byte budget
// with every omission declared. It replaces "list everything and hope
// the client does not truncate it" (2026-12-13: the eighth ready
// mission fell out of Gemini's answer by size, not by logic).
package queuebrief

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Mission is the compact input the brief needs; objective, history and
// deliverables deliberately stay out so the payload cannot balloon.
type Mission struct {
	ID             string
	Batch          string
	Title          string
	Owner          string
	Status         string // lista, en-curso, bloqueada, en-verificacion, terminada, en-preparacion
	CreatedAt      string
	UpdatedAt      string
	BlockerReason  string
	UnblockedBy    string
	NeedsHuman     bool
	LeaseOwner     string
	LeaseExpiresAt string
	Verifier       string
}

// Options bounds the brief. Zero values get safe defaults.
type Options struct {
	Now          time.Time
	MaxPerStatus int           // default 8
	MaxBytes     int           // default 12000, hard cap on the JSON payload
	LeaseGrace   time.Duration // default 5m
}

// Entry is one compact mission line.
type Entry struct {
	ID        string `json:"id"`
	Owner     string `json:"owner,omitempty"`
	Title     string `json:"title,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
	Blocker   string `json:"blocker,omitempty"`
	Verifier  string `json:"verifier,omitempty"`
	Stale     bool   `json:"stale_lease,omitempty"`
}

// Section is one status group with declared omission.
type Section struct {
	Status   string  `json:"status"`
	Total    int     `json:"total"`
	Shown    int     `json:"shown"`
	Omitted  int     `json:"omitted"`
	Missions []Entry `json:"missions"`
}

// Decision is the single human decision surfaced this turn.
type Decision struct {
	Kind      string   `json:"kind"`
	MissionID string   `json:"mission_id"`
	Question  string   `json:"question"`
	Options   []string `json:"options"`
	Reason    string   `json:"reason"`
}

// Brief is the complete one-call summary.
type Brief struct {
	GeneratedAt     string         `json:"generated_at"`
	Total           int            `json:"total"`
	Counts          map[string]int `json:"counts"`
	Sections        []Section      `json:"sections"`
	StaleLeases     []string       `json:"stale_leases"`
	OneDecision     *Decision      `json:"one_decision"`
	QueuedDecisions int            `json:"queued_decisions"`
	Truncated       bool           `json:"truncated"`
	Omitted         int            `json:"omitted"`
	Bytes           int            `json:"bytes"`
	Markdown        string         `json:"markdown"`
}

var statusOrder = []string{"bloqueada", "en-verificacion", "en-curso", "lista", "en-preparacion", "terminada"}

func parse(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}

func clip(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}

// Build summarizes missions. Counts are always exact even when entries
// are omitted; omission is declared per section and in total.
func Build(missions []Mission, opts Options) Brief {
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	if opts.MaxPerStatus <= 0 {
		opts.MaxPerStatus = 8
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = 12000
	}
	if opts.LeaseGrace <= 0 {
		opts.LeaseGrace = 5 * time.Minute
	}
	byStatus := map[string][]Mission{}
	counts := map[string]int{}
	var stale []string
	for _, m := range missions {
		byStatus[m.Status] = append(byStatus[m.Status], m)
		counts[m.Status]++
		if m.Status == "en-curso" && m.LeaseExpiresAt != "" {
			if exp := parse(m.LeaseExpiresAt); !exp.IsZero() && opts.Now.After(exp.Add(opts.LeaseGrace)) {
				stale = append(stale, m.ID)
			}
		}
	}
	for _, s := range statusOrder {
		if _, ok := counts[s]; !ok {
			counts[s] = 0
		}
	}
	sort.Strings(stale)
	staleSet := map[string]bool{}
	for _, id := range stale {
		staleSet[id] = true
	}
	// Oldest first where waiting hurts (blocked, verification, ready);
	// most recently updated first for done.
	for status, list := range byStatus {
		sort.SliceStable(list, func(i, j int) bool {
			if status == "terminada" {
				return parse(list[i].UpdatedAt).After(parse(list[j].UpdatedAt))
			}
			return parse(list[i].CreatedAt).Before(parse(list[j].CreatedAt))
		})
		byStatus[status] = list
	}
	b := Brief{GeneratedAt: opts.Now.Format(time.RFC3339), Total: len(missions),
		Counts: counts, StaleLeases: stale}
	if b.StaleLeases == nil {
		b.StaleLeases = []string{}
	}
	for _, status := range statusOrder {
		list := byStatus[status]
		sec := Section{Status: status, Total: len(list), Missions: []Entry{}}
		for i, m := range list {
			if i >= opts.MaxPerStatus {
				break
			}
			sec.Missions = append(sec.Missions, Entry{
				ID: m.ID, Owner: m.Owner, Title: clip(m.Title, 90),
				UpdatedAt: m.UpdatedAt, Blocker: clip(m.BlockerReason, 120),
				Verifier: m.Verifier, Stale: staleSet[m.ID]})
		}
		sec.Shown = len(sec.Missions)
		sec.Omitted = sec.Total - sec.Shown
		b.Sections = append(b.Sections, sec)
	}
	b.OneDecision, b.QueuedDecisions = decide(missions, stale, opts.Now)
	b.finish(opts.MaxBytes)
	return b
}

// decide returns exactly one decision, by urgency: stale lease,
// oldest blocked, oldest pending verification, ready needing a human.
func decide(missions []Mission, stale []string, now time.Time) (*Decision, int) {
	type cand struct {
		d    Decision
		rank int
		at   time.Time
	}
	var cands []cand
	staleSet := map[string]bool{}
	for _, id := range stale {
		staleSet[id] = true
	}
	for _, m := range missions {
		switch {
		case staleSet[m.ID]:
			cands = append(cands, cand{rank: 0, at: parse(m.LeaseExpiresAt), d: Decision{
				Kind: "stale-lease", MissionID: m.ID,
				Question: "¿Devuelvo esta misión a lista o la reasigno? Su lease venció; no re-reclamar a ciegas sin verificar el reclamo.",
				Options:  []string{"devolver a lista", "reasignar", "dejar en curso con heartbeat"},
				Reason:   "lease vencido con gracia agotada"}})
		case m.Status == "bloqueada":
			q := "¿Cómo desbloqueamos esta misión?"
			if m.UnblockedBy != "" {
				q = fmt.Sprintf("¿Quién actúa para desbloquearla? Registrado: %s.", clip(m.UnblockedBy, 90))
			}
			cands = append(cands, cand{rank: 1, at: parse(m.CreatedAt), d: Decision{
				Kind: "blocked", MissionID: m.ID, Question: q,
				Options: []string{"desbloquear", "reasignar", "cancelar con evidencia"},
				Reason:  clip(m.BlockerReason, 140)}})
		case m.Status == "en-verificacion":
			cands = append(cands, cand{rank: 2, at: parse(m.UpdatedAt), d: Decision{
				Kind: "verification", MissionID: m.ID,
				Question: "¿Quién verifica esta misión? Debe ser distinto del productor.",
				Options:  []string{"asignar verificador activo", "esperar al verificador actual"},
				Reason:   "verificación pendiente"}})
		case m.Status == "lista" && m.NeedsHuman:
			cands = append(cands, cand{rank: 3, at: parse(m.CreatedAt), d: Decision{
				Kind: "needs-human", MissionID: m.ID,
				Question: "Esta misión en lista necesita tu decisión antes de arrancar: ¿arranca o espera?",
				Options:  []string{"arrancar", "esperar"},
				Reason:   clip(m.Title, 140)}})
		}
	}
	if len(cands) == 0 {
		return nil, 0
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].rank != cands[j].rank {
			return cands[i].rank < cands[j].rank
		}
		return cands[i].at.Before(cands[j].at)
	})
	d := cands[0].d
	return &d, len(cands) - 1
}

// finish renders Markdown and enforces the byte budget by dropping
// entries (done first, then the largest section), never counts.
func (b *Brief) finish(maxBytes int) {
	for {
		b.Omitted = 0
		for i := range b.Sections {
			b.Sections[i].Shown = len(b.Sections[i].Missions)
			b.Sections[i].Omitted = b.Sections[i].Total - b.Sections[i].Shown
			b.Omitted += b.Sections[i].Omitted
		}
		b.Truncated = b.Omitted > 0
		b.Markdown = b.render()
		raw, _ := json.Marshal(b)
		b.Bytes = len(raw)
		if b.Bytes <= maxBytes {
			raw, _ = json.Marshal(b) // Bytes field itself may grow digits
			b.Bytes = len(raw)
			return
		}
		// Drop one entry: prefer terminada, else largest section.
		drop := -1
		for i, s := range b.Sections {
			if s.Status == "terminada" && len(s.Missions) > 0 {
				drop = i
			}
		}
		if drop < 0 {
			for i, s := range b.Sections {
				if len(s.Missions) > 1 && (drop < 0 || len(s.Missions) > len(b.Sections[drop].Missions)) {
					drop = i
				}
			}
		}
		if drop < 0 {
			return // cannot shrink further; Bytes declares the truth
		}
		b.Sections[drop].Missions = b.Sections[drop].Missions[:len(b.Sections[drop].Missions)-1]
	}
}

func (b *Brief) render() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Cola: %d misiones — %d lista, %d en-curso, %d en-verificacion, %d bloqueada, %d terminada.\n",
		b.Total, b.Counts["lista"], b.Counts["en-curso"], b.Counts["en-verificacion"],
		b.Counts["bloqueada"], b.Counts["terminada"])
	for _, s := range b.Sections {
		if s.Total == 0 {
			continue
		}
		fmt.Fprintf(&sb, "\n## %s (%d)\n", s.Status, s.Total)
		for _, e := range s.Missions {
			fmt.Fprintf(&sb, "- %s", e.ID)
			if e.Owner != "" {
				fmt.Fprintf(&sb, " (%s)", e.Owner)
			}
			if e.Title != "" {
				fmt.Fprintf(&sb, ": %s", e.Title)
			}
			if e.Blocker != "" {
				fmt.Fprintf(&sb, " — bloqueo: %s", e.Blocker)
			}
			if e.Stale {
				sb.WriteString(" — lease vencido")
			}
			sb.WriteString("\n")
		}
		if s.Omitted > 0 {
			fmt.Fprintf(&sb, "- …y %d más en %s (conteo exacto arriba; detalle bajo demanda)\n", s.Omitted, s.Status)
		}
	}
	if b.OneDecision != nil {
		fmt.Fprintf(&sb, "\nDecisión única: %s — %s Opciones: %s. (%d decisiones más en cola.)\n",
			b.OneDecision.MissionID, b.OneDecision.Question,
			strings.Join(b.OneDecision.Options, " / "), b.QueuedDecisions)
	} else {
		sb.WriteString("\nSin decisión humana pendiente.\n")
	}
	return sb.String()
}
