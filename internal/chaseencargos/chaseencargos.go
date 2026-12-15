// Package chaseencargos is the live wire between Chase and Gemini
// through GemBridge: Chase leaves big assignments as files in the
// shared workspace (<workspace>/encargos/ENC-*.md), and this package
// lets the Gemini side list, claim (atomic lease), heartbeat and
// deliver them over MCP — no human messenger in between. Chase then
// verifies mechanically (producer != verifier).
//
// Protocol (same files Chase's internal/delegate reads):
//
//	<id>.md              assignment written by Chase (immutable here)
//	<id>.lease.json      claim: worker, claimed_at, heartbeat_at, expires_at
//	<id>.resultado.md    delivery written by the lease holder
//	<id>.verificacion.md Chase's verdict (read-only here)
//
// Safety: IDs are validated (no path traversal), leases are created
// O_EXCL and a live lease is never stolen, only the lease holder may
// heartbeat or deliver, deliveries need a real evidence section, and
// writes are atomic (temp + rename) inside the encargos directory.
package chaseencargos

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

const (
	LeaseTTL       = 30 * time.Minute
	MaxResultBytes = 512 << 10
	MinResultBytes = 200
)

// Store is the encargos directory inside the GemBridge workspace.
type Store struct {
	Dir string
	Now func() time.Time
}

func (s *Store) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

type Lease struct {
	Worker      string    `json:"worker"`
	ClaimedAt   time.Time `json:"claimed_at"`
	HeartbeatAt time.Time `json:"heartbeat_at"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type Task struct {
	ID        string `json:"id"`
	Title     string `json:"titulo,omitempty"`
	State     string `json:"estado"` // pendiente|reclamada|entregada|verificada|rechazada
	Worker    string `json:"worker,omitempty"`
	ExpiresAt string `json:"lease_vence,omitempty"`
	Body      string `json:"encargo,omitempty"`
	Contrato  string `json:"contrato,omitempty"`
}

// ContractSummary is the compact dossier Gemini receives on claim:
// the inviolable rules, without re-sending history or folders.
// Full text: docs/contrato-chase-gembridge.md (chase-gembridge-v1).
const ContractSummary = "contrato chase-gembridge-v1: trabaja solo en encargos/ e informes/ del workspace; sin shell arbitrario, sin secretos, sin editar el encargo; heartbeat cada 10 min; entrega con ## Evidencia y una línea '- sha256: <64 hex>  <ruta-relativa>' por archivo tocado o 'archivos_tocados: ninguno'; Chase verifica mecánicamente a 0 tokens (productor != verificador)."


func validID(id string) bool {
	if !strings.HasPrefix(id, "ENC-") || len(id) > 120 {
		return false
	}
	for _, r := range id {
		if !(unicode.IsLetter(r) || unicode.IsNumber(r) || r == '-') {
			return false
		}
	}
	return true
}

func validWorker(w string) bool {
	w = strings.TrimSpace(w)
	if w == "" || len(w) > 60 {
		return false
	}
	for _, r := range w {
		if !(unicode.IsLetter(r) || unicode.IsNumber(r) || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

func (s *Store) path(id, suffix string) string {
	return filepath.Join(s.Dir, id+suffix)
}

func (s *Store) readLease(id string) *Lease {
	data, err := os.ReadFile(s.path(id, ".lease.json"))
	if err != nil {
		return nil
	}
	var l Lease
	if json.Unmarshal(data, &l) != nil {
		return nil
	}
	return &l
}

func (s *Store) stateOf(id string, withBody bool) (Task, error) {
	data, err := os.ReadFile(s.path(id, ".md"))
	if err != nil {
		return Task{}, fmt.Errorf("no existe el encargo %s", id)
	}
	t := Task{ID: id, State: "pendiente"}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "titulo: ") {
			t.Title = strings.TrimPrefix(line, "titulo: ")
		}
	}
	if withBody {
		t.Body = string(data)
		t.Contrato = ContractSummary
	}
	if l := s.readLease(id); l != nil {
		t.Worker = l.Worker
		t.ExpiresAt = l.ExpiresAt.Format(time.RFC3339)
		if s.now().Before(l.ExpiresAt) {
			t.State = "reclamada"
		}
	}
	if _, err := os.Stat(s.path(id, ".resultado.md")); err == nil {
		t.State = "entregada"
	}
	if v, err := os.ReadFile(s.path(id, ".verificacion.md")); err == nil {
		if strings.Contains(string(v), "veredicto: verificada") {
			t.State = "verificada"
		} else {
			t.State = "rechazada"
		}
	}
	return t, nil
}

// List returns assignments newest first, optionally only claimable ones.
func (s *Store) List(onlyPending bool, limit int) ([]Task, error) {
	entries, err := os.ReadDir(s.Dir)
	if os.IsNotExist(err) {
		return []Task{}, nil
	}
	if err != nil {
		return nil, err
	}
	var tasks []Task
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "ENC-") && strings.HasSuffix(name, ".md") &&
			!strings.HasSuffix(name, ".resultado.md") && !strings.HasSuffix(name, ".verificacion.md") {
			t, err := s.stateOf(strings.TrimSuffix(name, ".md"), false)
			if err != nil {
				continue
			}
			if onlyPending && t.State != "pendiente" {
				continue
			}
			tasks = append(tasks, t)
		}
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID > tasks[j].ID })
	if limit > 0 && len(tasks) > limit {
		tasks = tasks[:limit]
	}
	if tasks == nil {
		tasks = []Task{}
	}
	return tasks, nil
}

// Status returns one task with the full assignment body.
func (s *Store) Status(id string) (Task, error) {
	if !validID(id) {
		return Task{}, fmt.Errorf("ID de encargo inválido %q", id)
	}
	return s.stateOf(id, true)
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".encargo-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func (s *Store) newLease(worker string) Lease {
	now := s.now()
	return Lease{Worker: worker, ClaimedAt: now, HeartbeatAt: now, ExpiresAt: now.Add(LeaseTTL)}
}

// Claim takes the lease atomically. A live lease is never stolen; an
// expired one is moved aside by rename (only one reclaimer wins the
// rename) and then created O_EXCL.
func (s *Store) Claim(id, worker string) (Task, error) {
	if !validID(id) {
		return Task{}, fmt.Errorf("ID de encargo inválido %q", id)
	}
	if !validWorker(worker) {
		return Task{}, fmt.Errorf("worker inválido %q", worker)
	}
	t, err := s.stateOf(id, true)
	if err != nil {
		return Task{}, err
	}
	if t.State == "entregada" || t.State == "verificada" {
		return Task{}, fmt.Errorf("el encargo %s ya está %s", id, t.State)
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return Task{}, err
	}
	lease := s.newLease(strings.TrimSpace(worker))
	data, _ := json.Marshal(lease)
	leasePath := s.path(id, ".lease.json")
	for attempt := 0; attempt < 3; attempt++ {
		f, err := os.OpenFile(leasePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			if _, werr := f.Write(data); werr != nil {
				f.Close()
				return Task{}, werr
			}
			if cerr := f.Close(); cerr != nil {
				return Task{}, cerr
			}
			return s.stateOf(id, true)
		}
		if !os.IsExist(err) {
			return Task{}, err
		}
		cur := s.readLease(id)
		if cur != nil && s.now().Before(cur.ExpiresAt) {
			if cur.Worker == lease.Worker {
				return s.Heartbeat(id, worker) // same worker re-claims = renew
			}
			return Task{}, fmt.Errorf("el encargo %s ya lo reclamó %s (lease vigente hasta %s)",
				id, cur.Worker, cur.ExpiresAt.Format(time.RFC3339))
		}
		// Expired or corrupt lease: move it aside; only one wins.
		stale := fmt.Sprintf("%s.stale-%d", leasePath, s.now().UnixNano())
		if rerr := os.Rename(leasePath, stale); rerr != nil {
			continue // someone else reclaimed first; re-check
		}
		os.Remove(stale)
	}
	return Task{}, fmt.Errorf("no se pudo reclamar %s: contención de lease, reintenta", id)
}

// Heartbeat renews the lease; only the holder may.
func (s *Store) Heartbeat(id, worker string) (Task, error) {
	if !validID(id) || !validWorker(worker) {
		return Task{}, fmt.Errorf("ID o worker inválido")
	}
	cur := s.readLease(id)
	if cur == nil {
		return Task{}, fmt.Errorf("el encargo %s no tiene lease; reclámalo primero", id)
	}
	if cur.Worker != strings.TrimSpace(worker) {
		return Task{}, fmt.Errorf("el lease de %s es de %s, no de %s", id, cur.Worker, worker)
	}
	now := s.now()
	cur.HeartbeatAt = now
	cur.ExpiresAt = now.Add(LeaseTTL)
	data, _ := json.Marshal(cur)
	if err := writeAtomic(s.path(id, ".lease.json"), data); err != nil {
		return Task{}, err
	}
	return s.stateOf(id, false)
}

// Deliver writes the result; only the lease holder, with evidence.
// A rejected delivery may be redelivered; a verified one is final.
func (s *Store) Deliver(id, worker, result string) (Task, error) {
	if !validID(id) || !validWorker(worker) {
		return Task{}, fmt.Errorf("ID o worker inválido")
	}
	t, err := s.stateOf(id, false)
	if err != nil {
		return Task{}, err
	}
	if t.State == "verificada" {
		return Task{}, fmt.Errorf("el encargo %s ya está verificado; entrega final", id)
	}
	cur := s.readLease(id)
	if cur == nil || cur.Worker != strings.TrimSpace(worker) {
		return Task{}, fmt.Errorf("solo quien reclamó %s puede entregar (lease de %q)", id, t.Worker)
	}
	if s.now().After(cur.ExpiresAt) {
		return Task{}, fmt.Errorf("el lease de %s venció; vuelve a reclamarlo antes de entregar", id)
	}
	result = strings.TrimSpace(result)
	if len(result) < MinResultBytes {
		return Task{}, fmt.Errorf("resultado demasiado corto (%d bytes, mínimo %d con evidencia)", len(result), MinResultBytes)
	}
	if len(result) > MaxResultBytes {
		return Task{}, fmt.Errorf("resultado demasiado grande (%d bytes, máximo %d)", len(result), MaxResultBytes)
	}
	if problems := contractProblems(s.Dir, result); len(problems) > 0 {
		return Task{}, fmt.Errorf("entrega rechazada por contrato chase-gembridge-v1: %s", strings.Join(problems, "; "))
	}
	if err := writeAtomic(s.path(id, ".resultado.md"), []byte(result+"\n")); err != nil {
		return Task{}, err
	}
	// A redelivery after rejection clears the old verdict so Chase
	// re-verifies fresh instead of leaving a stale rechazada.
	if t.State == "rechazada" {
		os.Remove(s.path(id, ".verificacion.md"))
	}
	return s.stateOf(id, false)
}

var (
	evidenceHeading = regexp.MustCompile(`(?im)^#{1,6}\s*(evidencia|evidence)\b`)
	noFilesDeclared = regexp.MustCompile(`(?im)^\s*archivos_tocados:\s*ninguno\s*$`)
	hashLine        = regexp.MustCompile("(?im)^\\s*[-*]?\\s*sha256:\\s*([0-9a-fA-F]{64})\\s+(\\S.*?)\\s*$")
	secretPatterns  = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"clave privada", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
		{"token GitHub", regexp.MustCompile(`\b(ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b|github_pat_[A-Za-z0-9_]{20,}`)},
		{"clave API", regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}\b|\bAKIA[0-9A-Z]{16}\b`)},
		{"bearer token", regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._-]{24,}`)},
		{"secreto asignado", regexp.MustCompile("(?i)\\b(password|passwd|api[_-]?key|secret|token)\\s*[:=]\\s*[^\\s`]{8,}")},
	}
)

// contractProblems mirrors Chase's verifier (contrato
// chase-gembridge-v1) so a bad delivery is refused at the bridge
// instead of travelling: evidence heading, SHA-256 lines verified
// against disk inside the workspace (parent of encargos/), no
// secrets (type only, never the value).
func contractProblems(dir, result string) []string {
	var problems []string
	if !evidenceHeading.MatchString(result) {
		problems = append(problems, "falta encabezado de evidencia (## Evidencia)")
	}
	for _, sp := range secretPatterns {
		if sp.re.MatchString(result) {
			problems = append(problems, "posible secreto ("+sp.name+"); retíralo")
		}
	}
	matches := hashLine.FindAllStringSubmatch(result, -1)
	if len(matches) == 0 && !noFilesDeclared.MatchString(result) {
		problems = append(problems, "evidencia sin hashes: '- sha256: <64 hex>  <ruta-relativa>' por archivo o 'archivos_tocados: ninguno'")
	}
	workspace := filepath.Dir(dir)
	wsReal, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		wsReal = workspace
	}
	for _, m := range matches {
		want, rel := strings.ToLower(m[1]), strings.TrimSpace(m[2])
		if filepath.IsAbs(rel) {
			problems = append(problems, "ruta de evidencia absoluta no permitida: "+rel)
			continue
		}
		real, err := filepath.EvalSymlinks(filepath.Join(workspace, filepath.Clean(rel)))
		if err != nil {
			problems = append(problems, "archivo de evidencia no existe en el workspace: "+rel)
			continue
		}
		if real != wsReal && !strings.HasPrefix(real, wsReal+string(filepath.Separator)) {
			problems = append(problems, "ruta de evidencia fuera del workspace: "+rel)
			continue
		}
		f, err := os.Open(real)
		if err != nil {
			problems = append(problems, "no se pudo leer el archivo de evidencia: "+rel)
			continue
		}
		h := sha256.New()
		_, copyErr := io.Copy(h, io.LimitReader(f, 64<<20+1))
		f.Close()
		if copyErr != nil || hex.EncodeToString(h.Sum(nil)) != want {
			problems = append(problems, "sha256 no coincide con el archivo en disco: "+rel)
		}
	}
	return problems
}
