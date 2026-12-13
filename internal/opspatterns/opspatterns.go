// Package opspatterns is the Go port of gembridge_companion.ops_patterns:
// four small, pure, stdlib-only decision helpers (tunnel watchdog,
// per-worker quota readiness, delivery receipts, safe self-update).
//
// Design rules shared by all four patterns, as in Python:
//
//   - Decision only, never side effects. Nothing here restarts a
//     service, spends quota, rotates accounts, downloads code, or
//     executes an update. Callers act on the returned decision.
//   - Fail closed. Ambiguous or invalid input returns an error
//     (Python ValueError) instead of being guessed at.
//   - Every decision that matters carries a SHA-256 receipt over its
//     canonical JSON (Python json.dumps with sort_keys, compact
//     separators, ensure_ascii=False), so receipts match the Python
//     implementation byte for byte on JSON-like inputs.
//
// Functions returning a Python dict return map[string]any with the
// same keys; Python None is nil.
package opspatterns

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	sha256Re  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	versionRe = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(?:[-+].*)?$`)
	verdicts  = map[string]bool{
		"approved": true, "approved_with_observations": true,
		"rejected": true, "fix_before_apply": true,
	}
)

func receiptHash(payload map[string]any) string {
	sum := sha256.Sum256([]byte(canonicalJSON(payload)))
	return hex.EncodeToString(sum[:])
}

func nonNegativeInt(value any, name string) (int, error) {
	n, ok := asInt(value)
	if !ok || n < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer", name)
	}
	return n, nil
}

func checkNonNegative(value int, name string) error {
	if value < 0 {
		return fmt.Errorf("%s must be a non-negative integer", name)
	}
	return nil
}

// WatchdogDecision mirrors watchdog_decision. Python defaults are
// restartsUsed=0, maxRestarts=3, baseBackoffSeconds=5,
// maxBackoffSeconds=300, failureThreshold=3; pass them explicitly.
//
// Below failureThreshold consecutive failures the service is only
// watched. At or above it, a restart is advised with exponential
// backoff (base * 2**restartsUsed, capped). Once maxRestarts restarts
// have been spent without recovery, the decision escalates to a human.
func WatchdogDecision(consecutiveFailures, restartsUsed, maxRestarts,
	baseBackoffSeconds, maxBackoffSeconds, failureThreshold int) (map[string]any, error) {
	for _, f := range []struct {
		value int
		name  string
	}{
		{consecutiveFailures, "consecutive_failures"},
		{restartsUsed, "restarts_used"},
		{maxRestarts, "max_restarts"},
		{baseBackoffSeconds, "base_backoff_seconds"},
		{maxBackoffSeconds, "max_backoff_seconds"},
		{failureThreshold, "failure_threshold"},
	} {
		if err := checkNonNegative(f.value, f.name); err != nil {
			return nil, err
		}
	}
	if failureThreshold == 0 {
		return nil, fmt.Errorf("failure_threshold must be at least 1")
	}
	if baseBackoffSeconds == 0 || maxBackoffSeconds < baseBackoffSeconds {
		return nil, fmt.Errorf("require 0 < base_backoff_seconds <= max_backoff_seconds")
	}

	var action string
	var backoff int
	switch {
	case consecutiveFailures < failureThreshold:
		action, backoff = "watch", 0
	case restartsUsed >= maxRestarts:
		action, backoff = "escalate", maxBackoffSeconds
	default:
		action = "restart"
		backoff = baseBackoffSeconds
		for i := 0; i < restartsUsed && backoff < maxBackoffSeconds; i++ {
			backoff *= 2     // capped below; loop exits once at/over cap
			if backoff < 0 { // overflow guard for absurd inputs
				backoff = maxBackoffSeconds
				break
			}
		}
		if backoff > maxBackoffSeconds {
			backoff = maxBackoffSeconds
		}
	}
	remaining := maxRestarts - restartsUsed
	if remaining < 0 {
		remaining = 0
	}
	decision := map[string]any{
		"action":               action,
		"backoff_seconds":      backoff,
		"consecutive_failures": consecutiveFailures,
		"restarts_used":        restartsUsed,
		"restarts_remaining":   remaining,
		"healthy":              consecutiveFailures == 0,
	}
	decision["receipt_sha256"] = receiptHash(decision)
	return decision, nil
}

// QuotaReadiness mirrors quota_readiness: per-worker quota readiness
// without any account rotation. Each worker is
// {"name", "budget", "used", "reserve"} in the same unit; reserve
// defaults to 0 only when the key is absent (a present nil fails
// closed, as in Python). A worker is "ready" while usage stays below
// budget minus reserve, "degraded" once it eats into the reserve, and
// "exhausted" at or beyond budget. An exhausted worker simply stops
// being assigned work; nothing suggests rotating accounts.
func QuotaReadiness(workers []map[string]any) (map[string]any, error) {
	if len(workers) == 0 {
		return nil, fmt.Errorf("workers must be a non-empty list")
	}
	rows := []map[string]any{}
	seen := map[string]bool{}
	for _, entry := range workers {
		if entry == nil {
			return nil, fmt.Errorf("each worker must be an object")
		}
		name := strings.TrimSpace(pyStrOrEmpty(entry["name"]))
		if name == "" || seen[name] {
			return nil, fmt.Errorf("worker names must be non-empty and unique")
		}
		seen[name] = true
		budget, err := nonNegativeInt(entry["budget"], "budget")
		if err != nil {
			return nil, err
		}
		used, err := nonNegativeInt(entry["used"], "used")
		if err != nil {
			return nil, err
		}
		reserveValue, present := entry["reserve"]
		if !present {
			reserveValue = 0
		}
		reserve, err := nonNegativeInt(reserveValue, "reserve")
		if err != nil {
			return nil, err
		}
		if budget == 0 {
			return nil, fmt.Errorf("budget must be positive for %s", name)
		}
		if reserve > budget {
			return nil, fmt.Errorf("reserve exceeds budget for %s", name)
		}
		remaining := budget - used
		var status string
		switch {
		case remaining <= 0:
			status = "exhausted"
		case remaining <= reserve:
			status = "degraded"
		default:
			status = "ready"
		}
		rows = append(rows, map[string]any{
			"name": name, "budget": budget, "used": used,
			"reserve":               reserve,
			"remaining":             maxInt(0, remaining),
			"usable_before_reserve": maxInt(0, remaining-reserve),
			"status":                status,
			"assignable":            status != "exhausted",
		})
	}
	namesWith := func(status string) []string {
		out := []string{}
		for _, r := range rows {
			if r["status"] == status {
				out = append(out, r["name"].(string))
			}
		}
		return out
	}
	assignable := []string{}
	for _, r := range rows {
		if r["assignable"].(bool) {
			assignable = append(assignable, r["name"].(string))
		}
	}
	summary := map[string]any{
		"workers":    rows,
		"ready":      namesWith("ready"),
		"degraded":   namesWith("degraded"),
		"exhausted":  namesWith("exhausted"),
		"assignable": assignable,
	}
	summary["receipt_sha256"] = receiptHash(summary)
	return summary, nil
}

// DeliveryReceipt mirrors delivery_receipt: a verifiable delivery
// receipt binding mission, producer, verifier, verdict and evidence
// hashes under one SHA-256. Producer must differ from verifier.
func DeliveryReceipt(missionID, producer, verifier, verdict string,
	evidenceSHA256 []string, notes string) (map[string]any, error) {
	evidence := make([]any, len(evidenceSHA256))
	for i, e := range evidenceSHA256 {
		evidence[i] = e
	}
	return deliveryReceipt(missionID, producer, verifier, verdict, evidence, notes)
}

func deliveryReceipt(missionID, producer, verifier, verdict string,
	evidenceSHA256 []any, notes string) (map[string]any, error) {
	mission := strings.TrimSpace(missionID)
	prod := strings.TrimSpace(producer)
	ver := strings.TrimSpace(verifier)
	if mission == "" || prod == "" || ver == "" {
		return nil, fmt.Errorf("mission_id, producer and verifier are required")
	}
	if prod == ver {
		return nil, fmt.Errorf("producer and verifier must differ")
	}
	verdictNorm := strings.ToLower(strings.TrimSpace(verdict))
	if !verdicts[verdictNorm] {
		return nil, fmt.Errorf("verdict must be one of %v", sortedKeys(verdicts))
	}
	if len(evidenceSHA256) == 0 {
		return nil, fmt.Errorf("evidence_sha256 must be a non-empty list")
	}
	evidence := []string{}
	for _, item := range evidenceSHA256 {
		digest := strings.ToLower(strings.TrimSpace(pyStrOrEmpty(item)))
		if !sha256Re.MatchString(digest) {
			return nil, fmt.Errorf("each evidence entry must be a SHA-256 hex")
		}
		evidence = append(evidence, digest)
	}
	receipt := map[string]any{
		"mission_id": mission, "producer": prod, "verifier": ver,
		"verdict": verdictNorm, "evidence_sha256": evidence,
		"notes": notes,
	}
	receipt["receipt_sha256"] = receiptHash(receipt)
	return receipt, nil
}

// VerifyDeliveryReceipt mirrors verify_delivery_receipt: recompute a
// receipt's hash and report validity, never mutating the input.
// Structural rules are re-checked by rebuilding through the
// constructor, so a structurally invalid receipt is an error.
func VerifyDeliveryReceipt(receipt map[string]any) (map[string]any, error) {
	if receipt == nil {
		return nil, fmt.Errorf("receipt must be an object")
	}
	claimed := strings.ToLower(strings.TrimSpace(pyStrOrEmpty(receipt["receipt_sha256"])))
	var evidence []any
	switch e := receipt["evidence_sha256"].(type) {
	case []any:
		evidence = e
	case []string:
		for _, s := range e {
			evidence = append(evidence, s)
		}
	case string:
		// Python iterates the string character by character, which
		// then fails the SHA-256 check in the constructor.
		for _, r := range e {
			evidence = append(evidence, string(r))
		}
	default:
		if list, ok := asList(e); ok {
			evidence = list
		}
	}
	rebuilt, err := deliveryReceipt(
		pyStrOrEmpty(receipt["mission_id"]),
		pyStrOrEmpty(receipt["producer"]),
		pyStrOrEmpty(receipt["verifier"]),
		pyStrOrEmpty(receipt["verdict"]),
		evidence,
		pyStrOrEmpty(receipt["notes"]),
	)
	if err != nil {
		return nil, err
	}
	var claimedValue any
	if claimed != "" {
		claimedValue = claimed
	}
	return map[string]any{
		"valid":           claimed != "" && claimed == rebuilt["receipt_sha256"],
		"claimed_sha256":  claimedValue,
		"computed_sha256": rebuilt["receipt_sha256"],
		"mission_id":      rebuilt["mission_id"],
		"verdict":         rebuilt["verdict"],
	}, nil
}

// SelfUpdateCheck mirrors self_update_check: decide whether a
// candidate update may even be proposed. It never downloads or
// executes anything. A candidate is only "propose"d when strictly
// newer, its artifact hash matches, and a signature is present; even
// then may_apply stays false until human approval is passed in.
func SelfUpdateCheck(currentVersion, candidateVersion, expectedSHA256,
	actualSHA256 string, signaturePresent, approved bool) (map[string]any, error) {
	current, err := parseVersion(currentVersion, "current_version")
	if err != nil {
		return nil, err
	}
	candidate, err := parseVersion(candidateVersion, "candidate_version")
	if err != nil {
		return nil, err
	}
	expected := strings.ToLower(strings.TrimSpace(expectedSHA256))
	actual := strings.ToLower(strings.TrimSpace(actualSHA256))
	if !sha256Re.MatchString(expected) || !sha256Re.MatchString(actual) {
		return nil, fmt.Errorf("expected_sha256 and actual_sha256 must be SHA-256 hex digests")
	}
	reasons := []string{}
	if compareVersion(candidate, current) <= 0 {
		reasons = append(reasons, "candidate is not newer than current")
	}
	if expected != actual {
		reasons = append(reasons, "artifact hash does not match expected hash")
	}
	if !signaturePresent {
		reasons = append(reasons, "no signature present")
	}
	propose := len(reasons) == 0
	action := "reject"
	if propose {
		action = "propose"
	}
	decision := map[string]any{
		"current_version":         strings.Join(current[:], "."),
		"candidate_version":       strings.Join(candidate[:], "."),
		"action":                  action,
		"reasons":                 reasons,
		"may_apply":               propose && approved,
		"requires_human_approval": propose && !approved,
		"auto_execute":            false,
	}
	decision["receipt_sha256"] = receiptHash(decision)
	return decision, nil
}

// parseVersion returns the three numeric components normalised (no
// leading zeros), so arbitrarily large components compare correctly.
func parseVersion(value, name string) ([3]string, error) {
	m := versionRe.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return [3]string{}, fmt.Errorf("%s must look like MAJOR.MINOR.PATCH", name)
	}
	var out [3]string
	for i := 0; i < 3; i++ {
		part := strings.TrimLeft(m[i+1], "0")
		if part == "" {
			part = "0"
		}
		out[i] = part
	}
	return out, nil
}

func compareVersion(a, b [3]string) int {
	for i := 0; i < 3; i++ {
		if len(a[i]) != len(b[i]) {
			if len(a[i]) < len(b[i]) {
				return -1
			}
			return 1
		}
		if c := strings.Compare(a[i], b[i]); c != 0 {
			return c
		}
	}
	return 0
}

// ---- Python-semantics helpers (duplicated per package by design) ----

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// asInt accepts Go integer types, integral json.Number, and integral
// float64 (JSON-decoded maps). Booleans and non-integral numbers are
// rejected, mirroring Python's isinstance(value, int) check that also
// excludes bool.
func asInt(v any) (int, bool) {
	switch t := v.(type) {
	case bool:
		return 0, false
	case int:
		return t, true
	case int64:
		return int(t), true
	case float64:
		if t == math.Trunc(t) && !math.IsInf(t, 0) && !math.IsNaN(t) {
			return int(t), true
		}
		return 0, false
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return int(i), true
		}
		return 0, false
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		f := rv.Float()
		if f == math.Trunc(f) && !math.IsInf(f, 0) && !math.IsNaN(f) {
			return int(f), true
		}
	}
	return 0, false
}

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

// pyStrOrEmpty mirrors str(value or "").
func pyStrOrEmpty(v any) string {
	if !truthy(v) {
		return ""
	}
	return pyStr(v)
}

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
		s := strconv.FormatFloat(f, 'e', -1, 64)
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

// canonicalJSON mirrors json.dumps(v, sort_keys=True,
// separators=(",", ":"), ensure_ascii=False).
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
						b.WriteByte(',')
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
		writeJSONString(b, pyStr(v))
	}
}

func writeCanonicalMap(b *strings.Builder, m map[string]any) {
	keys := sortedKeys(m)
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		writeJSONString(b, k)
		b.WriteByte(':')
		writeCanonical(b, m[k])
	}
	b.WriteByte('}')
}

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
