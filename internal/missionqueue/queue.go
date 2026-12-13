// Package missionqueue is a faithful Go port of the Python companion's
// mission_queue module: status machine, templates, blockers, structured
// results, batch queue, JSON persistence with schema version and revision,
// and a portable advisory file lock. Standard library only.
package missionqueue

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Status string

const (
	EnPreparacion  Status = "en-preparacion"
	Lista          Status = "lista"
	EnCurso        Status = "en-curso"
	Bloqueada      Status = "bloqueada"
	EnVerificacion Status = "en-verificacion"
	Terminada      Status = "terminada"
)

var AllStatuses = []Status{EnPreparacion, Lista, EnCurso, Bloqueada, EnVerificacion, Terminada}

var AllowedTransitions = map[Status]map[Status]bool{
	EnPreparacion:  {Lista: true, Bloqueada: true},
	Lista:          {EnCurso: true, Bloqueada: true},
	EnCurso:        {EnVerificacion: true, Bloqueada: true},
	Bloqueada:      {EnPreparacion: true, Lista: true, EnCurso: true},
	EnVerificacion: {Terminada: true, Bloqueada: true, EnCurso: true},
	Terminada:      {},
}

const SchemaVersion = 2

func UTCNowISO() string { return time.Now().UTC().Format(time.RFC3339Nano) }

var paramNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var templateRe = regexp.MustCompile(`\{\{([a-zA-Z0-9_-]+)\}\}`)

func ValidateParameterNames(params map[string]any) error {
	for k := range params {
		if !paramNameRe.MatchString(k) {
			return fmt.Errorf("Nombre de parametro invalido: '%s'", k)
		}
	}
	return nil
}

func RenderTemplateText(text string, params map[string]any) (string, error) {
	if err := ValidateParameterNames(params); err != nil {
		return "", err
	}
	var missing string
	out := templateRe.ReplaceAllStringFunc(text, func(m string) string {
		name := templateRe.FindStringSubmatch(m)[1]
		v, ok := params[name]
		if !ok {
			missing = name
			return m
		}
		return fmt.Sprint(v)
	})
	if missing != "" {
		return "", fmt.Errorf("Parametro faltante para plantilla: '%s'", missing)
	}
	return out, nil
}

// staleLockAfter bounds how long an orphaned lock (holder killed before
// unlock) can block every queue operation. Transactions here are short
// JSON load-modify-save cycles, so 60s is generous; a lock older than
// that is treated as orphaned and reclaimed once.
const staleLockAfter = 60 * time.Second

// FileLock acquires a portable advisory lock via O_EXCL spin lock with
// timeout (same semantics as the Python fallback on every platform),
// plus orphan recovery: the lock file carries an owner token, unlock
// only removes its own lock, and a lock older than staleLockAfter is
// reclaimed instead of blocking forever.
func FileLock(lockPath string, timeout time.Duration) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		return nil, err
	}
	token := fmt.Sprintf("pid=%d at=%s", os.Getpid(), UTCNowISO())
	deadline := time.Now().Add(timeout)
	reclaimed := false
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if err == nil {
			_, _ = f.WriteString(token)
			return func() {
				f.Close()
				if data, rerr := os.ReadFile(lockPath); rerr == nil && string(data) == token {
					os.Remove(lockPath)
				}
			}, nil
		}
		if !reclaimed {
			if info, serr := os.Stat(lockPath); serr == nil &&
				time.Since(info.ModTime()) > staleLockAfter {
				os.Remove(lockPath)
				reclaimed = true
				continue
			}
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("Timed out acquiring lock '%s'.", lockPath)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

type Template struct {
	TemplateID         string   `json:"template_id"`
	Title              string   `json:"title"`
	ObjectiveTemplate  string   `json:"objective_template"`
	RequiredParams     []string `json:"required_params"`
	VerificationChecks []string `json:"verification_checks"`
	DefaultOwner       string   `json:"default_owner"`
}

func (t Template) Instantiate(missionID, batchID string, params map[string]any, owner string, status Status, reopenedFrom string) (*Mission, error) {
	if err := ValidateParameterNames(params); err != nil {
		return nil, err
	}
	var missing []string
	for _, p := range t.RequiredParams {
		if v, ok := params[p]; !ok || v == nil {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("Faltan parametros obligatorios en plantilla '%s': %v", t.TemplateID, missing)
	}
	obj, err := RenderTemplateText(t.ObjectiveTemplate, params)
	if err != nil {
		return nil, err
	}
	title, err := RenderTemplateText(t.Title, params)
	if err != nil {
		return nil, err
	}
	if owner == "" {
		owner = t.DefaultOwner
	}
	if status == "" {
		status = Lista
	}
	m := NewMission(missionID, batchID, t.TemplateID, title, obj)
	m.Parameters = params
	m.Status = status
	m.Owner = owner
	m.VerificationChecks = append([]string{}, t.VerificationChecks...)
	if reopenedFrom != "" {
		m.ReopenedFrom = &reopenedFrom
		m.RecordEvent("reopened_link", fmt.Sprintf("Nueva mision enlazada desde mision terminada '%s'.", reopenedFrom))
	}
	return m, nil
}

type Blocker struct {
	Reason               string   `json:"reason"`
	UnblockedBy          string   `json:"unblocked_by"`
	AdvancesWhileBlocked []string `json:"advances_while_blocked"`
	Since                string   `json:"since"`
}

func BlockerFromMap(data map[string]any, strict bool) (*Blocker, error) {
	b := &Blocker{
		Reason:      strings.TrimSpace(str(data["reason"])),
		UnblockedBy: strings.TrimSpace(str(data["unblocked_by"])),
		Since:       str(data["since"]),
	}
	for _, x := range strList(data["advances_while_blocked"]) {
		if s := strings.TrimSpace(x); s != "" {
			b.AdvancesWhileBlocked = append(b.AdvancesWhileBlocked, s)
		}
	}
	if strict {
		if b.Reason == "" {
			return nil, fmt.Errorf("El bloqueo requiere 'reason' no vacio.")
		}
		if b.UnblockedBy == "" {
			return nil, fmt.Errorf("El bloqueo requiere 'unblocked_by' (quien desbloquea).")
		}
		if len(b.AdvancesWhileBlocked) == 0 {
			return nil, fmt.Errorf("El bloqueo requiere 'advances_while_blocked' (que si avanza).")
		}
	} else {
		if b.Reason == "" {
			b.Reason = "[sin reason registrado: bloqueo legacy por corregir]"
		}
		if b.UnblockedBy == "" {
			b.UnblockedBy = "[sin unblocked_by registrado]"
		}
		if len(b.AdvancesWhileBlocked) == 0 {
			b.AdvancesWhileBlocked = []string{"[sin advances_while_blocked registrado]"}
		}
	}
	if b.Since == "" {
		b.Since = UTCNowISO()
	}
	return b, nil
}

// TestEvidence is one executed-test record. Free-text "tests" lines are
// a claim; this is the checkable form: the exact command, its exit code
// and, when a log file is kept in the workspace, its path and SHA-256 so
// the server can re-hash the log instead of trusting the declaration.
// The companion never runs the command itself (allow_shell=false in the
// GemBridge environment): execution happens wherever the producer works,
// verification of the record happens here.
type TestEvidence struct {
	Command      string `json:"command"`
	ExitCode     *int   `json:"exit_code"`
	LogPath      string `json:"log_path,omitempty"`
	OutputSHA256 string `json:"output_sha256,omitempty"`
}

type Result struct {
	Diff         []string       `json:"diff"`
	Tests        []string       `json:"tests"`
	TestEvidence []TestEvidence `json:"test_evidence,omitempty"`
	Risks        []string       `json:"risks"`
	NextStep     string         `json:"next_step"`
	Report       *string        `json:"report"`
	ReportSHA256 *string        `json:"report_sha256"`
	RecordedAt   string         `json:"recorded_at"`
}

func cleanList(v any) []string {
	var out []string
	for _, x := range strList(v) {
		if s := strings.TrimSpace(x); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func ResultFromMap(data map[string]any) (*Result, error) {
	r := &Result{
		Diff: cleanList(data["diff"]), Tests: cleanList(data["tests"]),
		Risks: cleanList(data["risks"]), NextStep: strings.TrimSpace(str(data["next_step"])),
		RecordedAt: str(data["recorded_at"]),
	}
	if len(r.Diff) == 0 {
		return nil, fmt.Errorf("El resultado estructurado exige al menos una entrada en 'diff'.")
	}
	if len(r.Tests) == 0 {
		return nil, fmt.Errorf("El resultado estructurado exige al menos una entrada en 'tests'.")
	}
	if len(r.Risks) == 0 {
		return nil, fmt.Errorf("El resultado estructurado exige al menos una entrada en 'risks'.")
	}
	if r.NextStep == "" {
		return nil, fmt.Errorf("El resultado estructurado exige 'next_step' no vacio.")
	}
	if s := strings.TrimSpace(str(data["report"])); s != "" {
		r.Report = &s
	}
	if s := strings.ToLower(strings.TrimSpace(str(data["report_sha256"]))); s != "" {
		r.ReportSHA256 = &s
	}
	// Tolerant parse: legacy results without test_evidence still load.
	// The delivery gate (server.validateDelivery) is what requires it
	// for new submissions and completions, so old queues never brick.
	for _, item := range anyList(data["test_evidence"]) {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("result.test_evidence entries must be objects {command, exit_code, log_path?, output_sha256?}")
		}
		te := TestEvidence{
			Command:      strings.TrimSpace(str(entry["command"])),
			LogPath:      strings.TrimSpace(str(entry["log_path"])),
			OutputSHA256: strings.ToLower(strings.TrimSpace(str(entry["output_sha256"]))),
		}
		if te.Command == "" {
			return nil, fmt.Errorf("result.test_evidence entry requires non-empty 'command'")
		}
		if v, present := entry["exit_code"]; present && v != nil {
			f, isNum := v.(float64)
			if !isNum {
				return nil, fmt.Errorf("result.test_evidence exit_code must be a number")
			}
			code := int(f)
			te.ExitCode = &code
		}
		r.TestEvidence = append(r.TestEvidence, te)
	}
	if r.RecordedAt == "" {
		r.RecordedAt = UTCNowISO()
	}
	return r, nil
}

type Mission struct {
	MissionID          string           `json:"mission_id"`
	BatchID            string           `json:"batch_id"`
	TemplateID         string           `json:"template_id"`
	Title              string           `json:"title"`
	Objective          string           `json:"objective"`
	Parameters         map[string]any   `json:"parameters"`
	Status             Status           `json:"status"`
	Owner              string           `json:"owner"`
	VerificationChecks []string         `json:"verification_checks"`
	Blocker            *Blocker         `json:"blocker"`
	Result             *Result          `json:"result"`
	ReopenedFrom       *string          `json:"reopened_from"`
	Deliverables       []map[string]any `json:"deliverables"`
	DeliveryValidation map[string]any   `json:"delivery_validation"`
	Dependencies       []map[string]any `json:"dependencies"`
	AcceptanceCriteria []map[string]any `json:"acceptance_criteria"`
	Findings           []map[string]any `json:"findings"`
	ReviewRounds       int              `json:"review_rounds"`
	ClaimLease         map[string]any   `json:"claim_lease"`
	// SubmittedBy records who submitted the mission for verification so
	// completion can require verifier != owner, lease holder and
	// submitter. Additive field: old queues load with it empty.
	SubmittedBy     string           `json:"submitted_by,omitempty"`
	LeaseRecoveries int              `json:"lease_recoveries,omitempty"`
	Attachments     []map[string]any `json:"attachments"`
	ReadRoots       []string         `json:"read_roots"`
	OperationIDs    []string         `json:"operation_ids"`
	CreatedAt       string           `json:"created_at"`
	UpdatedAt       string           `json:"updated_at"`
	History         []map[string]any `json:"history"`
	HistoryDropped  int              `json:"history_dropped,omitempty"`
}

func NewMission(id, batch, templateID, title, objective string) *Mission {
	now := UTCNowISO()
	return &Mission{
		MissionID: id, BatchID: batch, TemplateID: templateID, Title: title,
		Objective: objective, Parameters: map[string]any{}, Status: EnPreparacion,
		Owner: "supervisor", VerificationChecks: []string{}, Deliverables: []map[string]any{},
		Dependencies: []map[string]any{}, AcceptanceCriteria: []map[string]any{},
		Findings: []map[string]any{}, Attachments: []map[string]any{},
		ReadRoots: []string{}, OperationIDs: []string{}, CreatedAt: now, UpdatedAt: now,
		History: []map[string]any{},
	}
}

// MaxHistoryEvents bounds per-mission history so heartbeat/lease churn
// cannot inflate the queue file and every context that loads it. The
// creation event and the most recent events are kept; dropped count is
// recorded, never silent.
const MaxHistoryEvents = 100

func (m *Mission) RecordEvent(eventType, detail string) {
	m.UpdatedAt = UTCNowISO()
	m.History = append(m.History, map[string]any{
		"timestamp": UTCNowISO(), "event": eventType,
		"status": string(m.Status), "detail": detail,
	})
	if len(m.History) > MaxHistoryEvents {
		drop := len(m.History) - MaxHistoryEvents
		kept := make([]map[string]any, 0, MaxHistoryEvents)
		kept = append(kept, m.History[0])
		kept = append(kept, m.History[1+drop:]...)
		m.History = kept
		m.HistoryDropped += drop
	}
}

func (m *Mission) ToMap() map[string]any {
	b, _ := json.Marshal(m)
	var out map[string]any
	json.Unmarshal(b, &out)
	return out
}

// MissionFromMap tolerantly loads legacy records like the Python loader.
func MissionFromMap(data map[string]any) (*Mission, error) {
	raw, _ := json.Marshal(data)
	var m Mission
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	valid := false
	for _, s := range AllStatuses {
		if m.Status == s {
			valid = true
		}
	}
	if !valid {
		return nil, fmt.Errorf("invalid status %q", m.Status)
	}
	if bm, ok := data["blocker"].(map[string]any); ok && bm != nil {
		b, err := BlockerFromMap(bm, false)
		if err != nil {
			return nil, err
		}
		m.Blocker = b
	}
	if rm, ok := data["result"].(map[string]any); ok && rm != nil {
		r, err := ResultFromMap(rm)
		if err != nil {
			return nil, err
		}
		m.Result = r
	}
	if m.Parameters == nil {
		m.Parameters = map[string]any{}
	}
	if m.Owner == "" {
		m.Owner = "supervisor"
	}
	if m.CreatedAt == "" {
		m.CreatedAt = UTCNowISO()
	}
	if m.UpdatedAt == "" {
		m.UpdatedAt = UTCNowISO()
	}
	if m.History == nil {
		m.History = []map[string]any{}
	}
	return &m, nil
}

type BatchQueue struct {
	QueueID       string                `json:"queue_id"`
	Domain        string                `json:"domain"`
	Batches       map[string][]*Mission `json:"batches"`
	SchemaVersion int                   `json:"schema_version"`
	Revision      int                   `json:"revision"`
	TransitionLog []map[string]any      `json:"transition_log"`
}

func NewBatchQueue(id, domain string) *BatchQueue {
	return &BatchQueue{QueueID: id, Domain: domain, Batches: map[string][]*Mission{},
		SchemaVersion: SchemaVersion, TransitionLog: []map[string]any{}}
}

func (q *BatchQueue) AddMission(m *Mission, recordEvent bool) error {
	for _, x := range q.Batches[m.BatchID] {
		if x.MissionID == m.MissionID {
			return fmt.Errorf("Mision duplicada '%s' en tanda '%s'.", m.MissionID, m.BatchID)
		}
	}
	if recordEvent {
		m.RecordEvent("created", fmt.Sprintf("Agregada a tanda %s en estado %s", m.BatchID, m.Status))
	}
	q.Batches[m.BatchID] = append(q.Batches[m.BatchID], m)
	return nil
}

func (q *BatchQueue) GetMission(batchID, missionID string) (*Mission, error) {
	for _, m := range q.Batches[batchID] {
		if m.MissionID == missionID {
			return m, nil
		}
	}
	return nil, fmt.Errorf("Mision '%s' no encontrada en tanda '%s'.", missionID, batchID)
}

// FindMission searches every batch (server convenience).
func (q *BatchQueue) FindMission(missionID string) (*Mission, error) {
	batches := make([]string, 0, len(q.Batches))
	for b := range q.Batches {
		batches = append(batches, b)
	}
	sort.Strings(batches)
	for _, b := range batches {
		if m, err := q.GetMission(b, missionID); err == nil {
			return m, nil
		}
	}
	return nil, fmt.Errorf("Mision '%s' no encontrada.", missionID)
}

func (q *BatchQueue) Transition(batchID, missionID string, target Status, blockerData, resultData map[string]any) (*Mission, error) {
	m, err := q.GetMission(batchID, missionID)
	if err != nil {
		return nil, err
	}
	current := m.Status
	if !AllowedTransitions[current][target] {
		return nil, fmt.Errorf("Transicion no permitida de '%s' a '%s' para '%s'.", current, target, missionID)
	}
	if target == Bloqueada {
		if blockerData == nil {
			return nil, fmt.Errorf("Pasar a 'bloqueada' exige blocker_data con reason, unblocked_by y advances_while_blocked.")
		}
		b, err := BlockerFromMap(blockerData, true)
		if err != nil {
			return nil, err
		}
		m.Blocker = b
		m.Status = Bloqueada
		m.RecordEvent("blocked", fmt.Sprintf("Bloqueada por: %s | Desbloquea: %s", b.Reason, b.UnblockedBy))
		return m, nil
	}
	if current == Bloqueada {
		m.Blocker = nil
		m.RecordEvent("unblocked", fmt.Sprintf("Desbloqueada hacia %s", target))
	}
	if target == EnVerificacion {
		if resultData == nil {
			return nil, fmt.Errorf("Pasar a 'en-verificacion' exige result_data estructurado (diff, tests, risks, next_step).")
		}
		r, err := ResultFromMap(resultData)
		if err != nil {
			return nil, err
		}
		m.Result = r
		m.Status = EnVerificacion
		m.RecordEvent("submitted_for_verification", "Resultado estructurado registrado para verificacion.")
		return m, nil
	}
	if target == Terminada {
		if m.Result == nil && resultData == nil {
			return nil, fmt.Errorf("No se puede marcar 'terminada' sin resultado estructurado (diff, tests, risks, next_step).")
		}
		if resultData != nil {
			r, err := ResultFromMap(resultData)
			if err != nil {
				return nil, err
			}
			m.Result = r
		}
		m.Status = Terminada
		m.RecordEvent("completed", "Mision verificada y marcada como terminada.")
		return m, nil
	}
	m.Status = target
	m.RecordEvent("status_change", fmt.Sprintf("Estado actualizado a %s", target))
	return m, nil
}

func (q *BatchQueue) ReopenCompleted(batchID, completedID, newID, reason, targetBatch string, overrides map[string]any, owner string, initial Status) (*Mission, error) {
	src, err := q.GetMission(batchID, completedID)
	if err != nil {
		return nil, err
	}
	if src.Status != Terminada {
		return nil, fmt.Errorf("Solo se reabren misiones en estado 'terminada'; '%s' esta en '%s'.", completedID, src.Status)
	}
	if strings.TrimSpace(reason) == "" {
		return nil, fmt.Errorf("Reabrir una mision terminada exige un motivo ('reason') no vacio.")
	}
	params := map[string]any{}
	for k, v := range src.Parameters {
		params[k] = v
	}
	if overrides != nil {
		if err := ValidateParameterNames(overrides); err != nil {
			return nil, err
		}
		for k, v := range overrides {
			params[k] = v
		}
	}
	dest := targetBatch
	if dest == "" {
		dest = batchID
	}
	if initial == "" {
		initial = Lista
	}
	if owner == "" {
		owner = src.Owner
	}
	nm := NewMission(newID, dest, src.TemplateID, src.Title, src.Objective)
	nm.Parameters = params
	nm.Status = initial
	nm.Owner = owner
	nm.VerificationChecks = append([]string{}, src.VerificationChecks...)
	nm.ReopenedFrom = &completedID
	nm.RecordEvent("reopened_from_completed", fmt.Sprintf("Enlazada desde '%s'. Motivo: %s", completedID, strings.TrimSpace(reason)))
	if err := q.AddMission(nm, true); err != nil {
		return nil, err
	}
	src.RecordEvent("spawned_follow_up", fmt.Sprintf("Generada mision enlazada '%s' en tanda '%s'.", newID, dest))
	return nm, nil
}

func (q *BatchQueue) VerifyMission(batchID, missionID string) (bool, []string, error) {
	m, err := q.GetMission(batchID, missionID)
	if err != nil {
		return false, nil, err
	}
	var errs []string
	if strings.TrimSpace(m.MissionID) == "" {
		errs = append(errs, "mission_id vacio")
	}
	if strings.TrimSpace(m.BatchID) == "" {
		errs = append(errs, "batch_id vacio")
	}
	if strings.TrimSpace(m.Objective) == "" {
		errs = append(errs, "objective vacio")
	}
	if m.Status == Bloqueada {
		if m.Blocker == nil {
			errs = append(errs, "estado bloqueada sin BlockerInfo")
		} else {
			if strings.TrimSpace(m.Blocker.Reason) == "" {
				errs = append(errs, "blocker.reason vacio")
			}
			if strings.TrimSpace(m.Blocker.UnblockedBy) == "" {
				errs = append(errs, "blocker.unblocked_by vacio")
			}
			if len(m.Blocker.AdvancesWhileBlocked) == 0 {
				errs = append(errs, "blocker.advances_while_blocked vacio")
			}
		}
	}
	if m.Status == EnVerificacion || m.Status == Terminada {
		if m.Result == nil {
			errs = append(errs, fmt.Sprintf("estado %s sin StructuredResult", m.Status))
		} else {
			if len(m.Result.Diff) == 0 {
				errs = append(errs, "result.diff vacio")
			}
			if len(m.Result.Tests) == 0 {
				errs = append(errs, "result.tests vacio")
			}
			if len(m.Result.Risks) == 0 {
				errs = append(errs, "result.risks vacio")
			}
			if strings.TrimSpace(m.Result.NextStep) == "" {
				errs = append(errs, "result.next_step vacio")
			}
			// Evidence must be bound, not just declared: a report path
			// with its SHA-256 and at least one executed test with
			// exit_code 0. Legacy missions closed before this gate are
			// flagged here (audit) instead of silently passing.
			if m.Result.Report == nil || strings.TrimSpace(*m.Result.Report) == "" {
				errs = append(errs, "result.report ausente (evidencia no enlazada)")
			}
			if m.Result.ReportSHA256 == nil || !isSHA256Hex(*m.Result.ReportSHA256) {
				errs = append(errs, "result.report_sha256 ausente o invalido")
			}
			passed := 0
			for _, te := range m.Result.TestEvidence {
				if te.ExitCode != nil && *te.ExitCode == 0 && strings.TrimSpace(te.Command) != "" {
					passed++
				}
			}
			if passed == 0 {
				errs = append(errs, "result.test_evidence sin prueba ejecutada con exit_code 0")
			}
		}
	}
	return len(errs) == 0, errs, nil
}

func (q *BatchQueue) BatchSummary(batchID string) map[string]any {
	items := q.Batches[batchID]
	counts := map[string]any{}
	for _, s := range AllStatuses {
		counts[string(s)] = 0
	}
	okCount := 0
	issues := map[string]any{}
	for _, m := range items {
		counts[string(m.Status)] = counts[string(m.Status)].(int) + 1
		ok, errs, _ := q.VerifyMission(batchID, m.MissionID)
		if ok {
			okCount++
		} else {
			issues[m.MissionID] = errs
		}
	}
	return map[string]any{
		"queue_id": q.QueueID, "domain": q.Domain, "transition_log": q.TransitionLog,
		"batch_id": batchID, "total_missions": len(items), "status_counts": counts,
		"mechanically_verified_ok": okCount, "verification_issues": issues,
	}
}

// SaveJSONUnlocked saves without taking the lock (caller holds it).
// Durability contract: the new payload is fsynced before an atomic
// rename and the directory is fsynced after it, so a crash cannot
// leave a torn or vanished queue; the previous good file is kept as
// path+".bak" for LoadJSONUnlocked recovery; Revision only advances
// once the rename has succeeded, so memory never diverges from disk
// on a failed save.
func (q *BatchQueue) SaveJSONUnlocked(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	q.SchemaVersion = SchemaVersion
	nextRevision := q.Revision + 1
	payload := map[string]any{
		"schema_version": q.SchemaVersion, "revision": nextRevision,
		"queue_id": q.QueueID, "domain": q.Domain,
		"transition_log": q.TransitionLog, "batches": q.Batches,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.tmp.%d.%d",
		filepath.Base(path), os.Getpid(), time.Now().UnixNano()))
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if prev, rerr := os.ReadFile(path); rerr == nil {
		_ = os.WriteFile(path+".bak", prev, 0o644)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	q.Revision = nextRevision
	if d, derr := os.Open(dir); derr == nil {
		_ = d.Sync()
		d.Close()
	}
	// Bound queue.json.bak-* growth (external watchdog snapshots):
	// archive the excess compressed with a verified sha256 manifest.
	// Best effort: the save already succeeded, a pruning failure must
	// never fail it or lose the live queue.
	_ = PruneQueueBackups(dir, filepath.Base(path))
	return nil
}

func (q *BatchQueue) SaveJSON(path string) error {
	unlock, err := FileLock(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock"), 5*time.Second)
	if err != nil {
		return err
	}
	defer unlock()
	return q.SaveJSONUnlocked(path)
}

func LoadJSON(path string) (*BatchQueue, error) {
	unlock, err := FileLock(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock"), 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return LoadJSONUnlocked(path)
}

// LoadJSONUnlocked loads without taking the lock (caller holds it).
func LoadJSONUnlocked(path string) (*BatchQueue, error) {
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	q, lerr := parseQueue(rawBytes)
	if lerr != nil {
		// Corrupt main file (torn write, disk fault): fall back to the
		// previous good save instead of bricking every operation. The
		// backup is at most one revision behind.
		if bak, berr := os.ReadFile(path + ".bak"); berr == nil {
			if bq, perr := parseQueue(bak); perr == nil {
				return bq, nil
			}
		}
		return nil, lerr
	}
	return q, nil
}

func parseQueue(rawBytes []byte) (*BatchQueue, error) {
	var raw map[string]any
	if err := json.Unmarshal(rawBytes, &raw); err != nil {
		return nil, fmt.Errorf("queue.json must contain a JSON object")
	}
	version := 0
	if v, ok := raw["schema_version"].(float64); ok {
		version = int(v)
	}
	if version < 0 {
		return nil, fmt.Errorf("invalid queue schema_version: %d", version)
	}
	if version > SchemaVersion {
		return nil, fmt.Errorf("queue schema_version %d is newer than supported %d; upgrade gembridge-companion", version, SchemaVersion)
	}
	q := NewBatchQueue(str(raw["queue_id"]), str(raw["domain"]))
	if v, ok := raw["revision"].(float64); ok {
		q.Revision = int(v)
	}
	for _, x := range anyList(raw["transition_log"]) {
		if m, ok := x.(map[string]any); ok {
			q.TransitionLog = append(q.TransitionLog, m)
		}
	}
	batches, _ := raw["batches"].(map[string]any)
	keys := make([]string, 0, len(batches))
	for k := range batches {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, bID := range keys {
		for _, item := range anyList(batches[bID]) {
			md, ok := item.(map[string]any)
			if !ok {
				continue
			}
			m, err := MissionFromMap(md)
			if err != nil {
				return nil, err
			}
			if err := q.AddMission(m, false); err != nil {
				return nil, err
			}
		}
	}
	return q, nil
}

var sha256HexRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// IsSHA256Hex reports whether s is a lowercase hex SHA-256 digest.
func IsSHA256Hex(s string) bool { return sha256HexRe.MatchString(s) }

func isSHA256Hex(s string) bool { return IsSHA256Hex(s) }

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func strList(v any) []string {
	if l, ok := v.([]string); ok {
		return append([]string{}, l...)
	}
	var out []string
	for _, x := range anyList(v) {
		out = append(out, str(x))
	}
	return out
}

func anyList(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return nil
}
