// Package ecosystem implements the five ecosystem improvements learned
// from operating GemBridge in production, as deterministic, testable
// policy logic (standard library only, no network, no credentials):
//
//  1. Honest ignition: the board records work reliably but cannot wake
//     a sleeping worker by itself, so instead of pretending autonomy it
//     emits ONE actionable notice with a copy-paste ignition prompt.
//  2. Verification reassignment: a verification assigned to a stale
//     verifier is reassigned to an active agent distinct from the
//     producer; if none exists it is explicitly marked pending, never
//     silently closed.
//  3. Avalanche containment: incoming work is ordered S -> M -> L FIFO,
//     admitted under a WIP limit, and at most ONE decision is surfaced
//     to the human at a time; the rest is queued, not lost.
//  4. Anti-noise: silence when nothing changed (same content hash),
//     duplicate alerts suppressed inside a window, and quiet hours
//     respected. No repeated alarms for the same fact.
//  5. Light memory: a compact startup pack under a hard byte budget
//     (rules + queue summary + pointers); detail stays behind pointers
//     and is read on demand, so every agent starts fast.
package ecosystem

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ---------- 1. Honest ignition ----------

// Worker is the observed state of one agent.
type Worker struct {
	ID           string
	LastActivity time.Time // last claim, heartbeat or report
	ReadyMission string    // mission waiting for this worker, "" if none
	Authorized   bool      // human authorized waking this worker
}

// IgnitionNotice is the single actionable notice for a sleeping worker.
// It never claims the worker will wake on its own: Autonomous is always
// false and Prompt is the exact text a human pastes to ignite it.
type IgnitionNotice struct {
	Worker     string
	Mission    string
	IdleFor    time.Duration
	Autonomous bool
	Prompt     string
	DedupKey   string
}

// IgnitionNotices returns at most one notice per sleeping worker that
// has ready work, is authorized, and has been idle at least threshold.
// Workers with no ready mission are free, not stuck, and never alert.
func IgnitionNotices(workers []Worker, now time.Time, threshold time.Duration) []IgnitionNotice {
	var out []IgnitionNotice
	for _, w := range workers {
		if w.ReadyMission == "" || !w.Authorized {
			continue
		}
		idle := now.Sub(w.LastActivity)
		if idle < threshold {
			continue
		}
		out = append(out, IgnitionNotice{
			Worker:     w.ID,
			Mission:    w.ReadyMission,
			IdleFor:    idle,
			Autonomous: false,
			Prompt: fmt.Sprintf(
				"Reclama tu misión %s en GemBridge ahora mismo, ejecútala con evidencia verificable y deja la verificación a un agente distinto de ti.",
				w.ReadyMission),
			DedupKey: "ignition:" + w.ID + ":" + w.ReadyMission,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Worker < out[j].Worker })
	return out
}

// ---------- 2. Verification reassignment ----------

// PendingVerification is a mission waiting for a verifier.
type PendingVerification struct {
	Mission    string
	Producer   string
	Verifier   string
	AssignedAt time.Time
}

// AgentActivity is the last verified activity of a candidate verifier.
type AgentActivity struct {
	ID           string
	LastActivity time.Time
	Load         int // verifications already assigned
}

// Reassignment is the outcome for one pending verification. When
// Pending is true no active distinct verifier existed and the
// verification stays explicitly pending: it is never closed silently.
type Reassignment struct {
	Mission string
	From    string
	To      string
	Pending bool
	Reason  string
}

// ReassignStaleVerifications moves verifications whose verifier has
// been inactive longer than staleAfter (or never showed activity) to
// the least-loaded active agent distinct from the producer. Fresh
// assignments are left untouched.
func ReassignStaleVerifications(pending []PendingVerification, agents []AgentActivity, now time.Time, staleAfter time.Duration) []Reassignment {
	activity := make(map[string]AgentActivity, len(agents))
	for _, a := range agents {
		activity[a.ID] = a
	}
	load := make(map[string]int, len(agents))
	for _, a := range agents {
		load[a.ID] = a.Load
	}
	var out []Reassignment
	for _, p := range pending {
		if a, ok := activity[p.Verifier]; ok && now.Sub(a.LastActivity) <= staleAfter && p.Verifier != p.Producer {
			continue // verifier is alive: leave it alone
		}
		best := ""
		for _, a := range agents {
			if a.ID == p.Producer || a.ID == p.Verifier {
				continue
			}
			if now.Sub(a.LastActivity) > staleAfter {
				continue
			}
			if best == "" || load[a.ID] < load[best] || (load[a.ID] == load[best] && a.ID < best) {
				best = a.ID
			}
		}
		if best == "" {
			out = append(out, Reassignment{Mission: p.Mission, From: p.Verifier, Pending: true,
				Reason: "verificación pendiente — verificador sin despertar y sin reemplazo activo distinto del productor"})
			continue
		}
		load[best]++
		out = append(out, Reassignment{Mission: p.Mission, From: p.Verifier, To: best,
			Reason: "verificador anterior inactivo; reasignada a agente activo distinto del productor"})
	}
	return out
}

// ---------- 3. Avalanche containment ----------

// Incoming is one piece of work arriving in a burst.
type Incoming struct {
	ID          string
	Size        string // S, M or L
	ArrivedAt   time.Time
	NeedsHuman  bool // requires a human decision before starting
	Description string
}

// Containment is the result of admitting a burst: what starts now,
// what waits in order, and the single decision surfaced to the human.
type Containment struct {
	Admitted []Incoming
	Queued   []Incoming
	Decision *Incoming // at most one; nil when none needs the human
}

func sizeRank(s string) int {
	switch strings.ToUpper(s) {
	case "S":
		return 0
	case "M":
		return 1
	default:
		return 2
	}
}

// Contain orders a burst S -> M -> L (FIFO within size), admits up to
// wipLimit pieces on top of alreadyRunning, queues the rest in order
// (nothing is dropped or merged), and surfaces at most one human
// decision: the first admitted-or-queued piece that needs one.
func Contain(burst []Incoming, alreadyRunning, wipLimit int) Containment {
	ordered := append([]Incoming(nil), burst...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if sizeRank(ordered[i].Size) != sizeRank(ordered[j].Size) {
			return sizeRank(ordered[i].Size) < sizeRank(ordered[j].Size)
		}
		return ordered[i].ArrivedAt.Before(ordered[j].ArrivedAt)
	})
	slots := wipLimit - alreadyRunning
	if slots < 0 {
		slots = 0
	}
	var c Containment
	for i, in := range ordered {
		if i < slots {
			c.Admitted = append(c.Admitted, in)
		} else {
			c.Queued = append(c.Queued, in)
		}
		if c.Decision == nil && in.NeedsHuman {
			d := in
			c.Decision = &d
		}
	}
	return c
}

// ---------- 4. Anti-noise ----------

// Alert is one candidate notification.
type Alert struct {
	Key     string // stable identity of the fact, e.g. "worker:idle:claude-8"
	Hash    string // hash of the observed state; same hash = no novelty
	Message string
}

// NoiseFilter suppresses repeated or unchanged alerts. It is the
// policy behind "silence when nothing changed": a fact is announced
// once, again only if its hash changed and the suppression window
// passed, and never during quiet hours (deferred, not lost: the
// caller re-offers it after quiet hours and it will pass then).
type NoiseFilter struct {
	Window     time.Duration
	QuietStart int // hour 0-23, local to the supplied time; -1 disables
	QuietEnd   int // hour 0-23, exclusive
	seen       map[string]seenAlert
}

type seenAlert struct {
	hash string
	at   time.Time
}

// NewNoiseFilter returns a filter with the given suppression window
// and quiet hours [quietStart, quietEnd). Pass -1, -1 to disable
// quiet hours.
func NewNoiseFilter(window time.Duration, quietStart, quietEnd int) *NoiseFilter {
	return &NoiseFilter{Window: window, QuietStart: quietStart, QuietEnd: quietEnd,
		seen: make(map[string]seenAlert)}
}

func (f *NoiseFilter) inQuietHours(now time.Time) bool {
	if f.QuietStart < 0 || f.QuietEnd < 0 || f.QuietStart == f.QuietEnd {
		return false
	}
	h := now.Hour()
	if f.QuietStart < f.QuietEnd {
		return h >= f.QuietStart && h < f.QuietEnd
	}
	return h >= f.QuietStart || h < f.QuietEnd // wraps midnight
}

// ShouldSend reports whether the alert may be sent now, recording it
// when it passes. Unchanged hash always suppresses, even after the
// window: no novelty, no noise.
func (f *NoiseFilter) ShouldSend(a Alert, now time.Time) bool {
	if f.inQuietHours(now) {
		return false
	}
	if prev, ok := f.seen[a.Key]; ok {
		if prev.hash == a.Hash {
			return false
		}
		if now.Sub(prev.at) < f.Window {
			return false
		}
	}
	f.seen[a.Key] = seenAlert{hash: a.Hash, at: now}
	return true
}

// HashState is the canonical novelty hash for an observed state.
func HashState(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// ---------- 5. Light memory / startup pack ----------

// Pointer is detail kept out of the startup pack, read on demand.
type Pointer struct {
	Title string
	Ref   string // path, URL or id where the detail lives
}

// StartupPack is the compact context an agent loads at boot.
type StartupPack struct {
	Text     string
	Bytes    int
	Budget   int
	Pointers []Pointer
	SHA256   string
}

// BuildStartupPack assembles rules + queue summary + pointers under a
// hard byte budget. Rules and summary are kept first; pointers are
// listed by title+ref only (never their content). If even rules plus
// summary exceed the budget, the summary is trimmed line by line and
// the pack says so explicitly instead of silently overflowing.
func BuildStartupPack(rules []string, queueSummary string, pointers []Pointer, budget int) StartupPack {
	if budget <= 0 {
		budget = 40000
	}
	// Hygiene: duplicate rules/pointers are dropped (first wins) and
	// pointers are capped with the omission declared in the pack, so
	// repeated consolidation cannot inflate every boot context.
	seenRule := map[string]bool{}
	uniqRules := rules[:0:0]
	for _, r := range rules {
		key := strings.ToLower(strings.TrimSpace(r))
		if key == "" || seenRule[key] {
			continue
		}
		seenRule[key] = true
		uniqRules = append(uniqRules, r)
	}
	const maxPointers = 50
	seenPointer := map[string]bool{}
	uniqPointers := pointers[:0:0]
	for _, p := range pointers {
		key := strings.ToLower(strings.TrimSpace(p.Ref))
		if key == "" || seenPointer[key] {
			continue
		}
		seenPointer[key] = true
		uniqPointers = append(uniqPointers, p)
	}
	omittedPointers := 0
	if len(uniqPointers) > maxPointers {
		omittedPointers = len(uniqPointers) - maxPointers
		uniqPointers = uniqPointers[:maxPointers]
	}
	var b strings.Builder
	b.WriteString("# Arranque liviano\n## Reglas vigentes\n")
	for _, r := range uniqRules {
		b.WriteString("- " + r + "\n")
	}
	b.WriteString("## Cola\n" + queueSummary + "\n")
	b.WriteString("## Detalle bajo demanda (punteros)\n")
	for _, p := range uniqPointers {
		b.WriteString("- " + p.Title + ": " + p.Ref + "\n")
	}
	if omittedPointers > 0 {
		b.WriteString(fmt.Sprintf("- [+%d punteros omitidos por higiene de contexto]\n", omittedPointers))
	}
	text := b.String()
	if len(text) > budget {
		// Trim from the queue summary upward: keep rules and pointers,
		// cut the middle, and declare the cut.
		marker := "\n[resumen recortado por presupuesto de arranque; detalle en punteros]\n"
		keep := budget - len(marker)
		if keep < 0 {
			keep = 0
		}
		head := keep * 2 / 3
		tail := keep - head
		text = text[:head] + marker + text[len(text)-tail:]
	}
	sum := sha256.Sum256([]byte(text))
	return StartupPack{Text: text, Bytes: len(text), Budget: budget,
		Pointers: uniqPointers, SHA256: hex.EncodeToString(sum[:])}
}
