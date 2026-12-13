package missionqueue

import (
	"fmt"
	"sort"
	"time"
)

// LeaseRecovery is one expired-lease sweep outcome. Recovery is never
// silent: every outcome is recorded as a mission event and returned
// to the caller so it can be surfaced (anti-noise filtered) upstream.
type LeaseRecovery struct {
	BatchID       string `json:"batch_id"`
	MissionID     string `json:"mission_id"`
	PreviousOwner string `json:"previous_owner"`
	ExpiredAt     string `json:"expired_at"`
	Attempts      int    `json:"attempts"`
	Outcome       string `json:"outcome"` // "returned-to-ready" or "blocked-no-activity"
}

// RecoverExpiredLeases returns every in-progress mission whose claim
// lease expired more than grace ago back to ready (Lista), clearing
// the lease and counting the attempt. A mission that bounces
// maxAttempts times is blocked B-SIN-ACTIVIDAD instead of looping
// forever. Missions without a parseable lease are left untouched:
// absence of evidence is not evidence of abandonment.
// Defaults: grace 5m, maxAttempts 3 when non-positive values are given.
func (q *BatchQueue) RecoverExpiredLeases(now time.Time, grace time.Duration, maxAttempts int) []LeaseRecovery {
	if grace < 0 {
		grace = 5 * time.Minute
	}
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	batches := make([]string, 0, len(q.Batches))
	for b := range q.Batches {
		batches = append(batches, b)
	}
	sort.Strings(batches)
	var out []LeaseRecovery
	for _, b := range batches {
		for _, m := range q.Batches[b] {
			if m.Status != EnCurso || m.ClaimLease == nil {
				continue
			}
			expiresRaw, _ := m.ClaimLease["expires_at"].(string)
			expires, err := time.Parse(time.RFC3339Nano, expiresRaw)
			if err != nil || !now.After(expires.Add(grace)) {
				continue
			}
			prevOwner, _ := m.ClaimLease["owner"].(string)
			m.LeaseRecoveries++
			m.ClaimLease = nil
			rec := LeaseRecovery{BatchID: b, MissionID: m.MissionID,
				PreviousOwner: prevOwner, ExpiredAt: expiresRaw,
				Attempts: m.LeaseRecoveries}
			if m.LeaseRecoveries >= maxAttempts {
				m.Status = Bloqueada
				m.Blocker = &Blocker{
					Reason: fmt.Sprintf("B-SIN-ACTIVIDAD: lease vencido %d veces (último dueño %s, venció %s)",
						m.LeaseRecoveries, prevOwner, expiresRaw),
					UnblockedBy:          "decisión humana: reasignar, dividir o cancelar la misión",
					AdvancesWhileBlocked: []string{"otras misiones de la cola"},
					Since:                UTCNowISO(),
				}
				m.RecordEvent("lease_expired_blocked", rec.Reason())
				rec.Outcome = "blocked-no-activity"
			} else {
				m.Status = Lista
				m.RecordEvent("lease_expired_recovered", fmt.Sprintf(
					"Lease de %s venció %s (+gracia %s); misión devuelta a lista, intento %d/%d",
					prevOwner, expiresRaw, grace, m.LeaseRecoveries, maxAttempts))
				rec.Outcome = "returned-to-ready"
			}
			q.TransitionLog = append(q.TransitionLog, map[string]any{
				"timestamp": UTCNowISO(), "batch_id": b, "mission_id": m.MissionID,
				"from": "in-progress", "to": map[bool]string{true: "blocked", false: "ready"}[rec.Outcome == "blocked-no-activity"],
				"actor": "lease-recovery", "operation_id": nil, "report_sha256": nil})
			out = append(out, rec)
		}
	}
	return out
}

// Reason renders the blocker reason for a blocked recovery.
func (r LeaseRecovery) Reason() string {
	return fmt.Sprintf("B-SIN-ACTIVIDAD: lease vencido %d veces (último dueño %s, venció %s)",
		r.Attempts, r.PreviousOwner, r.ExpiredAt)
}
