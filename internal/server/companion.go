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
	"github.com/iglm/gembridge-companion-go/internal/features"
	"github.com/iglm/gembridge-companion-go/internal/inspectortools"
	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
	"github.com/iglm/gembridge-companion-go/internal/qualitytools"
)

// Companion holds state/workspace like the Python Companion class.
type Companion struct {
	StateDir  string
	Workspace string
	QueuePath string
	ReadRoots map[string]string
}

func NewCompanion(stateDir, workspace string) *Companion {
	ws, _ := filepath.Abs(workspace)
	if resolved, err := filepath.EvalSymlinks(ws); err == nil {
		ws = resolved
	}
	c := &Companion{StateDir: stateDir, Workspace: ws,
		QueuePath: filepath.Join(stateDir, "queue.json"), ReadRoots: map[string]string{}}
	for _, pair := range strings.Split(os.Getenv("GEMBRIDGE_COMPANION_READ_ROOTS"), ",") {
		if alias, root, ok := strings.Cut(pair, "="); ok {
			alias, root = strings.TrimSpace(alias), strings.TrimSpace(root)
			if alias != "" && root != "" {
				abs, _ := filepath.Abs(root)
				c.ReadRoots[alias] = abs
			}
		}
	}
	return c
}

func (c *Companion) loadQueue() (*missionqueue.BatchQueue, error) {
	if _, err := os.Stat(c.QueuePath); err == nil {
		return missionqueue.LoadJSON(c.QueuePath)
	}
	return missionqueue.NewBatchQueue("companion", "generic"), nil
}

// transaction: load-modify-save under one lock; saves only on success.
func (c *Companion) transaction(fn func(q *missionqueue.BatchQueue) (map[string]any, error)) (map[string]any, error) {
	if err := os.MkdirAll(c.StateDir, 0o755); err != nil {
		return nil, err
	}
	unlock, err := missionqueue.FileLock(filepath.Join(c.StateDir, ".queue.json.lock"), 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var q *missionqueue.BatchQueue
	if _, err := os.Stat(c.QueuePath); err == nil {
		// LoadJSON takes its own lock file; read directly here to avoid
		// double-locking the transaction lock (different lock names, so
		// this is safe and matches the Python unlocked load).
		q, err = missionqueue.LoadJSONUnlocked(c.QueuePath)
		if err != nil {
			return nil, err
		}
	} else {
		q = missionqueue.NewBatchQueue("companion", "generic")
	}
	out, err := fn(q)
	if err != nil {
		return nil, err
	}
	if err := q.SaveJSONUnlocked(c.QueuePath); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Companion) workspacePath(raw string) (string, error) {
	if raw != "" && strings.Contains(raw, ":") && !strings.HasPrefix(raw, "/") &&
		!strings.HasPrefix(raw, "./") && !strings.HasPrefix(raw, "../") {
		alias, rel, _ := strings.Cut(raw, ":")
		if base, ok := c.ReadRoots[alias]; ok {
			candidate := base
			if rel != "" {
				candidate = filepath.Join(base, rel)
			}
			candidate = filepath.Clean(candidate)
			if candidate != base && !strings.HasPrefix(candidate, base+string(os.PathSeparator)) {
				return "", fmt.Errorf("path escapes read root %q: %q", alias, raw)
			}
			return candidate, nil
		}
	}
	candidate := raw
	if candidate == "" {
		candidate = c.Workspace
	}
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(c.Workspace, candidate)
	}
	candidate = filepath.Clean(candidate)
	if resolved, err := filepath.EvalSymlinks(candidate); err == nil {
		candidate = resolved
	}
	if candidate != c.Workspace && !strings.HasPrefix(candidate, c.Workspace+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escapes workspace: %q", raw)
	}
	return candidate, nil
}

func (c *Companion) paths(raw any, def []string) ([]string, error) {
	list := strList(raw)
	if len(list) == 0 {
		list = def
	}
	out := []string{}
	for _, p := range list {
		wp, err := c.workspacePath(p)
		if err != nil {
			return nil, err
		}
		out = append(out, wp)
	}
	return out, nil
}

func defaultReportPath(missionID, owner string) string {
	day := time.Now().UTC().Format("2006-01-02")
	return fmt.Sprintf("reports/%s/REPORT-%s-%s.md", slug(missionID), slug(owner), day)
}

func (c *Companion) normalizeDeliverables(raw any, missionID, owner string) ([]map[string]any, error) {
	if raw == nil {
		return []map[string]any{{"path": defaultReportPath(missionID, owner), "kind": "report"}}, nil
	}
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil, fmt.Errorf("deliverables must be a non-empty list; every mission declares its deliverables at creation (default: a report in the workspace)")
	}
	out := []map[string]any{}
	for _, item := range items {
		var entry map[string]any
		if s, ok := item.(string); ok {
			entry = map[string]any{"path": s}
		} else if m, ok := item.(map[string]any); ok {
			entry = m
		}
		if entry == nil || strings.TrimSpace(strVal(entry["path"])) == "" {
			return nil, fmt.Errorf("invalid deliverable: %v", item)
		}
		path := strings.TrimSpace(strVal(entry["path"]))
		if _, err := c.workspacePath(path); err != nil {
			return nil, err
		}
		kind := strOr(entry["kind"], "")
		if kind == "" {
			lower := strings.ToLower(path)
			switch {
			case strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".txt"):
				kind = "report"
			case strings.HasSuffix(lower, ".csv"):
				kind = "csv"
			case strings.HasSuffix(lower, ".json"):
				kind = "json"
			default:
				kind = "file"
			}
		}
		e := map[string]any{"path": path, "kind": kind}
		if rs := strList(entry["required_sections"]); len(rs) > 0 {
			e["required_sections"] = rs
		}
		if sha := strings.ToLower(strings.TrimSpace(strVal(entry["sha256"]))); sha != "" {
			e["sha256"] = sha
		}
		out = append(out, e)
	}
	hasReport := false
	for _, d := range out {
		if d["kind"] == "report" {
			hasReport = true
		}
	}
	if !hasReport {
		out = append([]map[string]any{{"path": defaultReportPath(missionID, owner), "kind": "report"}}, out...)
	}
	return out, nil
}

func (c *Companion) validateDelivery(m *missionqueue.Mission, result map[string]any) map[string]any {
	if len(m.Deliverables) == 0 {
		return map[string]any{"checked_at": missionqueue.UTCNowISO(), "ok": true, "legacy": true,
			"note": "mission predates declared deliverables", "deliverables": []any{}, "errors": []string{}}
	}
	errors := []string{}
	checked := []map[string]any{}
	reportPaths := []string{}
	for _, d := range m.Deliverables {
		if d["kind"] == "report" {
			reportPaths = append(reportPaths, strVal(d["path"]))
		}
	}
	if result != nil && strVal(result["report"]) != "" {
		found := false
		for _, p := range reportPaths {
			if strings.TrimSpace(strVal(result["report"])) == p {
				found = true
			}
		}
		if !found {
			errors = append(errors, fmt.Sprintf("result.report %q is not the declared report deliverable %v", result["report"], reportPaths))
		}
	}
	for _, d := range m.Deliverables {
		rel := strVal(d["path"])
		entry := map[string]any{"path": rel, "kind": strOr(d["kind"], "file"), "validators": []map[string]any{}}
		path, err := c.workspacePath(rel)
		if err != nil {
			errors = append(errors, err.Error())
			checked = append(checked, entry)
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			errors = append(errors, fmt.Sprintf("deliverable missing in workspace: %s (chat-only delivery does not count; save the full report there)", rel))
			checked = append(checked, entry)
			continue
		}
		sum := sha256.Sum256(data)
		digest := hex.EncodeToString(sum[:])
		entry["bytes"] = len(data)
		entry["sha256"] = digest
		if len(strings.TrimSpace(string(data))) == 0 {
			errors = append(errors, "deliverable is empty: "+rel)
		}
		if declared := strVal(d["sha256"]); declared != "" && declared != digest {
			errors = append(errors, "deliverable hash mismatch: "+rel)
		}
		if result != nil && strVal(result["report_sha256"]) != "" {
			for _, p := range reportPaths {
				if rel == p && strings.ToLower(strings.TrimSpace(strVal(result["report_sha256"]))) != digest {
					errors = append(errors, "result.report_sha256 does not match "+rel)
				}
			}
		}
		validators := []map[string]any{}
		switch strOr(d["kind"], "file") {
		case "report":
			text := fold(string(data))
			groups := map[string][]string{
				"verdict":  {"verdict", "veredicto", "result", "resultado"},
				"evidence": {"evidence", "evidencia"}, "risks": {"risks", "riesgos"},
				"next_step": {"next step", "siguiente paso"},
			}
			missing := []string{}
			for name, words := range groups {
				ok := false
				for _, w := range words {
					if strings.Contains(text, w) {
						ok = true
					}
				}
				if !ok {
					missing = append(missing, name)
				}
			}
			for _, section := range strList(d["required_sections"]) {
				if !strings.Contains(text, fold(section)) {
					missing = append(missing, section)
				}
			}
			sort.Strings(missing)
			validators = append(validators, map[string]any{"name": "report_sections", "ok": len(missing) == 0, "missing": missing})
			if len(missing) > 0 {
				errors = append(errors, fmt.Sprintf("report %s missing sections: %v", rel, missing))
			}
		case "csv":
			head := strings.SplitN(string(data), "\n", 2)[0]
			var outcome map[string]any
			vname := "csv_schema_validate"
			if strings.Contains(head, "afirmacion") {
				outcome, _ = batchtools.ClaimsValidate(path, c.Workspace)
				vname = "claims_validate"
			} else {
				outcome, _ = qualitytools.CSVSchemaValidate(path, nil, nil, "", "")
			}
			valid := boolVal(outcome["valid"])
			validators = append(validators, map[string]any{"name": vname, "ok": valid,
				"rows": outcome["rows"], "errors": outcome["errors"]})
			if !valid {
				errors = append(errors, fmt.Sprintf("csv deliverable %s failed %s: %v", rel, vname, outcome["errors"]))
			}
		case "json":
			var v any
			ok := json.Unmarshal(data, &v) == nil
			validators = append(validators, map[string]any{"name": "json_parse", "ok": ok})
			if !ok {
				errors = append(errors, "json deliverable does not parse: "+rel)
			}
		}
		guard := qualitytools.PrivacyGuard([]string{path}, nil)
		clean := boolVal(guard["clean"])
		validators = append(validators, map[string]any{"name": "privacy_guard", "ok": clean,
			"scanned_files": guard["scanned_files"], "findings": guard["findings"]})
		if !clean {
			errors = append(errors, "privacy_guard not clean for "+rel)
		}
		entry["validators"] = validators
		checked = append(checked, entry)
	}
	return map[string]any{"checked_at": missionqueue.UTCNowISO(), "ok": len(errors) == 0,
		"deliverables": checked, "errors": errors}
}

func (c *Companion) dependenciesPending(q *missionqueue.BatchQueue, m *missionqueue.Mission) []map[string]any {
	pending := []map[string]any{}
	for _, dep := range m.Dependencies {
		other, err := q.GetMission(strVal(dep["batch_id"]), strVal(dep["mission_id"]))
		entry := map[string]any{}
		for k, v := range dep {
			entry[k] = v
		}
		if err != nil {
			entry["status"] = "missing"
			pending = append(pending, entry)
		} else if other.Status != missionqueue.Terminada {
			entry["status"] = statusInternalToEN[other.Status]
			pending = append(pending, entry)
		}
	}
	return pending
}

func (c *Companion) evaluateCriteria(m *missionqueue.Mission, verifierNote string) []map[string]any {
	results := []map[string]any{}
	checked := map[string]map[string]any{}
	if m.DeliveryValidation != nil {
		for _, d := range mapList(m.DeliveryValidation["deliverables"]) {
			checked[strVal(d["path"])] = d
		}
	}
	validatorsOK := func(d map[string]any, name string) bool {
		for _, v := range mapList(d["validators"]) {
			if name == "" || v["name"] == name {
				if !boolVal(v["ok"]) {
					return false
				}
			}
		}
		return true
	}
	for _, crit := range m.AcceptanceCriteria {
		ctype := strVal(crit["type"])
		ok, detail := false, ""
		switch ctype {
		case "file_exists":
			rel := strVal(crit["path"])
			if p, err := c.workspacePath(rel); err == nil {
				_, err = os.Stat(p)
				ok, detail = err == nil, rel
			} else {
				detail = err.Error()
			}
		case "report_sections_present":
			for _, d := range checked {
				if d["kind"] == "report" && validatorsOK(d, "report_sections") {
					ok = true
				}
			}
			detail = "delivery_validation report_sections"
		case "csv_schema_ok":
			n := 0
			ok = true
			for _, d := range checked {
				if d["kind"] == "csv" {
					n++
					if !validatorsOK(d, "") {
						ok = false
					}
				}
			}
			ok = ok && n > 0
			detail = fmt.Sprintf("%d csv deliverable(s)", n)
		case "claims_unverified_max":
			limit, total, found := intOr(crit["max"], 0), 0, false
			for _, d := range m.Deliverables {
				if d["kind"] != "csv" {
					continue
				}
				p, err := c.workspacePath(strVal(d["path"]))
				if err != nil {
					continue
				}
				data, err := os.ReadFile(p)
				if err == nil && strings.Contains(strings.SplitN(string(data), "\n", 2)[0], "afirmacion") {
					outcome, _ := batchtools.ClaimsValidate(p, c.Workspace)
					total += intOr(outcome["unverified"], 0)
					found = true
				}
			}
			ok, detail = found && total <= limit, fmt.Sprintf("unverified=%d max=%d", total, limit)
		case "privacy_clean":
			ok = len(checked) > 0
			for _, d := range checked {
				if !validatorsOK(d, "privacy_guard") {
					ok = false
				}
			}
			detail = "delivery_validation privacy_guard"
		case "links_ok":
			var paths []string
			for _, d := range m.Deliverables {
				if p, err := c.workspacePath(strVal(d["path"])); err == nil {
					if _, err := os.Stat(p); err == nil {
						paths = append(paths, p)
					}
				}
			}
			if len(paths) > 0 {
				outcome := inspectortools.LinkIntegrityCheck(paths)
				ok = boolVal(outcome["ok"])
				detail = fmt.Sprintf("%v", outcome)
				if len(detail) > 200 {
					detail = detail[:200]
				}
			}
		case "evidence_hashes_match":
			ok, detail = len(checked) > 0, "hashes rechecked"
			for rel, entry := range checked {
				p, err := c.workspacePath(rel)
				if err != nil {
					ok, detail = false, "changed since delivery: "+rel
					continue
				}
				digest, err := features.SHA256Stream(p)
				if err != nil || digest != strVal(entry["sha256"]) {
					ok, detail = false, "changed since delivery: "+rel
				}
			}
		case "manual":
			ok = strings.TrimSpace(verifierNote) != ""
			detail = "verifier_note required"
			if ok {
				detail = "verifier confirmed"
			}
		}
		entry := map[string]any{}
		for k, v := range crit {
			entry[k] = v
		}
		entry["ok"], entry["detail"] = ok, detail
		results = append(results, entry)
	}
	return results
}

func (c *Companion) normalizeAttachments(raw any, missionID string) ([]map[string]any, error) {
	if raw == nil {
		return []map[string]any{}, nil
	}
	items, ok := raw.([]any)
	if !ok || len(items) > 50 {
		return nil, fmt.Errorf("attachments must be a list of at most 50 items")
	}
	out := []map[string]any{}
	for _, item := range items {
		var entry map[string]any
		if s, ok := item.(string); ok {
			entry = map[string]any{"path": s}
		} else {
			entry = asMap(item)
		}
		rel := strVal(entry["path"])
		p, err := c.workspacePath(rel)
		if err != nil {
			return nil, err
		}
		e, err := features.AttachmentEntry(p, rel, strOr(entry["preview_status"], "pending"), missionID)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

func (c *Companion) applyCommonCreate(m *missionqueue.Mission, args map[string]any) error {
	deps, err := features.NormalizeDependencies(args["dependencies"], m.BatchID)
	if err != nil {
		return err
	}
	m.Dependencies = []map[string]any{}
	for _, d := range deps {
		entry := map[string]any{}
		for k, v := range d {
			entry[k] = v
		}
		m.Dependencies = append(m.Dependencies, entry)
	}
	criteria, err := features.NormalizeCriteria(args["acceptance_criteria"])
	if err != nil {
		return err
	}
	m.AcceptanceCriteria = criteria
	m.ReadRoots = strList(args["read_roots"])
	for _, alias := range m.ReadRoots {
		if _, ok := c.ReadRoots[alias]; !ok {
			return fmt.Errorf("unknown read root alias %q; operator must configure GEMBRIDGE_COMPANION_READ_ROOTS", alias)
		}
	}
	attachments, err := c.normalizeAttachments(args["attachments"], m.MissionID)
	if err != nil {
		return err
	}
	m.Attachments = attachments
	return nil
}

func findMission(q *missionqueue.BatchQueue, missionID, batchID string) (string, *missionqueue.Mission, error) {
	batches := sortedKeys(q.Batches)
	if batchID != "" {
		batches = []string{batchID}
	}
	for _, b := range batches {
		for _, m := range q.Batches[b] {
			if m.MissionID == missionID {
				return b, m, nil
			}
		}
	}
	if batchID != "" {
		return "", nil, fmt.Errorf("mission %q not found in batch %q", missionID, batchID)
	}
	return "", nil, fmt.Errorf("mission %q not found", missionID)
}
