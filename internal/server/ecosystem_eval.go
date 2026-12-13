package server

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/iglm/gembridge-companion-go/internal/ecosystem"
	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
)

// Operational wiring of the five ecosystem policies against the real
// queue (they were demo-only until v0.4.0). Evaluation is read-only
// unless record=true, in which case anti-noise state is persisted so
// a restart does not re-announce known facts. Lease recovery itself
// runs inside the claim transaction (hMissionNext) and via the
// ecosystem-eval CLI --apply; evaluation only reports stale leases.

const (
	leaseGrace       = 5 * time.Minute
	leaseMaxAttempts = 3
	idleThreshold    = 3 * time.Hour
)

func parseISO(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

// EvaluateEcosystem derives workers, pending verifications and the
// incoming burst from the live queue and runs all five policies.
func (c *Companion) EvaluateEcosystem(q *missionqueue.BatchQueue, now time.Time, authorized map[string]bool, record bool) (map[string]any, error) {
	lastActivity := map[string]time.Time{}
	load := map[string]int{}
	note := func(actor string, at time.Time) {
		if actor == "" {
			return
		}
		if prev, ok := lastActivity[actor]; !ok || at.After(prev) {
			lastActivity[actor] = at
		}
	}
	counts := map[string]int{}
	var pending []ecosystem.PendingVerification
	var incoming []ecosystem.Incoming
	readyByOwner := map[string]string{}
	running := 0
	staleLeases := []string{}
	for _, b := range sortedKeys(q.Batches) {
		for _, m := range q.Batches[b] {
			counts[string(m.Status)]++
			if t, ok := parseISO(m.UpdatedAt); ok {
				note(m.Owner, t)
			}
			if m.ClaimLease != nil {
				owner := strVal(m.ClaimLease["owner"])
				if t, ok := parseISO(strVal(m.ClaimLease["heartbeat_at"])); ok {
					note(owner, t)
				}
				if m.Status == missionqueue.EnCurso {
					if exp, ok := parseISO(strVal(m.ClaimLease["expires_at"])); ok && now.After(exp.Add(leaseGrace)) {
						staleLeases = append(staleLeases, m.MissionID)
					}
				}
			}
			switch m.Status {
			case missionqueue.EnCurso:
				running++
			case missionqueue.Lista:
				if _, ok := readyByOwner[m.Owner]; !ok {
					readyByOwner[m.Owner] = m.MissionID
				}
				size := strings.ToUpper(strOr(m.Parameters["size"], "M"))
				created, _ := parseISO(m.CreatedAt)
				incoming = append(incoming, ecosystem.Incoming{
					ID: m.MissionID, Size: size, ArrivedAt: created,
					NeedsHuman: boolVal(m.Parameters["needs_human"]), Description: m.Title})
			case missionqueue.EnVerificacion:
				verifier := strOr(m.Parameters["verifier"], "")
				if verifier == "" && m.ClaimLease != nil {
					verifier = strVal(m.ClaimLease["owner"])
				}
				assigned, _ := parseISO(m.UpdatedAt)
				pending = append(pending, ecosystem.PendingVerification{
					Mission: m.MissionID, Producer: m.Owner, Verifier: verifier, AssignedAt: assigned})
				if verifier != "" {
					load[verifier]++
				}
			}
		}
	}
	var workers []ecosystem.Worker
	for owner, mission := range readyByOwner {
		workers = append(workers, ecosystem.Worker{ID: owner,
			LastActivity: lastActivity[owner], ReadyMission: mission,
			Authorized: authorized[owner]})
	}
	var agents []ecosystem.AgentActivity
	for id, at := range lastActivity {
		agents = append(agents, ecosystem.AgentActivity{ID: id, LastActivity: at, Load: load[id]})
	}
	notices := ecosystem.IgnitionNotices(workers, now, idleThreshold)
	reassigned := ecosystem.ReassignStaleVerifications(pending, agents, now, idleThreshold)
	contained := ecosystem.Contain(incoming, running, 2)
	summary := fmt.Sprintf("cola: %d lista, %d en-curso, %d bloqueada, %d en-verificacion, %d terminada; leases vencidos sin recuperar: %d",
		counts[string(missionqueue.Lista)], counts[string(missionqueue.EnCurso)],
		counts[string(missionqueue.Bloqueada)], counts[string(missionqueue.EnVerificacion)],
		counts[string(missionqueue.Terminada)], len(staleLeases))
	pack := ecosystem.BuildStartupPack(
		[]string{"cola primero S/M/L, auto-avance", "verificador distinto del productor",
			"ignición honesta: nunca fingir despertar autónomo", "sin claves en chat ni en repos"},
		summary,
		[]ecosystem.Pointer{{Title: "Cola viva", Ref: c.QueuePath},
			{Title: "Companion Go", Ref: "github.com/iglm/gembridge-companion-go"}},
		40000)
	// Anti-noise over the actionable facts, persistent across restarts.
	noisePath := filepath.Join(c.StateDir, "ecosystem-noise.json")
	filter, err := ecosystem.LoadNoiseFilter(noisePath, 4*time.Hour, 22, 6)
	if err != nil {
		return nil, err
	}
	var alerts []map[string]any
	offer := func(key, hash, msg string) {
		send := filter.ShouldSend(ecosystem.Alert{Key: key, Hash: hash, Message: msg}, now)
		alerts = append(alerts, map[string]any{"key": key, "send": send, "message": msg})
	}
	for _, n := range notices {
		offer(n.DedupKey, ecosystem.HashState(n.Worker, n.Mission), n.Prompt)
	}
	for _, r := range reassigned {
		offer("verification:"+r.Mission, ecosystem.HashState(r.Mission, r.From, r.To, fmt.Sprint(r.Pending)), r.Reason)
	}
	sort.Strings(staleLeases)
	for _, id := range staleLeases {
		offer("lease-expired:"+id, ecosystem.HashState(id), "lease vencido sin recuperar: "+id)
	}
	if record {
		if err := filter.Save(noisePath); err != nil {
			return nil, err
		}
	}
	decision := ""
	if contained.Decision != nil {
		decision = contained.Decision.ID
	}
	admitted, queued := []string{}, []string{}
	for _, in := range contained.Admitted {
		admitted = append(admitted, in.ID)
	}
	for _, in := range contained.Queued {
		queued = append(queued, in.ID)
	}
	return map[string]any{
		"ignition_notices": notices, "reassignments": reassigned,
		"admitted": admitted, "queued": queued, "one_decision": decision,
		"stale_leases": staleLeases, "alerts": alerts,
		"startup_pack_bytes": pack.Bytes, "startup_pack_budget": pack.Budget,
		"startup_pack_sha256": pack.SHA256, "queue_summary": summary,
		"noise_recorded": record,
	}, nil
}

// EvaluateNow loads the queue and evaluates the five policies.
// record=true persists anti-noise state.
func (c *Companion) EvaluateNow(authorized map[string]bool, record bool) (map[string]any, error) {
	q, err := c.loadQueue()
	if err != nil {
		return nil, err
	}
	return c.EvaluateEcosystem(q, time.Now().UTC(), authorized, record)
}

// RecoverLeases runs the expired-lease sweep in one transaction.
func (c *Companion) RecoverLeases() ([]missionqueue.LeaseRecovery, error) {
	var out []missionqueue.LeaseRecovery
	_, err := c.transaction(func(q *missionqueue.BatchQueue) (map[string]any, error) {
		out = q.RecoverExpiredLeases(time.Now().UTC(), leaseGrace, leaseMaxAttempts)
		return map[string]any{}, nil
	})
	return out, err
}
