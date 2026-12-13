// Package delegatetools ports delegate_tools.py: the zero-wait delegation
// protocol. A host hands a heavy job to a worker and stops; a deterministic
// watcher polls the tiny CompactStatus reply and wakes the host only on
// in-verification or blocked. Reports are compact JSON under a hard byte
// cap. Stdlib only; results mirror the Python dicts key for key.
package delegatetools

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	DefaultMaxReportBytes = 4096
	MinMaxReportBytes     = 1024
	MaxMaxReportBytes     = 16384
	MaxSummaryChars       = 600
	MaxListItems          = 12
	MaxItemChars          = 300
)

// ReportFields is the closed set of allowed delegate-report fields.
var ReportFields = map[string]bool{
	"outcome": true, "summary": true, "diff": true, "tests": true,
	"risks": true, "next_step": true, "files_changed": true, "blocker": true,
	// Evidence binding, checked mechanically by the delivery gate:
	"report": true, "report_sha256": true, "test_evidence": true,
}

// pyStr renders a value the way Python str() would for the scalars that
// appear in reports (None/True/False included).
func pyStr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case string:
		return x
	case bool:
		if x {
			return "True"
		}
		return "False"
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case int:
		return x != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	default:
		return true
	}
}

func cleanList(value any, field string) ([]string, error) {
	items := []string{}
	if value == nil {
		return items, nil
	}
	var raw []any
	switch x := value.(type) {
	case []any:
		raw = x
	case []string:
		for _, s := range x {
			raw = append(raw, s)
		}
	default:
		return nil, fmt.Errorf("report.%s must be a list of short strings", field)
	}
	for _, entry := range raw {
		if s := strings.TrimSpace(pyStr(entry)); s != "" {
			items = append(items, s)
		}
	}
	if len(items) > MaxListItems {
		return nil, fmt.Errorf(
			"report.%s has %d items; cap is %d. Summarize, do not dump logs.",
			field, len(items), MaxListItems)
	}
	for _, item := range items {
		if utf8.RuneCountInString(item) > MaxItemChars {
			return nil, fmt.Errorf(
				"report.%s item exceeds %d chars; keep each line a headline, "+
					"evidence lives in files.", field, MaxItemChars)
		}
	}
	return items, nil
}

// ClampReportCap validates max_report_bytes like Python int(value):
// nil means the default; numeric strings and floats truncate as int() does.
func ClampReportCap(value any) (int, error) {
	capValue := DefaultMaxReportBytes
	switch x := value.(type) {
	case nil:
	case int:
		capValue = x
	case int64:
		capValue = int(x)
	case float64:
		capValue = int(x)
	case bool:
		if x {
			capValue = 1
		} else {
			capValue = 0
		}
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(x))
		if err != nil {
			return 0, fmt.Errorf("max_report_bytes must be an integer")
		}
		capValue = parsed
	case json.Number:
		parsed, err := x.Int64()
		if err != nil {
			return 0, fmt.Errorf("max_report_bytes must be an integer")
		}
		capValue = int(parsed)
	default:
		return 0, fmt.Errorf("max_report_bytes must be an integer")
	}
	if capValue < MinMaxReportBytes || capValue > MaxMaxReportBytes {
		return 0, fmt.Errorf(
			"max_report_bytes must be between %d and %d; got %d. The cap is "+
				"the point: the host reads a verdict, not a transcript.",
			MinMaxReportBytes, MaxMaxReportBytes, capValue)
	}
	return capValue, nil
}

// BuildDelegationOptions carries build_delegation's keyword arguments.
// Empty Host/ToolPrefix take the Python defaults ("host", "workflow__");
// MaxReportBytes nil means the default cap.
type BuildDelegationOptions struct {
	MissionID        string
	BatchID          string
	Title            string
	Objective        string
	Worker           string
	Verifier         string
	Host             string
	ContextRefs      []string
	Constraints      []string
	AcceptanceChecks []string
	MaxReportBytes   any
	ToolPrefix       string
	ReportPath       string
}

// BuildDelegation validates a delegation and renders the compact dispatch
// prompt plus the zero-wait policy.
func BuildDelegation(opts BuildDelegationOptions) (map[string]any, error) {
	title := strings.TrimSpace(opts.Title)
	objective := strings.TrimSpace(opts.Objective)
	worker := strings.TrimSpace(opts.Worker)
	verifier := strings.TrimSpace(opts.Verifier)
	host := strings.TrimSpace(opts.Host)
	if host == "" {
		host = "host"
	}
	prefix := opts.ToolPrefix
	if prefix == "" {
		prefix = "workflow__"
	}
	if title == "" || objective == "" {
		return nil, fmt.Errorf("delegation requires non-empty title and objective")
	}
	if worker == "" || verifier == "" {
		return nil, fmt.Errorf("delegation requires worker and verifier")
	}
	if worker == verifier {
		return nil, fmt.Errorf(
			"worker cannot verify their own delegation; verifier must differ")
	}
	checks, err := cleanList(stringsToAny(opts.AcceptanceChecks), "acceptance_checks")
	if err != nil {
		return nil, err
	}
	if len(checks) == 0 {
		return nil, fmt.Errorf(
			"delegation requires acceptance_checks: the verifier needs a " +
				"mechanical bar, not the worker's opinion")
	}
	refs, err := cleanList(stringsToAny(opts.ContextRefs), "context_refs")
	if err != nil {
		return nil, err
	}
	limits, err := cleanList(stringsToAny(opts.Constraints), "constraints")
	if err != nil {
		return nil, err
	}
	capValue, err := ClampReportCap(opts.MaxReportBytes)
	if err != nil {
		return nil, err
	}
	meta := map[string]any{
		"host": host, "worker": worker, "verifier": verifier,
		"context_refs": refs, "constraints": limits,
		"acceptance_checks": checks, "max_report_bytes": capValue,
		"report_path": opts.ReportPath,
		"protocol":    "delegate-zero-wait/1",
	}
	bullets := func(items []string, empty string) string {
		if len(items) == 0 {
			return empty
		}
		lines := make([]string, len(items))
		for i, item := range items {
			lines[i] = "- " + item
		}
		return strings.Join(lines, "\n")
	}
	reportPath := opts.ReportPath
	if reportPath == "" {
		reportPath = "the declared report deliverable path"
	}
	prompt := fmt.Sprintf(`DELEGATED MISSION %s (batch %s) — zero-wait protocol.
You are the worker (%s). The host (%s) is not watching this chat and spends no tokens while you work. Verifier is %s, never you.

OBJECTIVE: %s
CONTEXT (read these exact refs first; if missing, report blocked, never invent):
%s
CONSTRAINTS:
%s
ACCEPTANCE CHECKS (all must pass; evidence, not opinion):
%s

HOW TO WORK:
1. Claim it: %sworkflow_mission_transition mission_id=%s batch_id=%s target_status=in-progress.
2. Do the heavy work in the workspace. Checkpoint before editing. No publishing, sending, spending, deleting or credential work unless the objective says so in writing. Use only access the provider authorized for you: no automating or scraping a consumer web UI, no shared sessions/cookies/keys, no rotating accounts or keys to dodge limits, no evading provider filters. On a provider restriction or HTTP 429, stop and report blocked; never switch identity to keep going.
3. Before reporting, save the FULL report (verdict, evidence, risks, next step) in the workspace at %s; chat-only delivery is rejected by the delivery gate. Then report through %sworkflow_delegate_report with mission_id=%s, batch_id=%s and a compact report under %d bytes total: outcome (in-verification|blocked), summary (<=%d chars), diff[], tests[], risks[], next_step, files_changed[] including the full report path. Headlines only; logs and long evidence stay in workspace files named in files_changed.
4. If blocked, outcome=blocked plus blocker{reason, unblocked_by, advances_while_blocked[]}.
5. Never call workflow_mission_complete and never mark done. %s reviews cold against the acceptance checks.`,
		opts.MissionID, opts.BatchID, worker, host, verifier, objective,
		bullets(refs, "- (none; ask, do not invent)"),
		bullets(limits, "- none beyond house rules"),
		bullets(checks, ""),
		prefix, opts.MissionID, opts.BatchID,
		reportPath, prefix, opts.MissionID, opts.BatchID,
		capValue, MaxSummaryChars, verifier)
	return map[string]any{
		"meta":            meta,
		"dispatch_prompt": prompt,
		"wait_policy": map[string]any{
			"host_tokens_while_waiting": 0,
			"how": "Host stops. A deterministic watcher/cron/human polls " +
				"workflow_delegate_status (tiny reply) and wakes the " +
				"host only on in-verification or blocked. Polling " +
				"from inside a model session still costs that model " +
				"a tool call; zero-wait means waiting outside it.",
			"poll_tool":        "workflow_delegate_status",
			"wake_on":          []string{"in-verification", "blocked"},
			"max_report_bytes": capValue,
		},
	}, nil
}

func stringsToAny(items []string) any {
	if items == nil {
		return nil
	}
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

// pyJSON marshals like json.dumps(ensure_ascii=False, separators=(",",":"),
// sort_keys=True): Go sorts map keys and, with HTML escaping off, keeps
// unicode unescaped.
func pyJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func pyList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "'" + item + "'"
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// ValidateDelegateReport enforces the compact-report contract and returns
// the normalized report with _bytes and _sha256 of its canonical JSON.
func ValidateDelegateReport(report any, maxReportBytes int) (map[string]any, error) {
	dict, ok := report.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("report must be an object")
	}
	unknown := []string{}
	for key := range dict {
		if !ReportFields[key] {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		allowed := make([]string, 0, len(ReportFields))
		for key := range ReportFields {
			allowed = append(allowed, key)
		}
		sort.Strings(allowed)
		return nil, fmt.Errorf("unknown report fields %s; allowed: %s",
			pyList(unknown), pyList(allowed))
	}
	raw, err := pyJSON(dict)
	if err != nil {
		return nil, err
	}
	if len(raw) > maxReportBytes {
		return nil, fmt.Errorf(
			"report is %d bytes; cap is %d. Summarize harder; evidence "+
				"lives in workspace files.", len(raw), maxReportBytes)
	}
	outcome := "in-verification"
	if truthy(dict["outcome"]) {
		outcome = strings.TrimSpace(pyStr(dict["outcome"]))
	}
	if outcome != "in-verification" && outcome != "blocked" {
		return nil, fmt.Errorf("report.outcome must be in-verification or blocked")
	}
	summary := ""
	if truthy(dict["summary"]) {
		summary = strings.TrimSpace(pyStr(dict["summary"]))
	}
	if summary == "" {
		return nil, fmt.Errorf("report.summary is required")
	}
	if utf8.RuneCountInString(summary) > MaxSummaryChars {
		return nil, fmt.Errorf("report.summary exceeds %d chars", MaxSummaryChars)
	}
	normalized := map[string]any{"outcome": outcome, "summary": summary}
	for _, field := range []string{"diff", "tests", "risks", "files_changed"} {
		items, err := cleanList(dict[field], field)
		if err != nil {
			return nil, err
		}
		normalized[field] = items
	}
	nextStep := ""
	if truthy(dict["next_step"]) {
		nextStep = strings.TrimSpace(pyStr(dict["next_step"]))
	}
	normalized["next_step"] = nextStep
	if outcome == "in-verification" {
		for _, field := range []string{"diff", "tests", "risks"} {
			if len(normalized[field].([]string)) == 0 {
				return nil, fmt.Errorf(
					"report.%s needs at least one headline entry", field)
			}
		}
		if nextStep == "" {
			return nil, fmt.Errorf("report.next_step is required")
		}
	} else {
		blocker, ok := dict["blocker"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("blocked outcome requires report.blocker object")
		}
		advances, err := cleanList(blocker["advances_while_blocked"],
			"blocker.advances_while_blocked")
		if err != nil {
			return nil, err
		}
		reason, unblockedBy := "", ""
		if truthy(blocker["reason"]) {
			reason = strings.TrimSpace(pyStr(blocker["reason"]))
		}
		if truthy(blocker["unblocked_by"]) {
			unblockedBy = strings.TrimSpace(pyStr(blocker["unblocked_by"]))
		}
		normalized["blocker"] = map[string]any{
			"reason": reason, "unblocked_by": unblockedBy,
			"advances_while_blocked": advances,
		}
		if reason == "" || unblockedBy == "" || len(advances) == 0 {
			return nil, fmt.Errorf(
				"blocker requires reason, unblocked_by and advances_while_blocked")
		}
		if nextStep == "" {
			normalized["next_step"] = "Unblock via " + unblockedBy
		}
	}
	// Evidence binding passes through untouched; the server delivery
	// gate re-hashes the report/log files, so shape is all that is
	// checked here.
	if outcome == "in-verification" {
		if s, ok := dict["report"].(string); ok {
			normalized["report"] = strings.TrimSpace(s)
		}
		if s, ok := dict["report_sha256"].(string); ok {
			normalized["report_sha256"] = strings.ToLower(strings.TrimSpace(s))
		}
		if te, ok := dict["test_evidence"].([]any); ok {
			normalized["test_evidence"] = te
		}
	}
	canonical, err := pyJSON(normalized)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(canonical)
	normalized["_bytes"] = len(canonical)
	normalized["_sha256"] = hex.EncodeToString(sum[:])
	return normalized, nil
}

func subMap(m map[string]any, key string) map[string]any {
	if sub, ok := m[key].(map[string]any); ok && truthy(sub) {
		return sub
	}
	return map[string]any{}
}

func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) > n {
		return string(runes[:n])
	}
	return s
}

// CompactStatus is the tiny poll reply: state only, never the full
// mission/history.
func CompactStatus(mission map[string]any) map[string]any {
	params := subMap(mission, "parameters")
	meta := subMap(params, "delegation")
	report := subMap(params, "delegate_report")
	blocker := subMap(mission, "blocker")
	status := mission["status"]
	worker := meta["worker"]
	if !truthy(worker) {
		worker = mission["owner"]
	}
	var blockedReason, summary, updatedAt any
	if truthy(blocker["reason"]) {
		blockedReason = truncateRunes(pyStr(blocker["reason"]), 200)
	}
	if truthy(report["summary"]) {
		summary = truncateRunes(pyStr(report["summary"]), MaxSummaryChars)
	}
	if history, ok := mission["history"].([]any); ok && len(history) > 0 {
		if last, ok := history[len(history)-1].(map[string]any); ok {
			updatedAt = last["timestamp"]
		}
	}
	return map[string]any{
		"mission_id":     mission["mission_id"],
		"batch_id":       mission["batch_id"],
		"status":         status,
		"worker":         worker,
		"verifier":       meta["verifier"],
		"wake_host":      status == "in-verification" || status == "blocked" || status == "done",
		"blocked_reason": blockedReason,
		"unblocked_by":   blocker["unblocked_by"],
		"report_bytes":   report["bytes"],
		"report_sha256":  report["sha256"],
		"summary":        summary,
		"updated_at":     updatedAt,
	}
}

// ReviewPrompt renders the cold-review (goldfish) prompt for the verifier,
// compact by design.
func ReviewPrompt(missionID, batchID string, meta, report map[string]any) string {
	checks := []string{}
	if raw, ok := meta["acceptance_checks"].([]any); ok {
		for _, c := range raw {
			checks = append(checks, "- "+pyStr(c))
		}
	} else if raw, ok := meta["acceptance_checks"].([]string); ok {
		for _, c := range raw {
			checks = append(checks, "- "+c)
		}
	}
	files := []string{}
	if raw, ok := report["files_changed"].([]any); ok {
		for _, f := range raw {
			files = append(files, pyStr(f))
		}
	} else if raw, ok := report["files_changed"].([]string); ok {
		files = raw
	}
	filesLine := strings.Join(files, ", ")
	if filesLine == "" {
		filesLine = "(none declared)"
	}
	return fmt.Sprintf(`COLD REVIEW of delegated mission %s (batch %s).
You are %s; the worker was %s. You did not produce this and must not trust its summary.
Worker summary: %s
Files changed: %s
Acceptance checks to verify against the actual files/evidence:
%s
Check each one mechanically, look for missing evidence, invented figures and scope drift. If all pass, complete with workflow_mission_complete and your verifier name; if not, send it back to in-progress or blocked with the exact failing check. Never approve on the summary alone.`,
		missionID, batchID, pyStr(meta["verifier"]), pyStr(meta["worker"]),
		pyStr(report["summary"]), filesLine, strings.Join(checks, "\n"))
}
