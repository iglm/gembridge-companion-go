package server

import (
	"context"
	"encoding/json"
	"time"

	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
	"github.com/iglm/gembridge-companion-go/internal/queuebrief"
	"github.com/iglm/gembridge-companion-go/internal/routehealth"
)

// workflow_queue_brief: the one-call summary for clients such as
// Gemini. Exact counts, compact entries, declared omission, stale
// leases, exactly one human decision, optional bounded route-health
// probe. Read-only: it never claims, transitions or sends credentials.

func (c *Companion) QueueBrief(args map[string]any) (map[string]any, error) {
	q, err := c.loadQueue()
	if err != nil {
		return nil, err
	}
	return c.queueBrief(q, args), nil
}

func (c *Companion) queueBrief(q *missionqueue.BatchQueue, args map[string]any) map[string]any {
	var missions []queuebrief.Mission
	for _, b := range sortedKeys(q.Batches) {
		for _, m := range q.Batches[b] {
			in := queuebrief.Mission{
				ID: m.MissionID, Batch: m.BatchID, Title: m.Title, Owner: m.Owner,
				Status: string(m.Status), CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
				NeedsHuman: boolVal(m.Parameters["needs_human"]),
				Verifier:   strOr(m.Parameters["verifier"], ""),
			}
			if m.Blocker != nil {
				in.BlockerReason = m.Blocker.Reason
				in.UnblockedBy = m.Blocker.UnblockedBy
			}
			if m.ClaimLease != nil {
				in.LeaseOwner = strVal(m.ClaimLease["owner"])
				in.LeaseExpiresAt = strVal(m.ClaimLease["expires_at"])
				if in.Verifier == "" && m.Status == missionqueue.EnVerificacion {
					in.Verifier = in.LeaseOwner
				}
			}
			missions = append(missions, in)
		}
	}
	now := time.Now().UTC()
	if s := strVal(args["now_iso"]); s != "" {
		if t, ok := parseISO(s); ok {
			now = t
		}
	}
	brief := queuebrief.Build(missions, queuebrief.Options{
		Now:          now,
		MaxPerStatus: clampInt(intOr(args["max_per_status"], 8), 1, 50),
		MaxBytes:     clampInt(intOr(args["max_bytes"], 12000), 2000, 60000),
	})
	raw, _ := json.Marshal(brief)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	out["data_notice"] = dataNotice
	out["read_only"] = true
	if boolVal(args["include_route_health"]) {
		url := strOr(args["route_url"], "https://gembridge.lucasmateo.cloud/mcp")
		rep := routehealth.Probe(context.Background(), url, routehealth.Options{
			Attempts: clampInt(intOr(args["route_attempts"], 2), 1, 4),
			Timeout:  time.Duration(clampInt(intOr(args["route_timeout_seconds"], 6), 1, 12)) * time.Second,
			BaseWait: time.Second,
			Jitter:   routehealth.DefaultJitter,
		})
		out["route_health"] = rep
		// Route failure outranks queue decisions: nothing else can be
		// trusted until the path answers, and re-claiming is forbidden.
		if !rep.Healthy {
			out["one_decision"] = map[string]any{
				"kind": "route-health", "mission_id": "",
				"question": "La ruta pública no responde: ¿esperamos a que se recupere o apruebas una vía alterna frontal? No reiniciar GemBridge a ciegas ni re-reclamar.",
				"options":  []string{"esperar y reintentar lecturas con backoff", "aprobar vía alterna frontal"},
				"reason":   rep.Guidance,
			}
			if brief.OneDecision != nil {
				out["queued_decisions"] = brief.QueuedDecisions + 1
			}
		}
	}
	return out
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (c *Companion) hQueueBrief(args map[string]any) (map[string]any, error) {
	return c.QueueBrief(args)
}
