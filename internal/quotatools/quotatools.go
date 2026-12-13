// Package quotatools is the Go port of gembridge_companion.quota_tools
// (quota-saving P0: invoice, phase tool profiles, receipts).
//
// Deterministic, standard library only. Token counts are estimates
// (chars/4, chars counted as Unicode code points like Python len())
// unless the caller records measured tokens; the invoice labels which.
//
// Parity notes: functions returning a Python dict return
// map[string]any with the same keys and value semantics (Python None
// is nil, Python lists are []any/[]string/[]map[string]any as noted).
// Python ValueError/KeyError become a returned error. Canonical JSON
// follows Python json.dumps(..., ensure_ascii=False, sort_keys=True,
// default=str) with Python's default separators (", " and ": "), so
// token estimates and receipt digests match the Python implementation
// byte for byte on JSON-like inputs.
package quotatools

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// PhaseProfiles mirrors PHASE_PROFILES: tool names allowed per phase.
// The "admin" phase has an empty list, meaning all tools.
var PhaseProfiles = map[string][]string{
	"claim": {"workflow_mission_next", "workflow_mission_list",
		"workflow_mission_dossier", "workflow_mission_preflight",
		"workflow_tool_profile", "workflow_session_disposable"},
	"production": {"workflow_mission_dossier", "workflow_mission_heartbeat",
		"workflow_context_select", "workflow_csv_profile",
		"workflow_claims_validate", "workflow_privacy_guard",
		"workflow_attachment_manifest",
		"workflow_mission_submit_verification",
		"workflow_quota_invoice", "workflow_receipt",
		"workflow_delta_read", "workflow_retrieval_index"},
	"verification": {"workflow_verification_pack", "workflow_mission_dossier",
		"workflow_evidence_pack", "workflow_claims_validate",
		"workflow_mission_transition",
		"workflow_mission_complete", "workflow_receipt",
		"workflow_quota_invoice",
		"workflow_verify_incremental", "workflow_delta_read"},
	"delegate": {"workflow_delegate_status", "workflow_delegate_report",
		"workflow_receipt", "workflow_route_phase"},
	"admin": {}, // empty = all tools
}

// StatusToPhase mirrors STATUS_TO_PHASE.
var StatusToPhase = map[string]string{
	"ready": "claim", "preparing": "claim", "in-progress": "production",
	"blocked": "production", "in-verification": "verification",
	"done": "admin",
}

// EstimateTokens mirrors estimate_tokens: max(1, (len(text)+3)//4) where
// text is the string itself, or its canonical JSON (Python default
// separators) for non-strings. Length counts Unicode code points.
func EstimateTokens(value any) int {
	text, ok := value.(string)
	if !ok {
		text = canonicalJSON(value)
	}
	n := utf8.RuneCountInString(text)
	if est := (n + 3) / 4; est > 1 {
		return est
	}
	return 1
}

// SchemaTokens mirrors schema_tokens. A tool missing "name",
// "description" or "inputSchema" is an error (Python KeyError).
func SchemaTokens(tool map[string]any) (int, error) {
	for _, key := range []string{"name", "description", "inputSchema"} {
		if _, ok := tool[key]; !ok {
			return 0, fmt.Errorf("tool missing %q", key)
		}
	}
	return EstimateTokens(map[string]any{
		"name":        tool["name"],
		"description": tool["description"],
		"inputSchema": tool["inputSchema"],
	}), nil
}

// ToolProfile mirrors tool_profile. An empty phase means "admin"
// (Python: phase or "admin"); the phase is stripped and lowercased, so
// a whitespace-only phase is unknown, exactly as in Python.
func ToolProfile(tools []map[string]any, phase string) (map[string]any, error) {
	if phase == "" {
		phase = "admin"
	}
	phase = strings.ToLower(strings.TrimSpace(phase))
	names, ok := PhaseProfiles[phase]
	if !ok {
		return nil, fmt.Errorf("unknown phase %q; phases: %v", phase, sortedKeys(PhaseProfiles))
	}
	inProfile := make(map[string]bool, len(names))
	for _, n := range names {
		inProfile[n] = true
	}
	present := make(map[any]bool, len(tools))
	for _, t := range tools {
		name, ok := t["name"]
		if !ok {
			return nil, fmt.Errorf("tool missing %q", "name")
		}
		present[name] = true
	}
	selected := tools
	if len(names) > 0 {
		selected = nil
		for _, t := range tools {
			if name, isStr := t["name"].(string); isStr && inProfile[name] {
				selected = append(selected, t)
			}
		}
	}
	missing := []string{}
	for _, n := range names {
		if !present[n] {
			missing = append(missing, n)
		}
	}
	total, phaseTotal := 0, 0
	for _, t := range tools {
		n, err := SchemaTokens(t)
		if err != nil {
			return nil, err
		}
		total += n
	}
	rows := []map[string]any{}
	for _, t := range selected {
		n, err := SchemaTokens(t)
		if err != nil {
			return nil, err
		}
		phaseTotal += n
		rows = append(rows, map[string]any{
			"name": t["name"], "schema_tokens_est": n,
		})
	}
	var savedPercent any = 0 // Python: round(...) if total else 0 (int)
	if total != 0 {
		savedPercent = pyRound(100*float64(total-phaseTotal)/float64(total), 1)
	}
	return map[string]any{
		"phase":                       phase,
		"tools":                       rows,
		"tool_count":                  len(selected),
		"schema_tokens_est":           phaseTotal,
		"all_tools_schema_tokens_est": total,
		"saved_tokens_est_per_round":  total - phaseTotal,
		"saved_percent_est":           savedPercent,
		"missing_from_registry":       missing,
		"note":                        "estimates are chars/4; measure real savings on the invoice",
	}, nil
}

// Receipt mirrors receipt: a compact verdict/counts/first-failures/hash
// summary of a payload. maxItems follows Python's
// min(max(int(max_items or 5), 1), 50): 0 means 5.
func Receipt(payload any, maxItems int, detailPath string) map[string]any {
	if maxItems == 0 {
		maxItems = 5
	}
	if maxItems < 1 {
		maxItems = 1
	}
	if maxItems > 50 {
		maxItems = 50
	}
	failures := []any{}
	counts := map[string]any{}
	verdict := "ok"
	switch p := payload.(type) {
	case map[string]any:
		for _, key := range []string{"errors", "issues", "findings", "failures"} {
			if list, ok := asList(p[key]); ok {
				counts[key] = len(list)
				failures = append(failures, firstN(list, maxItems)...)
			}
		}
		for key, value := range p {
			if list, ok := asList(value); ok {
				if _, seen := counts[key]; !seen {
					counts[key] = len(list)
				}
			}
		}
		if isFalse(p["ok"]) || isFalse(p["valid"]) || isFalse(p["clean"]) || len(failures) > 0 {
			verdict = "attention"
		}
		if truthy(p["verdict"]) {
			verdict = pyStr(p["verdict"])
		}
	default:
		if list, ok := asList(payload); ok {
			counts["items"] = len(list)
		}
	}
	sum := sha256.Sum256([]byte(canonicalJSON(payload)))
	first := firstN(failures, maxItems)
	var detail any
	if detailPath != "" {
		detail = detailPath
	}
	return map[string]any{
		"verdict":        verdict,
		"counts":         counts,
		"first_failures": first,
		"sha256":         hex.EncodeToString(sum[:]),
		"detail_path":    detail,
		"receipt_tokens_est": EstimateTokens(map[string]any{
			"verdict": verdict, "counts": counts, "first_failures": first,
		}),
		"payload_tokens_est": EstimateTokens(payload),
	}
}

// InvoiceSummary mirrors invoice_summary. Entry tokens follow Python's
// int(entry.get("tokens") or 0); a non-numeric token value is an error
// (Python ValueError). budgetTokens 0 means no budget (None fields).
func InvoiceSummary(entries []map[string]any, budgetTokens, verifiedDeliverables int) (map[string]any, error) {
	byPhase := map[string]any{}
	byCategory := map[string]any{}
	total, measured := 0, 0
	for _, entry := range entries {
		tokens, err := pyIntOrZero(entry["tokens"])
		if err != nil {
			return nil, err
		}
		total += tokens
		if truthy(entry["measured"]) {
			measured += tokens
		}
		phase := pyStrOr(entry["phase"], "unknown")
		category := pyStrOr(entry["category"], "unknown")
		byPhase[phase] = intValue(byPhase[phase]) + tokens
		byCategory[category] = intValue(byCategory[category]) + tokens
	}
	var budget any
	var budgetPercent any
	if budgetTokens != 0 {
		budget = budgetTokens
		budgetPercent = pyRound(100*float64(total)/float64(budgetTokens), 1)
	}
	var costPer any
	if verifiedDeliverables != 0 {
		costPer = pyRound(float64(total)/float64(verifiedDeliverables), 1)
	}
	return map[string]any{
		"entries":                       len(entries),
		"total_tokens":                  total,
		"measured_tokens":               measured,
		"estimated_tokens":              total - measured,
		"by_phase":                      byPhase,
		"by_category":                   byCategory,
		"budget_tokens":                 budget,
		"budget_used_percent":           budgetPercent,
		"alert_80_percent":              budgetTokens != 0 && float64(total) >= 0.8*float64(budgetTokens),
		"over_budget":                   budgetTokens != 0 && total > budgetTokens,
		"cost_per_verified_deliverable": costPer,
	}, nil
}

// ---- Python-semantics helpers (duplicated per package by design) ----

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func intValue(v any) int {
	if n, ok := v.(int); ok {
		return n
	}
	return 0
}

func isFalse(v any) bool {
	b, ok := v.(bool)
	return ok && !b
}

func firstN(list []any, n int) []any {
	if len(list) <= n {
		return append([]any{}, list...)
	}
	return append([]any{}, list[:n]...)
}

// asList reports whether v is a list-like value (Python isinstance
// list), normalising slices/arrays to []any. Strings and []byte are
// not lists, as in Python.
func asList(v any) ([]any, bool) {
	if v == nil {
		return nil, false
	}
	if list, ok := v.([]any); ok {
		return list, true
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			return nil, false
		}
		out := make([]any, rv.Len())
		for i := range out {
			out[i] = rv.Index(i).Interface()
		}
		return out, true
	}
	return nil, false
}

func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case int:
		return t != 0
	case int64:
		return t != 0
	case float64:
		return t != 0
	case json.Number:
		f, err := t.Float64()
		return err == nil && f != 0
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map, reflect.String:
		return rv.Len() > 0
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return rv.Uint() != 0
	case reflect.Float32, reflect.Float64:
		return rv.Float() != 0
	}
	return true
}

// pyStr mirrors Python str() for scalar values.
func pyStr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case bool:
		if t {
			return "True"
		}
		return "False"
	case string:
		return t
	case float64:
		return pyFloat(t)
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return strconv.FormatInt(i, 10)
		}
		if f, err := t.Float64(); err == nil {
			return pyFloat(f)
		}
		return t.String()
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(rv.Uint(), 10)
	case reflect.Float32, reflect.Float64:
		return pyFloat(rv.Float())
	}
	return fmt.Sprintf("%v", v)
}

// pyStrOr mirrors str(value or fallback).
func pyStrOr(v any, fallback string) string {
	if !truthy(v) {
		return fallback
	}
	return pyStr(v)
}

// pyIntOrZero mirrors int(value or 0).
func pyIntOrZero(v any) (int, error) {
	if !truthy(v) {
		return 0, nil
	}
	switch t := v.(type) {
	case bool:
		return 1, nil // False is falsy and handled above
	case string:
		s := strings.ReplaceAll(strings.TrimSpace(t), "_", "")
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid literal for int(): %q", t)
		}
		return int(n), nil
	case float64:
		return int(t), nil // truncates toward zero, like Python int()
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return int(i), nil
		}
		f, err := t.Float64()
		if err != nil {
			return 0, fmt.Errorf("invalid literal for int(): %q", t.String())
		}
		return int(f), nil
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(rv.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int(rv.Uint()), nil
	case reflect.Float32, reflect.Float64:
		return int(rv.Float()), nil
	}
	return 0, fmt.Errorf("int() argument must be a number, not %T", v)
}

// pyRound mirrors Python round(x, places): round-half-to-even on the
// exact binary value. strconv.FormatFloat rounds the same way.
func pyRound(x float64, places int) float64 {
	s := strconv.FormatFloat(x, 'f', places, 64)
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return x
	}
	return f
}

// pyFloat mirrors Python repr(float) as emitted by json.dumps.
func pyFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	abs := math.Abs(f)
	if abs != 0 && (abs < 1e-4 || abs >= 1e16) {
		s := strconv.FormatFloat(f, 'e', -1, 64) // e.g. 1e+20, 1.5e-07
		if i := strings.IndexByte(s, 'e'); i >= 0 {
			mant, exp := s[:i], s[i+1:]
			sign := "+"
			if strings.HasPrefix(exp, "-") {
				sign, exp = "-", exp[1:]
			} else {
				exp = strings.TrimPrefix(exp, "+")
			}
			for len(exp) < 2 {
				exp = "0" + exp
			}
			return mant + "e" + sign + exp
		}
		return s
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// canonicalJSON mirrors json.dumps(v, ensure_ascii=False,
// sort_keys=True, default=str) with Python's default separators.
func canonicalJSON(v any) string {
	var b strings.Builder
	writeCanonical(&b, v)
	return b.String()
}

func writeCanonical(b *strings.Builder, v any) {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case string:
		writeJSONString(b, t)
	case float64:
		b.WriteString(pyFloat(t))
	case float32:
		b.WriteString(pyFloat(float64(t)))
	case json.Number:
		if _, err := t.Float64(); err == nil {
			b.WriteString(t.String())
		} else {
			writeJSONString(b, t.String())
		}
	case map[string]any:
		writeCanonicalMap(b, t)
	default:
		rv := reflect.ValueOf(v)
		switch rv.Kind() {
		case reflect.Map:
			if rv.Type().Key().Kind() == reflect.String {
				m := make(map[string]any, rv.Len())
				iter := rv.MapRange()
				for iter.Next() {
					m[iter.Key().String()] = iter.Value().Interface()
				}
				writeCanonicalMap(b, m)
				return
			}
		case reflect.Slice, reflect.Array:
			if rv.Type().Elem().Kind() != reflect.Uint8 {
				b.WriteByte('[')
				for i := 0; i < rv.Len(); i++ {
					if i > 0 {
						b.WriteString(", ")
					}
					writeCanonical(b, rv.Index(i).Interface())
				}
				b.WriteByte(']')
				return
			}
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			b.WriteString(strconv.FormatInt(rv.Int(), 10))
			return
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			b.WriteString(strconv.FormatUint(rv.Uint(), 10))
			return
		}
		// Python default=str fallback.
		writeJSONString(b, pyStr(v))
	}
}

func writeCanonicalMap(b *strings.Builder, m map[string]any) {
	keys := sortedKeys(m)
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteString(", ")
		}
		writeJSONString(b, k)
		b.WriteString(": ")
		writeCanonical(b, m[k])
	}
	b.WriteByte('}')
}

// writeJSONString escapes exactly like Python json with
// ensure_ascii=False: quote, backslash and control characters only.
func writeJSONString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}
