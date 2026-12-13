package server

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/iglm/gembridge-companion-go/internal/batchtools"
	"github.com/iglm/gembridge-companion-go/internal/features"
	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
	"github.com/iglm/gembridge-companion-go/internal/templates"
)

func (c *Companion) hMissionTemplates(args map[string]any) (map[string]any, error) {
	all := templates.GetGenericTemplates()
	names := sortedKeys(all)
	out := []map[string]any{}
	for _, name := range names {
		t := all[name]
		entry := t.ToMap()
		entry["name"] = name
		out = append(out, entry)
	}
	return map[string]any{"templates": out}, nil
}

func (c *Companion) hMissionCreate(args map[string]any) (map[string]any, error) {
	batchID := strOr(args["batch_id"], "default")
	missionID := strVal(args["mission_id"])
	owner := strVal(args["owner"])
	var mission *missionqueue.Mission
	if templateName := strVal(args["template"]); templateName != "" {
		all := templates.GetGenericTemplates()
		t, ok := all[templateName]
		if !ok {
			return nil, fmt.Errorf("unknown template %q; available: %v", templateName, templates.ListTemplates())
		}
		mt := missionqueue.Template{TemplateID: t.TemplateID, Title: t.Title,
			ObjectiveTemplate: t.ObjectiveTemplate, RequiredParams: t.RequiredParams,
			VerificationChecks: t.VerificationChecks, DefaultOwner: t.DefaultOwner}
		params := asMap(args["parameters"])
		if params == nil {
			params = map[string]any{}
		}
		var err error
		mission, err = mt.Instantiate(missionID, batchID, params, owner, missionqueue.Lista, "")
		if err != nil {
			return nil, err
		}
	} else {
		mission = missionqueue.NewMission(missionID, batchID,
			strOr(args["template_id"], "manual"), strVal(args["title"]), strVal(args["objective"]))
		if p := asMap(args["parameters"]); p != nil {
			mission.Parameters = p
		}
		mission.Status = missionqueue.Lista
		mission.Owner = strOr(owner, "producer")
		mission.VerificationChecks = strList(args["verification_checks"])
	}
	deliverables, err := c.normalizeDeliverables(args["deliverables"], missionID, mission.Owner)
	if err != nil {
		return nil, err
	}
	mission.Deliverables = deliverables
	if err := c.applyCommonCreate(mission, args); err != nil {
		return nil, err
	}
	_, err = c.transaction(func(q *missionqueue.BatchQueue) (map[string]any, error) {
		return nil, q.AddMission(mission, true)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"mission": missionDict(mission),
		"objective_warnings": ObjectiveStyleWarnings(mission.Objective),
		"report_path":        mission.Deliverables[0]["path"]}, nil
}

func (c *Companion) hMissionList(args map[string]any) (map[string]any, error) {
	q, err := c.loadQueue()
	if err != nil {
		return nil, err
	}
	batchID := strVal(args["batch_id"])
	var wanted *missionqueue.Status
	if status := strVal(args["status"]); status != "" {
		st, ok := statusENToInternal[status]
		if !ok {
			return nil, fmt.Errorf("unknown status %q", status)
		}
		wanted = &st
	}
	// Context hygiene: bounded page with declared omission, and a
	// compact form that drops history/parameters/findings detail.
	// Counts stay exact; nothing is silently truncated.
	limit := intOr(args["limit"], 200)
	if limit < 1 {
		limit = 1
	}
	if limit > 1000 {
		limit = 1000
	}
	offset := intOr(args["offset"], 0)
	if offset < 0 {
		offset = 0
	}
	compact := boolVal(args["compact"])
	missions := []map[string]any{}
	summaries := map[string]any{}
	matched := 0
	for _, b := range sortedKeys(q.Batches) {
		if batchID != "" && b != batchID {
			continue
		}
		for _, m := range q.Batches[b] {
			if wanted == nil || m.Status == *wanted {
				matched++
				if matched <= offset || len(missions) >= limit {
					continue
				}
				if compact {
					missions = append(missions, compactMissionDict(m))
				} else {
					missions = append(missions, missionDict(m))
				}
			}
		}
		summary := q.BatchSummary(b)
		counts := map[string]any{}
		for k, v := range summary["status_counts"].(map[string]any) {
			counts[statusInternalToEN[missionqueue.Status(k)]] = v
		}
		summary["status_counts"] = counts
		delete(summary, "transition_log") // global tail, not per-list context
		summaries[b] = summary
	}
	omitted := matched - offset - len(missions)
	if omitted < 0 {
		omitted = 0
	}
	return conditionalPayload(map[string]any{
		"data_notice": dataNotice, "missions": missions,
		"batches": summaries, "mission_count": len(missions),
		"matched_total": matched, "omitted": omitted,
		"limit": limit, "offset": offset, "compact": compact}, args["known_etag"]), nil
}

// compactMissionDict is the context-light mission form: identity,
// status, owner, objective and counts. Detail stays one dossier call
// away instead of riding in every list response.
func compactMissionDict(m *missionqueue.Mission) map[string]any {
	open := 0
	for _, f := range m.Findings {
		if f["status"] == "open" {
			open++
		}
	}
	return map[string]any{
		"mission_id": m.MissionID, "batch_id": m.BatchID,
		"mission_ref": MissionRef(m.MissionID, m.BatchID),
		"title":       m.Title, "objective": m.Objective,
		"status": statusInternalToEN[m.Status], "owner": m.Owner,
		"submitted_by": m.SubmittedBy, "open_findings": open,
		"deliverables": len(m.Deliverables), "updated_at": m.UpdatedAt,
	}
}

func (c *Companion) nextReady(q *missionqueue.BatchQueue, batchID, owner string) *missionqueue.Mission {
	var candidates []*missionqueue.Mission
	for b, items := range q.Batches {
		if batchID != "" && b != batchID {
			continue
		}
		for _, m := range items {
			if m.Status != missionqueue.Lista {
				continue
			}
			if owner != "" && owner != m.Owner && owner != strVal(m.Parameters["assignee_ref"]) {
				continue
			}
			if len(c.dependenciesPending(q, m)) > 0 {
				continue
			}
			candidates = append(candidates, m)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].CreatedAt != candidates[j].CreatedAt {
			return candidates[i].CreatedAt < candidates[j].CreatedAt
		}
		if candidates[i].BatchID != candidates[j].BatchID {
			return candidates[i].BatchID < candidates[j].BatchID
		}
		return candidates[i].MissionID < candidates[j].MissionID
	})
	if len(candidates) == 0 {
		return nil
	}
	return candidates[0]
}

func (c *Companion) hMissionNext(args map[string]any) (map[string]any, error) {
	batchID := strVal(args["batch_id"])
	owner := strOr(args["owner"], strVal(args["assignee_ref"]))
	if !boolVal(args["claim"]) {
		q, err := c.loadQueue()
		if err != nil {
			return nil, err
		}
		if m := c.nextReady(q, batchID, owner); m != nil {
			return map[string]any{"data_notice": dataNotice, "mission": missionDict(m)}, nil
		}
		return map[string]any{"mission": nil, "note": "No ready mission. Create one or unblock a blocked one."}, nil
	}
	return c.transaction(func(q *missionqueue.BatchQueue) (map[string]any, error) {
		// Idempotent claim: if the response to a previous claim was lost
		// (route cut after the server committed), retrying with the same
		// operation_id returns the already-claimed mission instead of
		// silently claiming a second one. Incident 2026-12-13.
		opID := strings.TrimSpace(strVal(args["operation_id"]))
		if opID != "" {
			for _, missions := range q.Batches {
				for _, prev := range missions {
					for _, id := range prev.OperationIDs {
						if id == opID {
							return map[string]any{"data_notice": dataNotice,
								"mission": missionDict(prev), "idempotent_replay": true}, nil
						}
					}
				}
			}
		}
		// Lease recovery sweep before claiming: an in-progress mission
		// whose lease expired past grace returns to ready (or blocks
		// B-SIN-ACTIVIDAD after max attempts) instead of hanging
		// forever. Never silent: outcomes ride in the response.
		recoveries := q.RecoverExpiredLeases(time.Now().UTC(), leaseGrace, leaseMaxAttempts)
		m := c.nextReady(q, batchID, owner)
		if m == nil {
			return map[string]any{"mission": nil, "lease_recoveries": recoveries,
				"note": "No ready mission. Create one or unblock a blocked one."}, nil
		}
		if _, err := q.Transition(m.BatchID, m.MissionID, missionqueue.EnCurso, nil, nil); err != nil {
			return nil, err
		}
		if opID != "" {
			m.OperationIDs = append(m.OperationIDs, opID)
		}
		actor := strOr(args["actor"], m.Owner)
		ttl := intOr(args["ttl_seconds"], 900)
		if ttl < 60 {
			ttl = 60
		}
		if ttl > 86400 {
			ttl = 86400
		}
		m.ClaimLease = map[string]any{"owner": actor, "heartbeat_at": missionqueue.UTCNowISO(),
			"expires_at": time.Now().UTC().Add(time.Duration(ttl) * time.Second).Format(time.RFC3339Nano)}
		return map[string]any{"data_notice": dataNotice, "mission": missionDict(m),
			"lease_recoveries": recoveries}, nil
	})
}

func (c *Companion) transition(args map[string]any, target missionqueue.Status) (map[string]any, error) {
	batchID := strOr(args["batch_id"], "default")
	missionID := strVal(args["mission_id"])
	return c.transaction(func(q *missionqueue.BatchQueue) (map[string]any, error) {
		return c.transitionLocked(q, args, target, batchID, missionID)
	})
}

func (c *Companion) transitionLocked(q *missionqueue.BatchQueue, args map[string]any, target missionqueue.Status, batchID, missionID string) (map[string]any, error) {
	mission, err := q.GetMission(batchID, missionID)
	if err != nil {
		return nil, err
	}
	opID := strings.TrimSpace(strVal(args["operation_id"]))
	if opID != "" {
		for _, id := range mission.OperationIDs {
			if id == opID {
				return map[string]any{"mission": missionDict(mission), "idempotent_replay": true}, nil
			}
		}
	}
	if args["expected_revision"] != nil && intOr(args["expected_revision"], -1) != q.Revision {
		return nil, fmt.Errorf("expected_revision %v != current %d; reload and retry", args["expected_revision"], q.Revision)
	}
	if target == missionqueue.EnCurso || target == missionqueue.Terminada {
		if pending := c.dependenciesPending(q, mission); len(pending) > 0 {
			return nil, fmt.Errorf("dependencies not done: %v", pending)
		}
	}
	if target == missionqueue.EnCurso && mission.Status == missionqueue.EnVerificacion {
		verifier := strings.TrimSpace(strOr(args["verifier"], strVal(args["actor"])))
		if err := requireDistinctVerifier(mission, verifier); err != nil {
			return nil, fmt.Errorf("rejection: %w", err)
		}
		mission.ReviewRounds++
		findings, err := features.NormalizeFindings(args["findings"], mission.ReviewRounds)
		if err != nil {
			return nil, err
		}
		mission.Findings = append(mission.Findings, findings...)
	}
	if target == missionqueue.EnVerificacion {
		validation := c.validateDelivery(mission, asMap(args["result"]))
		mission.DeliveryValidation = validation
		if !boolVal(validation["ok"]) {
			return nil, fmt.Errorf("delivery gate rejected submission: %s",
				strings.Join(strList(validation["errors"]), "; "))
		}
		mission.SubmittedBy = strings.TrimSpace(strOr(args["actor"], mission.Owner))
	}
	if target == missionqueue.Terminada {
		verifier := strings.TrimSpace(strOr(args["verifier"], strVal(args["actor"])))
		if err := requireDistinctVerifier(mission, verifier); err != nil {
			return nil, err
		}
		// Re-run the evidence gate at completion against the recorded
		// result, not only at submission: a mission that entered
		// verification before this gate existed (or whose files were
		// swapped) cannot close on stale validation.
		if mission.Result != nil {
			resultMap := map[string]any{
				"report": "", "report_sha256": "",
				"test_evidence": testEvidenceMaps(mission.Result.TestEvidence)}
			if mission.Result.Report != nil {
				resultMap["report"] = *mission.Result.Report
			}
			if mission.Result.ReportSHA256 != nil {
				resultMap["report_sha256"] = *mission.Result.ReportSHA256
			}
			if recheck := c.validateDelivery(mission, resultMap); !boolVal(recheck["ok"]) {
				return nil, fmt.Errorf("evidence gate recheck failed at completion: %s",
					strings.Join(strList(recheck["errors"]), "; "))
			}
		}
		ok, errs, err := q.VerifyMission(batchID, missionID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("Mechanical verification failed: %v", errs)
		}
		var failed []map[string]any
		for _, crit := range c.evaluateCriteria(mission, strVal(args["verifier_note"])) {
			if !boolVal(crit["ok"]) {
				failed = append(failed, crit)
			}
		}
		if len(failed) > 0 {
			return nil, fmt.Errorf("acceptance criteria failed: %v", failed)
		}
		if mission.DeliveryValidation != nil {
			for _, entry := range mapList(mission.DeliveryValidation["deliverables"]) {
				p, err := c.workspacePath(strVal(entry["path"]))
				if err != nil {
					return nil, err
				}
				digest, err := features.SHA256Stream(p)
				if err != nil || digest != strVal(entry["sha256"]) {
					return nil, fmt.Errorf("evidence changed since delivery: %s; resubmit for verification", entry["path"])
				}
			}
		}
		var openBlockers []map[string]any
		for _, f := range mission.Findings {
			if f["status"] == "open" && (f["severity"] == "blocker" || f["severity"] == "major") {
				openBlockers = append(openBlockers, f)
			}
		}
		if len(openBlockers) > 0 {
			// Waiving is explicit per finding, never a generic note:
			// args.waivers = [{finding_id, reason}] must cover every
			// open blocker/major with a substantive reason, and the
			// waiver is recorded in history for audit.
			waived := map[string]string{}
			for _, w := range mapList(args["waivers"]) {
				waived[strVal(w["finding_id"])] = strings.TrimSpace(strVal(w["reason"]))
			}
			var unwaived []string
			for _, f := range openBlockers {
				if reason, ok := waived[strVal(f["id"])]; !ok || len(reason) < 20 {
					unwaived = append(unwaived, strVal(f["id"]))
				}
			}
			if len(unwaived) > 0 {
				return nil, fmt.Errorf("open blocker/major findings %v require explicit waivers [{finding_id, reason>=20 chars}]", unwaived)
			}
			for _, f := range openBlockers {
				mission.RecordEvent("finding_waived",
					fmt.Sprintf("%s waived by %s: %s", f["id"], verifier, waived[strVal(f["id"])]))
			}
		}
	}
	previous := mission.Status
	if _, err := q.Transition(batchID, missionID, target, asMap(args["blocker"]), asMap(args["result"])); err != nil {
		return nil, err
	}
	if opID != "" {
		mission.OperationIDs = append(mission.OperationIDs, opID)
	}
	var reportSHA any
	if mission.Result != nil && mission.Result.ReportSHA256 != nil {
		reportSHA = *mission.Result.ReportSHA256
	}
	var opVal any
	if opID != "" {
		opVal = opID
	}
	q.TransitionLog = append(q.TransitionLog, map[string]any{
		"timestamp": missionqueue.UTCNowISO(), "batch_id": batchID, "mission_id": missionID,
		"from": statusInternalToEN[previous], "to": statusInternalToEN[target],
		"actor":        strOr(args["actor"], strOr(args["verifier"], mission.Owner)),
		"operation_id": opVal, "report_sha256": reportSHA})
	// Bounded audit tail: full history lives per mission; the global
	// log keeps the most recent transitions so the queue file and any
	// context loading it stay proportional.
	const maxTransitionLog = 500
	if len(q.TransitionLog) > maxTransitionLog {
		q.TransitionLog = q.TransitionLog[len(q.TransitionLog)-maxTransitionLog:]
	}
	return map[string]any{"mission": missionDict(mission), "revision": q.Revision + 1}, nil
}

func (c *Companion) hMissionTransition(args map[string]any) (map[string]any, error) {
	targetName := strVal(args["target_status"])
	target, ok := statusENToInternal[targetName]
	if !ok {
		return nil, fmt.Errorf("unknown target_status %q", targetName)
	}
	return c.transition(args, target)
}

func (c *Companion) hMissionSubmitVerification(args map[string]any) (map[string]any, error) {
	if asMap(args["result"]) == nil {
		return nil, fmt.Errorf("Submitting for verification requires 'result' with diff, tests, risks and next_step (evidence is mandatory).")
	}
	return c.transition(args, missionqueue.EnVerificacion)
}

func (c *Companion) hMissionComplete(args map[string]any) (map[string]any, error) {
	return c.transition(args, missionqueue.Terminada)
}

func (c *Companion) hMissionHeartbeat(args map[string]any) (map[string]any, error) {
	actor := strings.TrimSpace(strVal(args["actor"]))
	if actor == "" {
		return nil, fmt.Errorf("heartbeat requires 'actor'")
	}
	ttl := intOr(args["ttl_seconds"], 900)
	if ttl < 60 {
		ttl = 60
	}
	if ttl > 86400 {
		ttl = 86400
	}
	return c.transaction(func(q *missionqueue.BatchQueue) (map[string]any, error) {
		batchID, mission, err := findMission(q, strVal(args["mission_id"]), strVal(args["batch_id"]))
		if err != nil {
			return nil, err
		}
		if mission.ClaimLease != nil {
			owner := strVal(mission.ClaimLease["owner"])
			expires := strVal(mission.ClaimLease["expires_at"])
			if owner != "" && owner != actor && expires > missionqueue.UTCNowISO() {
				return nil, fmt.Errorf("mission leased by %s until %s", owner, expires)
			}
		}
		mission.ClaimLease = map[string]any{"owner": actor, "heartbeat_at": missionqueue.UTCNowISO(),
			"expires_at": time.Now().UTC().Add(time.Duration(ttl) * time.Second).Format(time.RFC3339Nano)}
		// No history event per heartbeat: the lease itself is the
		// record. History is for state changes, not liveness churn.
		mission.UpdatedAt = missionqueue.UTCNowISO()
		return map[string]any{"mission_id": mission.MissionID, "batch_id": batchID,
			"claim_lease": mission.ClaimLease}, nil
	})
}

func (c *Companion) hVerificationPack(args map[string]any) (map[string]any, error) {
	q, err := c.loadQueue()
	if err != nil {
		return nil, err
	}
	batchID, mission, err := findMission(q, strVal(args["mission_id"]), strVal(args["batch_id"]))
	if err != nil {
		return nil, err
	}
	var evidence any
	if len(mission.Deliverables) > 0 {
		var paths []string
		for _, d := range mission.Deliverables {
			p, err := c.workspacePath(strVal(d["path"]))
			if err != nil {
				return nil, err
			}
			paths = append(paths, p)
		}
		evidence = batchtools.EvidencePack(paths, mission.MissionID)
	}
	open := []map[string]any{}
	for _, f := range mission.Findings {
		if f["status"] == "open" {
			open = append(open, f)
		}
	}
	return map[string]any{"mission": missionDict(mission), "batch_id": batchID,
		"dependencies_pending": c.dependenciesPending(q, mission),
		"criteria":             c.evaluateCriteria(mission, strVal(args["verifier_note"])),
		"open_findings":        open, "review_rounds": mission.ReviewRounds,
		"delivery_validation": mission.DeliveryValidation,
		"attachments":         mission.Attachments, "evidence": evidence}, nil
}

func (c *Companion) hBatchHealth(args map[string]any) (map[string]any, error) {
	q, err := c.loadQueue()
	if err != nil {
		return nil, err
	}
	batchID := strVal(args["batch_id"])
	rows := []map[string]any{}
	for _, b := range sortedKeys(q.Batches) {
		if batchID != "" && b != batchID {
			continue
		}
		for _, m := range q.Batches[b] {
			age := func(iso string) any {
				if v, ok := features.AgeSeconds(iso, nil); ok {
					return v
				}
				return nil
			}
			var blockedAge any
			if m.Blocker != nil {
				blockedAge = age(m.Blocker.Since)
			}
			open := 0
			for _, f := range m.Findings {
				if f["status"] == "open" {
					open++
				}
			}
			updatedAge, _ := features.AgeSeconds(m.UpdatedAt, nil)
			var leaseOwner, leaseExpires any
			if m.ClaimLease != nil {
				leaseOwner, leaseExpires = m.ClaimLease["owner"], m.ClaimLease["expires_at"]
			}
			rows = append(rows, map[string]any{
				"batch_id": b, "mission_id": m.MissionID, "status": statusInternalToEN[m.Status],
				"owner": m.Owner, "age_seconds": age(m.CreatedAt),
				"updated_age_seconds": age(m.UpdatedAt), "blocked_age_seconds": blockedAge,
				"review_rounds": m.ReviewRounds, "open_findings": open,
				"dependencies_pending": len(c.dependenciesPending(q, m)),
				"lease_owner":          leaseOwner, "lease_expires_at": leaseExpires,
				"stale": m.Status == missionqueue.EnCurso && updatedAge > float64(intOr(args["stale_seconds"], 86400)),
			})
		}
	}
	stale, blocked, inVerification := []string{}, []string{}, []string{}
	for _, r := range rows {
		if boolVal(r["stale"]) {
			stale = append(stale, strVal(r["mission_id"]))
		}
		if r["status"] == "blocked" {
			blocked = append(blocked, strVal(r["mission_id"]))
		}
		if r["status"] == "in-verification" {
			inVerification = append(inVerification, strVal(r["mission_id"]))
		}
	}
	return map[string]any{"missions": rows, "total": len(rows), "stale": stale,
		"blocked": blocked, "in_verification": inVerification}, nil
}

func (c *Companion) hAttachmentManifest(args map[string]any) (map[string]any, error) {
	raw := args["attachments"]
	if raw == nil {
		raw = args["paths"]
	}
	entries, err := c.normalizeAttachments(raw, strVal(args["mission_id"]))
	if err != nil {
		return nil, err
	}
	unconfirmed := []string{}
	for _, e := range entries {
		if e["preview_status"] != "confirmed" {
			unconfirmed = append(unconfirmed, strVal(e["path"]))
		}
	}
	return map[string]any{"attachments": entries, "count": len(entries),
		"ready_to_send": len(unconfirmed) == 0, "unconfirmed_preview": unconfirmed,
		"note": "fail-closed: do not send while preview is unconfirmed"}, nil
}

// sameActor compares actor identities case/space-insensitively so
// "Producer" or " producer " cannot pose as a different verifier.
// Identity is still self-declared at this layer: binding it to an
// authenticated principal belongs to GemBridge (OAuth client), and
// that limit is documented instead of papered over.
func sameActor(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) &&
		strings.TrimSpace(a) != ""
}

// requireDistinctVerifier enforces verifier != producer (owner),
// claim-lease holder and submitter.
func requireDistinctVerifier(mission *missionqueue.Mission, verifier string) error {
	if strings.TrimSpace(verifier) == "" {
		return fmt.Errorf("requires 'verifier': the producer cannot approve their own work")
	}
	if sameActor(verifier, mission.Owner) {
		return fmt.Errorf("producer '%s' cannot verify their own mission; a different verifier is required", mission.Owner)
	}
	if mission.ClaimLease != nil && sameActor(verifier, strVal(mission.ClaimLease["owner"])) {
		return fmt.Errorf("claim-lease holder '%s' cannot verify this mission; a different verifier is required", mission.ClaimLease["owner"])
	}
	if sameActor(verifier, mission.SubmittedBy) {
		return fmt.Errorf("submitter '%s' cannot verify this mission; a different verifier is required", mission.SubmittedBy)
	}
	return nil
}

func testEvidenceMaps(items []missionqueue.TestEvidence) []any {
	out := []any{}
	for _, te := range items {
		entry := map[string]any{"command": te.Command,
			"log_path": te.LogPath, "output_sha256": te.OutputSHA256}
		if te.ExitCode != nil {
			entry["exit_code"] = float64(*te.ExitCode)
		}
		out = append(out, entry)
	}
	return out
}
