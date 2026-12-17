package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/iglm/gembridge-companion-go/internal/batchtools"
	"github.com/iglm/gembridge-companion-go/internal/blockerinbox"
	"github.com/iglm/gembridge-companion-go/internal/contexttools"
	"github.com/iglm/gembridge-companion-go/internal/chaseencargos"
	"github.com/iglm/gembridge-companion-go/internal/chaseparity"
	"github.com/iglm/gembridge-companion-go/internal/delegatetools"
	"github.com/iglm/gembridge-companion-go/internal/externalhands"
	"github.com/iglm/gembridge-companion-go/internal/inspectortools"
	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
	"github.com/iglm/gembridge-companion-go/internal/opspatterns"
	"github.com/iglm/gembridge-companion-go/internal/opsruntime"
	"github.com/iglm/gembridge-companion-go/internal/p1tools"
	"github.com/iglm/gembridge-companion-go/internal/packagecheck"
	"github.com/iglm/gembridge-companion-go/internal/qualitytools"
	"github.com/iglm/gembridge-companion-go/internal/quotatools"
)

// ---- quota ledger -------------------------------------------------------

func (c *Companion) quotaPath() string { return filepath.Join(c.StateDir, "quota-ledger.json") }

func (c *Companion) quotaEntries() []map[string]any {
	data, err := os.ReadFile(c.quotaPath())
	if err != nil {
		return nil
	}
	var parsed map[string]any
	if json.Unmarshal(data, &parsed) != nil {
		return nil
	}
	return mapList(parsed["entries"])
}

func (c *Companion) recordQuota(missionID, phase, category string, tokens int, measured bool) error {
	if err := os.MkdirAll(c.StateDir, 0o755); err != nil {
		return err
	}
	unlock, err := missionqueue.FileLock(filepath.Join(c.StateDir, ".quota-ledger.json.lock"), 5*time.Second)
	if err != nil {
		return err
	}
	defer unlock()
	entries := append(c.quotaEntries(), map[string]any{
		"mission_id": missionID, "phase": phase, "category": category,
		"tokens": tokens, "measured": measured, "timestamp": missionqueue.UTCNowISO()})
	if len(entries) > 5000 {
		entries = entries[len(entries)-5000:]
	}
	data, _ := json.Marshal(map[string]any{"entries": entries})
	tmp := c.quotaPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.quotaPath())
}

func toolsAsMaps() []map[string]any {
	out := []map[string]any{}
	for _, t := range Tools {
		out = append(out, map[string]any{"name": t.Name, "description": t.Description,
			"inputSchema": t.InputSchema, "access": t.Access})
	}
	return out
}

func (c *Companion) hToolProfile(args map[string]any) (map[string]any, error) {
	phase := strVal(args["phase"])
	if phase == "" && strVal(args["mission_id"]) != "" {
		q, err := c.loadQueue()
		if err != nil {
			return nil, err
		}
		_, mission, err := findMission(q, strVal(args["mission_id"]), strVal(args["batch_id"]))
		if err != nil {
			return nil, err
		}
		phase = statusToPhase[statusInternalToEN[mission.Status]]
		if phase == "" {
			phase = "admin"
		}
	}
	if phase == "" {
		phase = "admin"
	}
	profile, err := quotatools.ToolProfile(toolsAsMaps(), phase)
	if err != nil {
		return nil, err
	}
	ledger := schemaLedger()
	if len(ledger) > 8 {
		ledger = ledger[:8]
	}
	profile["top_schema_tools"] = ledger
	counts := map[string]any{"read": 0, "write": 0, "mixed": 0}
	for _, t := range Tools {
		counts[t.Access] = counts[t.Access].(int) + 1
	}
	profile["access_counts"] = counts
	return profile, nil
}

func (c *Companion) hReceipt(args map[string]any) (map[string]any, error) {
	return quotatools.Receipt(args["payload"], intOr(args["max_items"], 5), strVal(args["detail_path"])), nil
}

func (c *Companion) hQuotaInvoice(args map[string]any) (map[string]any, error) {
	missionID := strVal(args["mission_id"])
	for _, entry := range mapList(args["record"]) {
		mid := missionID
		if mid == "" {
			mid = strVal(entry["mission_id"])
		}
		if err := c.recordQuota(mid, strOr(entry["phase"], "unknown"),
			strOr(entry["category"], "manual"), intOr(entry["tokens"], 0),
			boolVal(entry["measured"])); err != nil {
			return nil, err
		}
	}
	if rec, ok := args["record"].([]any); ok {
		for _, e := range rec {
			if _, isMap := e.(map[string]any); !isMap {
				return nil, fmt.Errorf("record entries must be objects")
			}
		}
	}
	var entries []map[string]any
	for _, e := range c.quotaEntries() {
		if missionID == "" || e["mission_id"] == missionID {
			entries = append(entries, e)
		}
	}
	verified := intOr(args["verified_deliverables"], 0)
	if missionID != "" && verified == 0 {
		if q, err := c.loadQueue(); err == nil {
			if _, mission, err := findMission(q, missionID, strVal(args["batch_id"])); err == nil &&
				mission.Status == missionqueue.Terminada {
				verified = len(mission.Deliverables)
				if verified < 1 {
					verified = 1
				}
			}
		}
	}
	summary, err := quotatools.InvoiceSummary(entries, intOr(args["budget_tokens"], 0), verified)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"receipt": quotatools.Receipt(summary, 5, "")}
	for k, v := range summary {
		out[k] = v
	}
	if missionID == "" {
		out["mission_id"] = nil
	} else {
		out["mission_id"] = missionID
	}
	return out, nil
}

func (c *Companion) hMissionPreflight(args map[string]any) (map[string]any, error) {
	q, err := c.loadQueue()
	if err != nil {
		return nil, err
	}
	batchID, mission, err := findMission(q, strVal(args["mission_id"]), strVal(args["batch_id"]))
	if err != nil {
		return nil, err
	}
	checks := []map[string]any{}
	errors := []string{}
	check := func(name string, ok bool, detail, next string) {
		checks = append(checks, map[string]any{"name": name, "ok": ok, "detail": detail, "next_call": next})
		if !ok {
			errors = append(errors, name+": "+detail)
		}
	}
	check("deliverables_declared", len(mission.Deliverables) > 0,
		fmt.Sprintf("%d declared", len(mission.Deliverables)), "workflow_mission_create with deliverables")
	pending := c.dependenciesPending(q, mission)
	check("dependencies_done", len(pending) == 0, fmt.Sprintf("pending=%v", pending), "complete dependencies first")
	check("not_blocked", mission.Status != missionqueue.Bloqueada,
		statusInternalToEN[mission.Status], "workflow_blocker_inbox")
	unconfirmed := []string{}
	for _, a := range mission.Attachments {
		if a["preview_status"] != "confirmed" {
			unconfirmed = append(unconfirmed, strVal(a["path"]))
		}
	}
	check("attachments_preview_confirmed", len(unconfirmed) == 0,
		fmt.Sprintf("unconfirmed=%v", unconfirmed), "workflow_attachment_manifest")
	missing := []string{}
	for _, rel := range strList(args["source_paths"]) {
		p, err := c.workspacePath(rel)
		if err != nil {
			missing = append(missing, rel)
			continue
		}
		if _, err := os.Stat(p); err != nil {
			missing = append(missing, rel)
		}
	}
	check("sources_present", len(missing) == 0, fmt.Sprintf("missing=%v", missing), "add sources to workspace")
	ready := len(errors) == 0 && mission.Status == missionqueue.Lista
	nextCall := "wait for ready status"
	if ready {
		nextCall = "workflow_mission_next claim=true"
	} else if len(errors) > 0 {
		for _, ch := range checks {
			if !boolVal(ch["ok"]) {
				nextCall = strVal(ch["next_call"])
				break
			}
		}
	}
	return map[string]any{"mission_id": mission.MissionID, "batch_id": batchID,
		"status": statusInternalToEN[mission.Status], "ready_to_wake": ready,
		"checks": checks, "errors": errors, "next_call": nextCall,
		"receipt": quotatools.Receipt(map[string]any{"ok": ready, "errors": errors}, 5, "")}, nil
}

func (c *Companion) hMissionDossier(args map[string]any) (map[string]any, error) {
	q, err := c.loadQueue()
	if err != nil {
		return nil, err
	}
	batchID, mission, err := findMission(q, strVal(args["mission_id"]), strVal(args["batch_id"]))
	if err != nil {
		return nil, err
	}
	budget := intOr(args["token_budget"], 2000)
	if budget < 200 {
		budget = 200
	}
	if budget > 20000 {
		budget = 20000
	}
	data := missionDict(mission)
	phase := statusToPhase[strVal(data["status"])]
	if phase == "" {
		phase = "admin"
	}
	profile, err := quotatools.ToolProfile(toolsAsMaps(), phase)
	if err != nil {
		return nil, err
	}
	preflight, err := c.hMissionPreflight(map[string]any{"mission_id": mission.MissionID,
		"batch_id": batchID, "source_paths": args["source_paths"]})
	if err != nil {
		return nil, err
	}
	invoice, err := c.hQuotaInvoice(map[string]any{"mission_id": mission.MissionID, "batch_id": batchID})
	if err != nil {
		return nil, err
	}
	open := []map[string]any{}
	for _, f := range mission.Findings {
		if f["status"] == "open" && len(open) < 10 {
			open = append(open, f)
		}
	}
	dossier := map[string]any{
		"mission_id": mission.MissionID, "batch_id": batchID,
		"title": data["title"], "objective": data["objective"],
		"status": data["status"], "owner": mission.Owner, "phase": phase,
		"deliverables": mission.Deliverables, "acceptance_criteria": mission.AcceptanceCriteria,
		"dependencies_pending": c.dependenciesPending(q, mission),
		"open_findings":        open, "review_rounds": mission.ReviewRounds,
		"attachments": mission.Attachments, "tool_profile": profile,
		"preflight": preflight, "invoice": invoice,
		"session_rule": "disposable session: this dossier + workspace are the memory; do not rely on chat history",
	}
	sum := sha256.Sum256([]byte(canonicalJSON(dossier)))
	dossier["dossier_sha256"] = hex.EncodeToString(sum[:])
	dossier["tokens_est"] = estimateTokensAny(dossier)
	dossier["token_budget"] = budget
	dossier["within_budget"] = dossier["tokens_est"].(int) <= budget
	return conditionalPayload(dossier, args["known_etag"]), nil
}

// ---- state json ---------------------------------------------------------

func (c *Companion) stateJSON(name string) map[string]any {
	data, err := os.ReadFile(filepath.Join(c.StateDir, name))
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if json.Unmarshal(data, &out) != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func (c *Companion) saveStateJSON(name string, data any) error {
	if err := os.MkdirAll(c.StateDir, 0o755); err != nil {
		return err
	}
	unlock, err := missionqueue.FileLock(filepath.Join(c.StateDir, "."+name+".lock"), 5*time.Second)
	if err != nil {
		return err
	}
	defer unlock()
	b, _ := json.Marshal(data)
	tmp := filepath.Join(c.StateDir, name+".tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(c.StateDir, name))
}

func (c *Companion) hDeltaRead(args map[string]any) (map[string]any, error) {
	path, err := c.workspacePath(strVal(args["path"]))
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("file not found in workspace: %s", args["path"])
	}
	return p1tools.DeltaRead(string(data), strVal(args["path"]),
		strVal(args["known_etag"]), strList(args["known_line_hashes"]),
		intOr(args["max_changed_lines"], 200)), nil
}

func (c *Companion) hVerifyIncremental(args map[string]any) (map[string]any, error) {
	missionID := strOr(args["mission_id"], "default")
	items := []map[string]any{}
	for _, item := range mapList(args["items"]) {
		entry := map[string]any{}
		for k, v := range item {
			entry[k] = v
		}
		if strVal(entry["path"]) != "" && strVal(entry["sha256"]) == "" {
			path, err := c.workspacePath(strVal(entry["path"]))
			if err != nil {
				return nil, err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("file not found: %s", entry["path"])
			}
			sum := sha256.Sum256(data)
			entry["sha256"] = hex.EncodeToString(sum[:])
			if strVal(entry["key"]) == "" {
				entry["key"] = strVal(entry["path"])
			}
			if entry["line_hashes"] == nil {
				entry["line_hashes"] = p1tools.LineHashes(string(data))
			}
		}
		items = append(items, entry)
	}
	ledgers := c.stateJSON("verification-ledger.json")
	ledger := asMap(ledgers[missionID])
	if ledger == nil {
		ledger = map[string]any{}
	}
	result, err := p1tools.VerifyIncremental(items, ledger)
	if err != nil {
		return nil, err
	}
	ledgers[missionID] = result["ledger"]
	delete(result, "ledger")
	if err := c.saveStateJSON("verification-ledger.json", ledgers); err != nil {
		return nil, err
	}
	var errKeys []string
	for _, r := range mapList(result["results"]) {
		if boolVal(r["needs_model"]) {
			errKeys = append(errKeys, strVal(r["key"]))
		}
	}
	out := map[string]any{"mission_id": missionID,
		"receipt": quotatools.Receipt(map[string]any{
			"ok": intOr(result["pending"], 0) == 0, "errors": errKeys}, 5, "")}
	for k, v := range result {
		out[k] = v
	}
	return out, nil
}

func (c *Companion) hSessionDisposable(args map[string]any) (map[string]any, error) {
	action := strings.ToLower(strings.TrimSpace(strOr(args["action"], "start")))
	sessions := c.stateJSON("disposable-sessions.json")
	if action == "start" {
		dossier, err := c.hMissionDossier(args)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%s",
			dossier["mission_id"], dossier["dossier_sha256"], missionqueue.UTCNowISO())))
		sessionID := hex.EncodeToString(sum[:])[:16]
		ttl := intOr(args["ttl_seconds"], 7200)
		if ttl < 60 {
			ttl = 60
		}
		if ttl > 86400 {
			ttl = 86400
		}
		expires := time.Now().UTC().Add(time.Duration(ttl) * time.Second)
		sessions[sessionID] = map[string]any{
			"mission_id": dossier["mission_id"], "batch_id": dossier["batch_id"],
			"dossier_sha256": dossier["dossier_sha256"], "phase": dossier["phase"],
			"started_at": missionqueue.UTCNowISO(),
			"expires_at": expires.Format(time.RFC3339Nano), "status": "open"}
		if err := c.saveStateJSON("disposable-sessions.json", sessions); err != nil {
			return nil, err
		}
		ctx, err := p1tools.DisposableContext(dossier)
		if err != nil {
			return nil, err
		}
		return map[string]any{"session_id": sessionID, "action": "start",
			"expires_at": expires.Format(time.RFC3339Nano), "context": ctx,
			"rule": "fresh context only: stable prefix + volatile suffix; discard chat history; close the session when the mission leaves your hands"}, nil
	}
	sessionID := strVal(args["session_id"])
	session := asMap(sessions[sessionID])
	if session == nil {
		return nil, fmt.Errorf("unknown session_id: %q", sessionID)
	}
	if action == "check" {
		expires, _ := time.Parse(time.RFC3339Nano, strVal(session["expires_at"]))
		expired := !expires.After(time.Now().UTC())
		out := map[string]any{"session_id": sessionID, "expired": expired,
			"usable": session["status"] == "open" && !expired}
		for k, v := range session {
			out[k] = v
		}
		return out, nil
	}
	if action == "close" {
		session["status"] = "closed"
		session["closed_at"] = missionqueue.UTCNowISO()
		sessions[sessionID] = session
		if err := c.saveStateJSON("disposable-sessions.json", sessions); err != nil {
			return nil, err
		}
		out := map[string]any{"session_id": sessionID,
			"rule": "session discarded; state lives in queue + workspace, the next wake-up starts fresh"}
		for k, v := range session {
			out[k] = v
		}
		return out, nil
	}
	return nil, fmt.Errorf("action must be start, check or close")
}

func (c *Companion) hRetrievalIndex(args map[string]any) (map[string]any, error) {
	action := strings.ToLower(strings.TrimSpace(strOr(args["action"], "query")))
	if action == "build" {
		documents := []map[string]any{}
		for _, rel := range strList(args["paths"]) {
			path, err := c.workspacePath(rel)
			if err != nil {
				return nil, err
			}
			info, err := os.Stat(path)
			if err != nil {
				return nil, fmt.Errorf("path not found: %s", rel)
			}
			var files []string
			if info.IsDir() {
				filepath.Walk(path, func(p string, fi os.FileInfo, err error) error {
					if err == nil && !fi.IsDir() {
						lower := strings.ToLower(p)
						if strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".csv") {
							files = append(files, p)
						}
					}
					return nil
				})
				sort.Strings(files)
			} else {
				files = []string{path}
			}
			if len(files) > 500 {
				files = files[:500]
			}
			for _, f := range files {
				data, err := os.ReadFile(f)
				if err != nil {
					continue
				}
				relPath, err := filepath.Rel(c.Workspace, f)
				if err != nil || strings.HasPrefix(relPath, "..") {
					relPath = f
				}
				documents = append(documents, map[string]any{"path": relPath, "text": string(data)})
			}
		}
		if len(documents) == 0 {
			return nil, fmt.Errorf("no readable .md/.txt/.csv documents found")
		}
		index, err := p1tools.BuildIndex(documents)
		if err != nil {
			return nil, err
		}
		if err := c.saveStateJSON("retrieval-index.json", index); err != nil {
			return nil, err
		}
		return map[string]any{"action": "build", "documents": len(documents),
			"chunks": index["chunk_count"], "sources": index["sources"],
			"note": "index paid once; queries return cited paragraphs, not whole chapters"}, nil
	}
	if action == "query" {
		index := c.stateJSON("retrieval-index.json")
		if index["chunks"] == nil {
			return nil, fmt.Errorf("no index yet; call action=build first")
		}
		stale := []string{}
		for rel, digest := range asMap(index["sources"]) {
			var current string
			if p, err := c.workspacePath(rel); err == nil {
				if data, err := os.ReadFile(p); err == nil {
					sum := sha256.Sum256(data)
					current = hex.EncodeToString(sum[:])
				}
			}
			if current != strVal(digest) {
				stale = append(stale, rel)
			}
		}
		sort.Strings(stale)
		result, err := p1tools.QueryIndex(index, strVal(args["query"]), intOr(args["top_k"], 3))
		if err != nil {
			return nil, err
		}
		result["stale_sources"] = stale
		if len(stale) > 0 {
			result["warning"] = "sources changed since build; rebuild before trusting citations"
		}
		return result, nil
	}
	return nil, fmt.Errorf("action must be build or query")
}

func (c *Companion) hRoutePhase(args map[string]any) (map[string]any, error) {
	return p1tools.RoutePhase(strVal(args["task_kind"]), strVal(args["phase"]),
		boolVal(args["sensitive"]), intOr(args["failures"], 0))
}

func (c *Companion) hQuotaCalendar(args map[string]any) (map[string]any, error) {
	return p1tools.QuotaCalendar(mapList(args["pools"]), time.Now().UTC())
}

func (c *Companion) hWatchdogDecision(args map[string]any) (map[string]any, error) {
	maxRestarts := 3
	if args["max_restarts"] != nil {
		maxRestarts = intOr(args["max_restarts"], 3)
	}
	return opspatterns.WatchdogDecision(intOr(args["consecutive_failures"], 0),
		intOr(args["restarts_used"], 0), maxRestarts,
		intOr(args["base_backoff_seconds"], 5), intOr(args["max_backoff_seconds"], 300),
		intOr(args["failure_threshold"], 3))
}

func (c *Companion) hQuotaReadiness(args map[string]any) (map[string]any, error) {
	if workers := mapList(args["workers"]); len(workers) > 0 {
		out, err := opspatterns.QuotaReadiness(workers)
		if err != nil {
			return nil, err
		}
		out["source"] = "caller"
		return out, nil
	}
	clock, err := opsruntime.ParseClock(strVal(args["now_iso"]), nil)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(c.quotaPath())
	if err != nil {
		return nil, fmt.Errorf("no quota ledger yet; no live data")
	}
	var parsed map[string]any
	if json.Unmarshal(data, &parsed) != nil {
		return nil, fmt.Errorf("quota ledger is corrupt JSON")
	}
	entriesRaw, ok := parsed["entries"].([]any)
	if !ok {
		return nil, fmt.Errorf("quota ledger has no entries list")
	}
	entries := mapList(entriesRaw)
	budgets := asMap(args["budgets"])
	if budgets == nil {
		budgets = map[string]any{}
	}
	if len(budgets) == 0 && args["budget_tokens"] != nil {
		for _, e := range entries {
			if strVal(e["mission_id"]) != "" {
				budgets[strVal(e["mission_id"])] = args["budget_tokens"]
			}
		}
	}
	var maxAge *int
	if args["max_data_age_seconds"] != nil {
		v := intOr(args["max_data_age_seconds"], 0)
		maxAge = &v
	}
	return opsruntime.LiveQuotaReadiness(entries, budgets, intOr(args["reserve_tokens"], 0),
		clock["now"].(time.Time), maxAge)
}

func (c *Companion) hDeliveryReceipt(args map[string]any) (map[string]any, error) {
	action := strings.ToLower(strings.TrimSpace(strOr(args["action"], "build")))
	receiptsPath := filepath.Join(c.StateDir, "delivery-receipts.jsonl")
	switch action {
	case "verify":
		receipt := asMap(args["receipt"])
		if receipt == nil {
			receipt = map[string]any{}
		}
		return opspatterns.VerifyDeliveryReceipt(receipt)
	case "list":
		return opsruntime.ListDeliveryReceipts(receiptsPath, strVal(args["mission_id"]))
	case "build":
		receipt, err := opspatterns.DeliveryReceipt(strVal(args["mission_id"]),
			strVal(args["producer"]), strVal(args["verifier"]), strVal(args["verdict"]),
			strList(args["evidence_sha256"]), strVal(args["notes"]))
		if err != nil {
			return nil, err
		}
		persist, ok := args["persist"].(bool)
		if _, present := args["persist"]; present && !ok {
			return nil, fmt.Errorf("persist must be a boolean")
		}
		if persist {
			clock, err := opsruntime.ParseClock(strVal(args["now_iso"]), nil)
			if err != nil {
				return nil, err
			}
			extra, err := opsruntime.PersistDeliveryReceipt(receiptsPath, receipt, strVal(clock["now_iso"]))
			if err != nil {
				return nil, err
			}
			for k, v := range extra {
				receipt[k] = v
			}
		}
		return receipt, nil
	}
	return nil, fmt.Errorf("action must be build, verify or list")
}

func (c *Companion) hOpsObserve(args map[string]any) (map[string]any, error) {
	persist, ok := args["persist"].(bool)
	if _, present := args["persist"]; present && !ok {
		return nil, fmt.Errorf("persist must be a boolean")
	}
	clock, err := opsruntime.ParseClock(strVal(args["now_iso"]), nil)
	if err != nil {
		return nil, err
	}
	staleAfter := 3600
	if args["stale_after_seconds"] != nil {
		staleAfter = intOr(args["stale_after_seconds"], 3600)
	}
	q, err := c.loadQueue()
	if err != nil {
		return nil, err
	}
	missions := []map[string]any{}
	for _, b := range sortedKeys(q.Batches) {
		for _, m := range q.Batches[b] {
			missions = append(missions, missionDict(m))
		}
	}
	observation, err := opsruntime.ObserveMissions(missions, clock["now"].(time.Time), staleAfter)
	if err != nil {
		return nil, err
	}
	observationsPath := filepath.Join(c.StateDir, "ops-observations.jsonl")
	records, err := opsruntime.ReadRecords(observationsPath)
	if err != nil {
		return nil, err
	}
	prior := opsruntime.TrailingUnhealthy(records)
	maxRestarts := 3
	if args["max_restarts"] != nil {
		maxRestarts = intOr(args["max_restarts"], 3)
	}
	watchdog, err := opsruntime.WatchdogDryRun(boolVal(observation["healthy"]), prior,
		intOr(args["restarts_used"], 0), maxRestarts,
		intOr(args["base_backoff_seconds"], 5), intOr(args["max_backoff_seconds"], 300),
		intOr(args["failure_threshold"], 3))
	if err != nil {
		return nil, err
	}
	ecosystemEval, err := c.EvaluateEcosystem(q, clock["now"].(time.Time), nil, persist)
	if err != nil {
		return nil, err
	}
	result := map[string]any{
		"observed_at": clock["now_iso"], "clock_source": clock["clock_source"],
		"healthy": observation["healthy"], "missions_total": observation["missions_total"],
		"active": observation["active"], "stalled": observation["stalled"],
		"stalled_count": observation["stalled_count"], "missions": observation["missions"],
		"watchdog": watchdog, "persisted": false, "ecosystem": ecosystemEval,
	}
	if persist {
		record, err := opsruntime.AppendRecord(observationsPath, "observation", map[string]any{
			"healthy": result["healthy"], "stalled": result["stalled"],
			"stalled_count": result["stalled_count"], "missions_total": result["missions_total"],
			"watchdog_action": watchdog["action"], "watchdog_mode": "dry-run",
			"executed": false}, strVal(clock["now_iso"]))
		if err != nil {
			return nil, err
		}
		result["persisted"] = true
		result["observation_seq"] = record["seq"]
		result["observation_record_sha256"] = record["record_sha256"]
	}
	return result, nil
}

func (c *Companion) hSelfUpdateCheck(args map[string]any) (map[string]any, error) {
	return opspatterns.SelfUpdateCheck(strVal(args["current_version"]),
		strVal(args["candidate_version"]), strVal(args["expected_sha256"]),
		strVal(args["actual_sha256"]), boolVal(args["signature_present"]),
		boolVal(args["approved"]))
}

// ---- inbox / context / quality / batch / inspector ----------------------

func (c *Companion) hBlockerInbox(args map[string]any) (map[string]any, error) {
	q, err := c.loadQueue()
	if err != nil {
		return nil, err
	}
	// Snapshot map in the Python queue.json shape.
	batches := map[string]any{}
	for b, items := range q.Batches {
		list := []any{}
		for _, m := range items {
			list = append(list, m.ToMap())
		}
		batches[b] = list
	}
	inbox := blockerinbox.BuildBlockerInbox(map[string]any{"batches": batches}, time.Now().UTC())
	if args["format"] == "markdown" {
		return map[string]any{"markdown": blockerinbox.RenderBlockerInboxMarkdown(inbox),
			"blocked_total": inbox["blocked_total"]}, nil
	}
	return inbox, nil
}

func (c *Companion) hSessionResume(args map[string]any) (map[string]any, error) {
	memoryPath := ""
	if memory := strVal(args["memory_json"]); memory != "" {
		p, err := c.workspacePath(memory)
		if err != nil {
			return nil, err
		}
		memoryPath = p
	}
	queuePath := ""
	if _, err := os.Stat(c.QueuePath); err == nil {
		queuePath = c.QueuePath
	}
	resume := contexttools.BuildResumeCards(queuePath, memoryPath, 0)
	resume["opening_brief"] = contexttools.OpeningBriefText(resume)
	if byStatus := asMap(resume["by_status"]); byStatus != nil {
		converted := map[string]any{}
		for k, v := range byStatus {
			if en, ok := statusInternalToEN[missionqueue.Status(k)]; ok {
				converted[en] = v
			} else {
				converted[k] = v
			}
		}
		resume["by_status"] = converted
	}
	return resume, nil
}

func (c *Companion) hContextSelect(args map[string]any) (map[string]any, error) {
	root, err := c.workspacePath(strVal(args["root"]))
	if err != nil {
		return nil, err
	}
	selection := contexttools.SelectContext(root, strVal(args["query"]),
		intOr(args["token_budget"], 8000), strList(args["pinned"]))
	if args["format"] == "markdown" {
		selection["markdown"] = contexttools.RenderSelectionMarkdown(selection)
	}
	return selection, nil
}

func (c *Companion) hCheckpointCreate(args map[string]any) (map[string]any, error) {
	root, err := c.workspacePath(strVal(args["root"]))
	if err != nil {
		return nil, err
	}
	return contexttools.CreateCheckpoint(root, strList(args["paths"]), strVal(args["label"]))
}

func (c *Companion) hCheckpointDiff(args map[string]any) (map[string]any, error) {
	root, err := c.workspacePath(strVal(args["root"]))
	if err != nil {
		return nil, err
	}
	diff, err := contexttools.DiffCheckpoint(root, strVal(args["checkpoint_id"]))
	if err != nil {
		return nil, err
	}
	return map[string]any{"diff": diff}, nil
}

func (c *Companion) hCheckpointRollback(args map[string]any) (map[string]any, error) {
	if root := strVal(args["root"]); strings.Contains(root, ":") {
		alias, _, _ := strings.Cut(root, ":")
		if _, ok := c.ReadRoots[alias]; ok {
			return nil, fmt.Errorf("read-only roots cannot be rolled back or written")
		}
	}
	root, err := c.workspacePath(strVal(args["root"]))
	if err != nil {
		return nil, err
	}
	var paths []string
	if args["paths"] != nil {
		paths = strList(args["paths"])
	}
	return contexttools.Rollback(root, strVal(args["checkpoint_id"]), paths)
}

func (c *Companion) hCSVProfile(args map[string]any) (map[string]any, error) {
	path, err := c.workspacePath(strVal(args["path"]))
	if err != nil {
		return nil, err
	}
	return contexttools.ProfileCSV(path, intOr(args["sample_rows"], 3))
}

func (c *Companion) hPrivacyGuard(args map[string]any) (map[string]any, error) {
	paths, err := c.paths(args["paths"], []string{"."})
	if err != nil {
		return nil, err
	}
	return qualitytools.PrivacyGuard(paths, strList(args["denylist"])), nil
}

func (c *Companion) hCSVSchemaValidate(args map[string]any) (map[string]any, error) {
	path, err := c.workspacePath(strVal(args["path"]))
	if err != nil {
		return nil, err
	}
	return qualitytools.CSVSchemaValidate(path, strList(args["required_columns"]),
		strList(args["numeric_columns"]), strVal(args["status_column"]),
		strVal(args["source_column"]))
}

func (c *Companion) hClaimLedgerAudit(args map[string]any) (map[string]any, error) {
	path, err := c.workspacePath(strVal(args["path"]))
	if err != nil {
		return nil, err
	}
	ledger, err := c.workspacePath(strVal(args["ledger_path"]))
	if err != nil {
		return nil, err
	}
	return qualitytools.ClaimLedgerAudit(path, ledger)
}

func (c *Companion) hClaimsValidate(args map[string]any) (map[string]any, error) {
	path, err := c.workspacePath(strVal(args["path"]))
	if err != nil {
		return nil, err
	}
	return batchtools.ClaimsValidate(path, c.Workspace)
}

func (c *Companion) hEvidencePack(args map[string]any) (map[string]any, error) {
	paths, err := c.paths(args["paths"], nil)
	if err != nil {
		return nil, err
	}
	return batchtools.EvidencePack(paths, strVal(args["mission_id"])), nil
}

func toolNames() []string {
	names := []string{}
	for _, t := range Tools {
		names = append(names, t.Name)
	}
	return names
}

func (c *Companion) hPromptRender(args map[string]any) (map[string]any, error) {
	if strVal(args["objective"]) != "" || strVal(args["role"]) != "" {
		return batchtools.PromptRenderGeneric(batchtools.PromptRenderGenericOptions{
			ToolNames: toolNames(), Role: strOr(args["role"], "producer"),
			Objective: strVal(args["objective"]), MissionID: strVal(args["mission_id"]),
			ReportPath: strVal(args["report_path"]), Verifier: strOr(args["verifier"], "verifier"),
			ToolPrefix: strOr(args["tool_prefix"], "workflow__")}), nil
	}
	return batchtools.PromptRender(batchtools.PromptRenderOptions{
		ToolNames: toolNames(), ChapterPath: strVal(args["chapter_path"]),
		BookTitle: strVal(args["book_title"]), ChapterTitle: strVal(args["chapter_title"]),
		Verifier:  strOr(args["verifier"], "verifier"),
		OutputDir: strOr(args["output_dir"], "mision-tanda"),
		Author:    strVal(args["author"]), ToolPrefix: strOr(args["tool_prefix"], "workflow__")}), nil
}

func (c *Companion) hLinkIntegrity(args map[string]any) (map[string]any, error) {
	paths, err := c.paths(args["paths"], nil)
	if err != nil {
		return nil, err
	}
	return inspectortools.LinkIntegrityCheck(paths), nil
}

func (c *Companion) hDOISyntax(args map[string]any) (map[string]any, error) {
	paths, err := c.paths(args["paths"], nil)
	if err != nil {
		return nil, err
	}
	return inspectortools.DOISyntaxCheck(paths), nil
}

func (c *Companion) hDecimalLocale(args map[string]any) (map[string]any, error) {
	paths, err := c.paths(args["paths"], nil)
	if err != nil {
		return nil, err
	}
	return inspectortools.DecimalLocaleGuard(paths), nil
}

// ---- delegation ---------------------------------------------------------

func (c *Companion) hDelegatePrepare(args map[string]any) (map[string]any, error) {
	batchID := strOr(args["batch_id"], "delegated")
	missionID := strVal(args["mission_id"])
	built, err := delegatetools.BuildDelegation(delegatetools.BuildDelegationOptions{
		MissionID: missionID, BatchID: batchID, Title: strVal(args["title"]),
		Objective: strVal(args["objective"]), Worker: strVal(args["worker"]),
		Verifier: strVal(args["verifier"]), Host: strOr(args["host"], "host"),
		ContextRefs: strList(args["context_refs"]), Constraints: strList(args["constraints"]),
		AcceptanceChecks: strList(args["acceptance_checks"]),
		MaxReportBytes:   args["max_report_bytes"],
		ToolPrefix:       strOr(args["tool_prefix"], "workflow__"),
		ReportPath:       defaultReportPath(missionID, strOr(args["worker"], "worker")),
	})
	if err != nil {
		return nil, err
	}
	meta := asMap(built["meta"])
	mission := missionqueue.NewMission(missionID, batchID, "delegate-zero-wait",
		strVal(args["title"]), strVal(args["objective"]))
	mission.Parameters = map[string]any{"delegation": meta}
	mission.Status = missionqueue.Lista
	mission.Owner = strVal(meta["worker"])
	mission.VerificationChecks = strList(meta["acceptance_checks"])
	deliverables, err := c.normalizeDeliverables(args["deliverables"], missionID, mission.Owner)
	if err != nil {
		return nil, err
	}
	mission.Deliverables = deliverables
	if err := c.applyCommonCreate(mission, args); err != nil {
		return nil, err
	}
	if _, err := c.transaction(func(q *missionqueue.BatchQueue) (map[string]any, error) {
		return nil, q.AddMission(mission, true)
	}); err != nil {
		return nil, err
	}
	return map[string]any{"mission_id": missionID, "batch_id": batchID,
		"report_path": mission.Deliverables[0]["path"], "status": "ready",
		"worker": meta["worker"], "verifier": meta["verifier"],
		"dispatch_prompt": built["dispatch_prompt"], "wait_policy": built["wait_policy"]}, nil
}

func (c *Companion) hDelegateStatus(args map[string]any) (map[string]any, error) {
	q, err := c.loadQueue()
	if err != nil {
		return nil, err
	}
	_, mission, err := findMission(q, strVal(args["mission_id"]), strVal(args["batch_id"]))
	if err != nil {
		return nil, err
	}
	return delegatetools.CompactStatus(missionDict(mission)), nil
}

func (c *Companion) hDelegateReport(args map[string]any) (map[string]any, error) {
	return c.transaction(func(q *missionqueue.BatchQueue) (map[string]any, error) {
		batchID, mission, err := findMission(q, strVal(args["mission_id"]), strVal(args["batch_id"]))
		if err != nil {
			return nil, err
		}
		meta := asMap(mission.Parameters["delegation"])
		if meta == nil {
			return nil, fmt.Errorf("mission was not created by workflow_delegate_prepare; use workflow_mission_submit_verification instead")
		}
		report, err := delegatetools.ValidateDelegateReport(args["report"], intOr(meta["max_report_bytes"], 0))
		if err != nil {
			return nil, err
		}
		if mission.Status == missionqueue.Lista {
			if _, err := q.Transition(batchID, mission.MissionID, missionqueue.EnCurso, nil, nil); err != nil {
				return nil, err
			}
		}
		if mission.Status != missionqueue.EnCurso {
			return nil, fmt.Errorf("delegate report requires ready/in-progress mission; current status is %s",
				statusInternalToEN[mission.Status])
		}
		mission.Parameters["delegate_report"] = map[string]any{
			"bytes": report["_bytes"], "sha256": report["_sha256"],
			"summary": report["summary"], "files_changed": report["files_changed"]}
		if report["outcome"] == "blocked" {
			if _, err := q.Transition(batchID, mission.MissionID, missionqueue.Bloqueada,
				asMap(report["blocker"]), nil); err != nil {
				return nil, err
			}
			out := delegatetools.CompactStatus(missionDict(mission))
			out["accepted"] = true
			return out, nil
		}
		resultData := map[string]any{"diff": report["diff"], "tests": report["tests"],
			"risks": report["risks"], "next_step": report["next_step"],
			"report": report["report"], "report_sha256": report["report_sha256"],
			"test_evidence": report["test_evidence"]}
		validation := c.validateDelivery(mission, resultData)
		mission.DeliveryValidation = validation
		if !boolVal(validation["ok"]) {
			return nil, fmt.Errorf("delivery gate rejected delegate report: %s",
				strings.Join(strList(validation["errors"]), "; "))
		}
		mission.SubmittedBy = mission.Owner
		if _, err := q.Transition(batchID, mission.MissionID, missionqueue.EnVerificacion, nil, resultData); err != nil {
			return nil, err
		}
		out := delegatetools.CompactStatus(missionDict(mission))
		out["accepted"] = true
		out["review_prompt"] = delegatetools.ReviewPrompt(mission.MissionID, batchID, meta, report)
		return out, nil
	})
}

// hPackagePreflight validates package metadata on the server side and
// reports which device checks are still owed on the final device. It
// installs and controls nothing.
func (c *Companion) hPackagePreflight(args map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	var in packagecheck.Input
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("invalid package preflight input: %w", err)
	}
	res := packagecheck.Validate(in)
	out, err := json.Marshal(res)
	if err != nil {
		return nil, err
	}
	var payload map[string]any
	if err := json.Unmarshal(out, &payload); err != nil {
		return nil, err
	}
	payload["required_assets"] = packagecheck.RequiredAssets(res.Platform)
	payload["required_device_checks"] = packagecheck.RequiredDeviceChecks(res.Platform)
	payload["note"] = "server validates metadata only; device checks run on the final Xbox/Windows/Android device and return with evidence hashes"
	return payload, nil
}

// Handlers maps every workflow_* tool name to its implementation.
func (c *Companion) Handlers() map[string]Handler {
	return map[string]Handler{
		"workflow_mission_templates":           c.hMissionTemplates,
		"workflow_mission_create":              c.hMissionCreate,
		"workflow_mission_list":                c.hMissionList,
		"workflow_mission_next":                c.hMissionNext,
		"workflow_mission_transition":          c.hMissionTransition,
		"workflow_mission_submit_verification": c.hMissionSubmitVerification,
		"workflow_mission_complete":            c.hMissionComplete,
		"workflow_blocker_inbox":               c.hBlockerInbox,
		"workflow_session_resume":              c.hSessionResume,
		"workflow_context_select":              c.hContextSelect,
		"workflow_checkpoint_create":           c.hCheckpointCreate,
		"workflow_checkpoint_diff":             c.hCheckpointDiff,
		"workflow_checkpoint_rollback":         c.hCheckpointRollback,
		"workflow_csv_profile":                 c.hCSVProfile,
		"workflow_privacy_guard":               c.hPrivacyGuard,
		"workflow_csv_schema_validate":         c.hCSVSchemaValidate,
		"workflow_claim_ledger_audit":          c.hClaimLedgerAudit,
		"workflow_claims_validate":             c.hClaimsValidate,
		"workflow_evidence_pack":               c.hEvidencePack,
		"workflow_prompt_render":               c.hPromptRender,
		"workflow_link_integrity_check":        c.hLinkIntegrity,
		"workflow_doi_syntax_check":            c.hDOISyntax,
		"workflow_decimal_locale_guard":        c.hDecimalLocale,
		"workflow_delegate_prepare":            c.hDelegatePrepare,
		"workflow_delegate_status":             c.hDelegateStatus,
		"workflow_delegate_report":             c.hDelegateReport,
		"workflow_verification_pack":           c.hVerificationPack,
		"workflow_batch_health":                c.hBatchHealth,
		"workflow_attachment_manifest":         c.hAttachmentManifest,
		"workflow_mission_heartbeat":           c.hMissionHeartbeat,
		"workflow_tool_profile":                c.hToolProfile,
		"workflow_receipt":                     c.hReceipt,
		"workflow_quota_invoice":               c.hQuotaInvoice,
		"workflow_mission_preflight":           c.hMissionPreflight,
		"workflow_mission_dossier":             c.hMissionDossier,
		"workflow_delta_read":                  c.hDeltaRead,
		"workflow_verify_incremental":          c.hVerifyIncremental,
		"workflow_session_disposable":          c.hSessionDisposable,
		"workflow_retrieval_index":             c.hRetrievalIndex,
		"workflow_route_phase":                 c.hRoutePhase,
		"workflow_quota_calendar":              c.hQuotaCalendar,
		"workflow_watchdog_decision":           c.hWatchdogDecision,
		"workflow_quota_readiness":             c.hQuotaReadiness,
		"workflow_delivery_receipt":            c.hDeliveryReceipt,
		"workflow_ops_observe":                 c.hOpsObserve,
		"workflow_self_update_check":           c.hSelfUpdateCheck,
		"workflow_queue_brief":                 c.hQueueBrief,
		"workflow_package_preflight":           c.hPackagePreflight,
		"workflow_external_hands":              c.hExternalHands,
		"workflow_chase_encargos":              c.hChaseEncargos,
		"workflow_chase_parity":                c.hChaseParity,
	}
}

// hExternalHands: bounded read-only external hands. File inspection is
// confined to the workspace/read roots; network/web actions reject
// private destinations. No shell, cookies, credentials or writes, and
// OAuth/pairing state is never touched.
func (c *Companion) hExternalHands(args map[string]any) (map[string]any, error) {
	action := strings.ToLower(strings.TrimSpace(strOr(args["action"], "capabilities")))
	switch action {
	case "capabilities":
		return externalhands.Capabilities(), nil
	case "inspect_file":
		raw := strVal(args["path"])
		if strings.TrimSpace(raw) == "" {
			return nil, fmt.Errorf("path is required for inspect_file")
		}
		resolved, err := c.workspacePath(raw)
		if err != nil {
			return nil, err
		}
		root := c.Workspace
		if alias, _, ok := strings.Cut(raw, ":"); ok {
			if base, exists := c.ReadRoots[alias]; exists {
				root = base
			}
		}
		return externalhands.InspectFile(root, resolved)
	case "network_diagnose":
		return externalhands.NetworkDiagnose(strVal(args["url"]))
	case "web_read":
		return externalhands.WebRead(strVal(args["url"]))
	default:
		return nil, fmt.Errorf("action must be capabilities, inspect_file, network_diagnose or web_read")
	}
}

// hChaseEncargos: live wire for Chase assignments. The encargos dir
// lives inside the GemBridge workspace (CHASE_SHARED_DIR on the Chase
// side points at the same folder). No shell, no paths from the caller.
func (c *Companion) hChaseEncargos(args map[string]any) (map[string]any, error) {
	store := &chaseencargos.Store{Dir: filepath.Join(c.Workspace, "encargos")}
	action := strings.ToLower(strings.TrimSpace(strOr(args["action"], "list")))
	switch action {
	case "list":
		limit := 20
		if f, ok := args["limit"].(float64); ok && f > 0 {
			limit = int(f)
		}
		onlyPending, _ := args["only_pending"].(bool)
		tasks, err := store.List(onlyPending, limit)
		if err != nil {
			return nil, err
		}
		return map[string]any{"encargos": tasks, "total": len(tasks),
			"siguiente": "reclama con action=claim id=<ENC-...> worker=gemini; entrega con action=deliver y sección de evidencia"}, nil
	case "status":
		t, err := store.Status(strVal(args["id"]))
		if err != nil {
			return nil, err
		}
		return map[string]any{"encargo": t}, nil
	case "claim":
		t, err := store.Claim(strVal(args["id"]), strOr(args["worker"], "gemini"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"encargo": t, "siguiente": "heartbeat cada 10 min; entrega resultado con evidencia"}, nil
	case "heartbeat":
		t, err := store.Heartbeat(strVal(args["id"]), strOr(args["worker"], "gemini"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"encargo": t}, nil
	case "deliver":
		t, err := store.Deliver(strVal(args["id"]), strOr(args["worker"], "gemini"), strVal(args["result"]))
		if err != nil {
			return nil, err
		}
		return map[string]any{"encargo": t, "siguiente": "Chase verifica mecánicamente; productor != verificador"}, nil
	}
	return nil, fmt.Errorf("action must be list, status, claim, heartbeat or deliver")
}

// hChaseParity: read-only Chase parity planning/verification. No shell,
// network, secrets or writes; execution stays in Chase.
func (c *Companion) hChaseParity(args map[string]any) (map[string]any, error) {
	action := strings.ToLower(strings.TrimSpace(strOr(args["action"], "capabilities")))
	ram, _ := args["ram_gb"].(float64)
	switch action {
	case "capabilities":
		return chaseparity.Capabilities(), nil
	case "swarm_plan":
		return chaseparity.SwarmPlan(strList(args["tasks"]), ram)
	case "filita_plan":
		return chaseparity.FilitaPlan(strList(args["tasks"]), strVal(args["current"]))
	case "local_model":
		return chaseparity.LocalModelAdvice(ram)
	case "auxiliaries":
		return chaseparity.Auxiliaries(), nil
	case "chainlog_verify":
		return chaseparity.ChainlogVerify(strList(args["lines"]))
	case "panel_llm":
		return chaseparity.PanelLLM(), nil
	case "reasoning_format":
		return chaseparity.ReasoningFormat(strVal(args["thoughts"]))
	case "local_tools_60":
		return chaseparity.LocalTools60(), nil
	case "smart_queue":
		return chaseparity.SmartQueue(), nil
	case "offline_plan":
		return chaseparity.OfflinePlan(), nil
	case "biz_trading":
		return chaseparity.BizTrading(), nil
	case "bacteriano":
		return chaseparity.Bacteriano(), nil
	case "never_return":
		return chaseparity.NeverReturn(), nil
	case "freedom":
		return chaseparity.Freedom(), nil
	case "tanda2":
		kg, _ := args["kg_por_ha"].(float64)
		ha, _ := args["hectareas"].(float64)
		return chaseparity.Tanda2(strVal(args["profile"]), strVal(args["antes"]), strVal(args["despues"]), strVal(args["color_a"]), strVal(args["color_b"]), kg, ha, ram)
	}
	return nil, fmt.Errorf("action must be capabilities, swarm_plan, filita_plan, local_model, auxiliaries, chainlog_verify, panel_llm, reasoning_format, local_tools_60, smart_queue, offline_plan, biz_trading, bacteriano, never_return, freedom or tanda2")
}
