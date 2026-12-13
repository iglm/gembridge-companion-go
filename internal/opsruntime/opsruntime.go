// Package opsruntime is the Go port of gembridge_companion.ops_runtime:
// the wired observation runtime for the ops patterns (observation
// phase). It adds the sensor, clock and persistence that the pure
// decision helpers in opspatterns deliberately lack, while keeping
// the actuator out: the watchdog here is dry-run only. Nothing in
// this package restarts a service, touches systemd, reads
// credentials, or executes downloaded code. It only
//
//   - observes live companion state (mission queue, quota ledger),
//   - detects stalled missions against an explicit clock,
//   - appends hash-chained records (observations, delivery receipts)
//     to JSONL files under the companion state directory, and
//   - reports what a watchdog would do, with executed=false.
//
// Fail-closed rules, as in Python: corrupt or tampered persisted
// state returns an error instead of being silently treated as empty;
// timestamps must be timezone-aware; unknown mission statuses and
// unparsable timestamps are reported as stalled-unknown, never as
// healthy.
//
// Functions returning a Python dict return map[string]any with the
// same keys; Python None is nil, ValueError becomes an error.
// Canonical JSON matches Python json.dumps(sort_keys=True,
// separators=(",", ":"), ensure_ascii=False), so record hashes and
// receipts verify across the Python and Go implementations.
package opsruntime

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/iglm/gembridge-companion-go/internal/opspatterns"
)

// Statuses (English MCP names) that can stall. "done" never stalls
// by age.
var (
	activeStatuses = map[string]bool{
		"preparing": true, "ready": true, "in-progress": true,
		"blocked": true, "in-verification": true,
	}
	knownStatuses = func() map[string]bool {
		out := map[string]bool{"done": true}
		for s := range activeStatuses {
			out[s] = true
		}
		return out
	}()
)

const genesis = "0000000000000000000000000000000000000000000000000000000000000000"

func shaOf(payload map[string]any) string {
	sum := sha256.Sum256([]byte(canonicalJSON(payload)))
	return hex.EncodeToString(sum[:])
}

// ParseClock mirrors parse_clock: resolve the observation clock;
// injected clocks are labelled. An explicit nowISO (replay/tests) or
// a clock callable wins over the system clock so stall detection is
// reproducible. Naive or unparsable timestamps fail closed. The
// returned map holds "now" as a time.Time in UTC, "now_iso" in
// Python isoformat() shape, and "clock_source".
//
// Go's time.Time always carries a location, so a clock callable
// cannot express Python's naive datetime; its result is taken as
// timezone-aware and converted to UTC.
func ParseClock(nowISO string, clock func() time.Time) (map[string]any, error) {
	var now time.Time
	source := "system"
	switch {
	case nowISO != "":
		parsed, aware, ok := parseISO(nowISO)
		if !ok {
			return nil, fmt.Errorf("now_iso is not ISO-8601: %q", nowISO)
		}
		if !aware {
			return nil, fmt.Errorf("clock must return a timezone-aware datetime")
		}
		now, source = parsed, "injected"
	case clock != nil:
		now, source = clock(), "injected"
	default:
		now = time.Now().UTC()
	}
	now = now.UTC()
	return map[string]any{
		"now": now, "now_iso": pyISO(now), "clock_source": source,
	}, nil
}

// parseTS mirrors _parse_ts: nil-equivalent (ok=false) for anything
// unparsable or naive.
func parseTS(value any) (time.Time, bool) {
	s, isStr := value.(string)
	if !isStr {
		// Python str(value) then fromisoformat; only ISO strings parse.
		s = pyStr(value)
	}
	parsed, aware, ok := parseISO(s)
	if !ok || !aware {
		return time.Time{}, false
	}
	return parsed.UTC(), true
}

// ---- hash-chained JSONL ----

// ReadRecords mirrors read_records: read and verify a hash-chained
// JSONL file; tampering is an error. A missing (or non-regular) file
// reads as empty, as in Python. Numbers are decoded as json.Number
// so record hashes verify byte-for-byte against Python-written files.
func ReadRecords(path string) ([]map[string]any, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return []map[string]any{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(path)
	records := []map[string]any{}
	prev := genesis
	lines := splitLines(string(data))
	for i, line := range lines {
		lineno := i + 1
		if strings.TrimSpace(line) == "" {
			return nil, fmt.Errorf("%s:%d: blank record line", name, lineno)
		}
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		var record map[string]any
		if err := dec.Decode(&record); err != nil || record == nil {
			// Distinguish "not an object" from corrupt JSON like Python.
			var anyValue any
			dec2 := json.NewDecoder(strings.NewReader(line))
			dec2.UseNumber()
			if err2 := dec2.Decode(&anyValue); err2 == nil {
				return nil, fmt.Errorf("%s:%d: record not an object", name, lineno)
			}
			return nil, fmt.Errorf("%s:%d: corrupt JSON record", name, lineno)
		}
		body := make(map[string]any, len(record))
		for k, v := range record {
			if k != "record_sha256" {
				body[k] = v
			}
		}
		if seq, ok := asInt(record["seq"]); !ok || seq != lineno {
			return nil, fmt.Errorf("%s:%d: sequence gap", name, lineno)
		}
		if record["prev_sha256"] != prev {
			return nil, fmt.Errorf("%s:%d: chain break", name, lineno)
		}
		if record["record_sha256"] != shaOf(body) {
			return nil, fmt.Errorf("%s:%d: record hash mismatch", name, lineno)
		}
		prev = record["record_sha256"].(string)
		records = append(records, record)
	}
	return records, nil
}

// AppendRecord mirrors append_record: append one hash-chained record
// under lock, fsync before return. It refuses to extend a broken
// chain. The lock is ".<name>.lock" beside the file (5s timeout,
// 20ms poll, matching mission_queue.file_lock's defaults): flock on
// Unix, where the lock file remains after release exactly as with
// Python's fcntl path, so state directories created by the Python
// companion keep working; an O_EXCL spin lock elsewhere.
func AppendRecord(path, kind string, payload map[string]any, nowISO string) (map[string]any, error) {
	if strings.TrimSpace(kind) == "" {
		return nil, fmt.Errorf("record kind is required")
	}
	if payload == nil {
		return nil, fmt.Errorf("record payload must be an object")
	}
	if _, ok := parseTS(nowISO); !ok {
		return nil, fmt.Errorf("now_iso must be timezone-aware ISO-8601")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return nil, err
	}
	unlock, err := fileLock(filepath.Join(dir, "."+filepath.Base(path)+".lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()

	existing, err := ReadRecords(path) // refuse to extend a broken chain
	if err != nil {
		return nil, err
	}
	prev := genesis
	if len(existing) > 0 {
		prev = existing[len(existing)-1]["record_sha256"].(string)
	}
	record := map[string]any{
		"seq":         len(existing) + 1,
		"kind":        strings.TrimSpace(kind),
		"recorded_at": nowISO,
		"prev_sha256": prev,
		"payload":     payload,
	}
	record["record_sha256"] = shaOf(record)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
	if err != nil {
		return nil, err
	}
	w := bufio.NewWriter(f)
	if _, err := w.WriteString(canonicalJSON(record) + "\n"); err != nil {
		f.Close()
		return nil, err
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return record, nil
}

// ---- stall sensor ----

// ObserveMissions mirrors observe_missions: classify live missions
// as fresh/stalled against now. Age is measured from updated_at
// (falling back to created_at). An expired claim lease stalls an
// in-progress mission immediately. Unparsable timestamps or unknown
// statuses are stalled-unknown: absence of evidence is never health.
func ObserveMissions(missions []map[string]any, now time.Time, staleAfterSeconds int) (map[string]any, error) {
	if staleAfterSeconds <= 0 {
		return nil, fmt.Errorf("stale_after_seconds must be a positive integer")
	}
	rows := []map[string]any{}
	for _, mission := range missions {
		if mission == nil {
			return nil, fmt.Errorf("each mission must be an object")
		}
		status := strings.TrimSpace(pyStrOrEmpty(mission["status"]))
		stampValue := mission["updated_at"]
		if !truthy(stampValue) {
			stampValue = mission["created_at"]
		}
		stamp, stampOK := parseTS(stampValue)
		var ageValue any
		age := 0
		if stampOK {
			age = int(now.Sub(stamp).Seconds()) // truncates toward zero
			ageValue = age
		}
		reasons := []string{}
		if !knownStatuses[status] {
			reasons = append(reasons, fmt.Sprintf("unknown status %q", status))
		}
		if !stampOK {
			reasons = append(reasons, "unparsable updated_at/created_at")
		} else if age < 0 {
			reasons = append(reasons, "timestamp in the future")
		}
		if lease, ok := mission["claim_lease"].(map[string]any); ok &&
			status == "in-progress" && truthy(lease["expires_at"]) {
			expiry, expiryOK := parseTS(lease["expires_at"])
			switch {
			case !expiryOK:
				reasons = append(reasons, "unparsable claim lease expiry")
			case !expiry.After(now):
				reasons = append(reasons, "claim lease expired")
			}
		}
		stalled := len(reasons) > 0 ||
			(activeStatuses[status] && stampOK && age > staleAfterSeconds)
		if stalled && len(reasons) == 0 {
			reasons = append(reasons,
				fmt.Sprintf("no update for %ds (> %ds)", age, staleAfterSeconds))
		}
		if status == "done" {
			stalled = len(reasons) > 0
		}
		rows = append(rows, map[string]any{
			"mission_id":  pyStrOrEmpty(mission["mission_id"]),
			"batch_id":    pyStrOrEmpty(mission["batch_id"]),
			"owner":       pyStrOrEmpty(mission["owner"]),
			"status":      status,
			"age_seconds": ageValue,
			"stalled":     stalled,
			"reasons":     reasons,
		})
	}
	stalledIDs := []string{}
	active := 0
	for _, r := range rows {
		if activeStatuses[r["status"].(string)] {
			active++
		}
		if r["stalled"].(bool) {
			stalledIDs = append(stalledIDs, r["mission_id"].(string))
		}
	}
	summary := map[string]any{
		"missions_total": len(rows),
		"active":         active,
		"stalled":        stalledIDs,
		"stalled_count":  len(stalledIDs),
		"healthy":        len(stalledIDs) == 0,
		"missions":       rows,
	}
	summary["receipt_sha256"] = shaOf(summary)
	return summary, nil
}

// TrailingUnhealthy mirrors trailing_unhealthy: consecutive unhealthy
// observations at the tail of the chain.
func TrailingUnhealthy(records []map[string]any) int {
	count := 0
	for i := len(records) - 1; i >= 0; i-- {
		record := records[i]
		payload, _ := record["payload"].(map[string]any)
		healthy, isBool := payload["healthy"].(bool)
		if record["kind"] == "observation" && isBool && !healthy {
			count++
		} else {
			break
		}
	}
	return count
}

// WatchdogDryRun mirrors watchdog_dry_run: the watchdog decision with
// the actuator deliberately disconnected. Python defaults are
// restartsUsed=0, maxRestarts=3, baseBackoffSeconds=5,
// maxBackoffSeconds=300, failureThreshold=3; pass them explicitly.
// would_restart reports intent only; executed is always false.
func WatchdogDryRun(healthy bool, priorUnhealthy, restartsUsed, maxRestarts,
	baseBackoffSeconds, maxBackoffSeconds, failureThreshold int) (map[string]any, error) {
	failures := 0
	if !healthy {
		failures = priorUnhealthy + 1
	}
	decision, err := opspatterns.WatchdogDecision(failures, restartsUsed,
		maxRestarts, baseBackoffSeconds, maxBackoffSeconds, failureThreshold)
	if err != nil {
		return nil, err
	}
	decision["mode"] = "dry-run"
	decision["executed"] = false
	decision["would_restart"] = decision["action"] == "restart"
	decision["actuator"] = "none-dry-run"
	decision["systemd_touched"] = false
	decision["consecutive_unhealthy_observations"] = failures
	return decision, nil
}

// ---- live quota readiness ----

// LiveQuotaReadiness mirrors live_quota_readiness: readiness from
// persisted quota-ledger entries, not caller claims. Usage is summed
// per mission_id; budgets come from the operator-supplied map. A
// mission with usage but no budget, corrupt entries, future
// timestamps, or data older than maxDataAgeSeconds (nil = no limit)
// all fail closed. The receipt_sha256 is the one computed by
// quota_readiness before the source/age fields are added, as in
// Python.
func LiveQuotaReadiness(entries []map[string]any, budgets map[string]any,
	reserve int, now time.Time, maxDataAgeSeconds *int) (map[string]any, error) {
	if len(entries) == 0 {
		return nil, fmt.Errorf("quota ledger is empty; no live data to classify")
	}
	if len(budgets) == 0 {
		return nil, fmt.Errorf("budgets map {mission_id: budget} is required for live readiness")
	}
	used := map[string]int{}
	var latest time.Time
	haveLatest := false
	for _, entry := range entries {
		if entry == nil {
			return nil, fmt.Errorf("quota ledger entry is not an object")
		}
		missionID := strings.TrimSpace(pyStrOrEmpty(entry["mission_id"]))
		tokens, tokensOK := asInt(entry["tokens"])
		if missionID == "" || !tokensOK || tokens < 0 {
			return nil, fmt.Errorf("quota ledger entry lacks mission_id/tokens")
		}
		stamp, stampOK := parseTS(entry["timestamp"])
		if !stampOK {
			return nil, fmt.Errorf("quota ledger entry has unparsable timestamp")
		}
		if stamp.After(now) {
			return nil, fmt.Errorf("quota ledger entry timestamp in the future")
		}
		if !haveLatest || stamp.After(latest) {
			latest, haveLatest = stamp, true
		}
		used[missionID] += tokens
	}
	missing := []string{}
	for missionID := range used {
		if _, ok := budgets[missionID]; !ok {
			missing = append(missing, missionID)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("no budget configured for missions: %v", missing)
	}
	names := make([]string, 0, len(budgets))
	for name := range budgets {
		names = append(names, name)
	}
	sort.Strings(names)
	workers := make([]map[string]any, 0, len(names))
	for _, name := range names {
		workers = append(workers, map[string]any{
			"name": name, "budget": budgets[name],
			"used": used[name], "reserve": reserve,
		})
	}
	result, err := opspatterns.QuotaReadiness(workers)
	if err != nil {
		return nil, err
	}
	var dataAge any
	ageSeconds := 0
	if haveLatest {
		ageSeconds = int(now.Sub(latest).Seconds())
		dataAge = ageSeconds
	}
	if maxDataAgeSeconds != nil {
		if *maxDataAgeSeconds <= 0 {
			return nil, fmt.Errorf("max_data_age_seconds must be positive")
		}
		if haveLatest && ageSeconds > *maxDataAgeSeconds {
			return nil, fmt.Errorf(
				"quota data is %ds old (> %ds); refusing stale readiness",
				ageSeconds, *maxDataAgeSeconds)
		}
	}
	var latestValue any
	if haveLatest {
		latestValue = pyISO(latest)
	}
	result["source"] = "quota-ledger"
	result["entries"] = len(entries)
	result["data_age_seconds"] = dataAge
	result["latest_entry_at"] = latestValue
	return result, nil
}

// ---- persistent receipts ----

// PersistDeliveryReceipt mirrors persist_delivery_receipt: verify,
// then append a delivery receipt to the hash chain. An invalid
// receipt is refused and nothing is written.
func PersistDeliveryReceipt(path string, receipt map[string]any, nowISO string) (map[string]any, error) {
	check, err := opspatterns.VerifyDeliveryReceipt(receipt)
	if err != nil {
		return nil, err
	}
	if check["valid"] != true {
		return nil, fmt.Errorf("refusing to persist an invalid delivery receipt")
	}
	record, err := AppendRecord(path, "delivery_receipt", receipt, nowISO)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"persisted":      true,
		"seq":            record["seq"],
		"record_sha256":  record["record_sha256"],
		"receipt_sha256": receipt["receipt_sha256"],
	}, nil
}

// ListDeliveryReceipts mirrors list_delivery_receipts: list persisted
// receipts (optionally filtered by missionID; "" lists all),
// re-verifying the chain and each receipt.
func ListDeliveryReceipts(path, missionID string) (map[string]any, error) {
	records, err := ReadRecords(path)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	allValid := true
	for _, record := range records {
		if record["kind"] != "delivery_receipt" {
			continue
		}
		receipt, _ := record["payload"].(map[string]any)
		if receipt == nil {
			receipt = map[string]any{}
		}
		if missionID != "" && receipt["mission_id"] != missionID {
			continue
		}
		check, err := opspatterns.VerifyDeliveryReceipt(receipt)
		if err != nil {
			return nil, err
		}
		valid := check["valid"] == true
		if !valid {
			allValid = false
		}
		rows = append(rows, map[string]any{
			"seq":           record["seq"],
			"recorded_at":   record["recorded_at"],
			"record_sha256": record["record_sha256"],
			"receipt":       receipt,
			"valid":         valid,
		})
	}
	return map[string]any{
		"receipts":    rows,
		"count":       len(rows),
		"chain_valid": true,
		"all_valid":   allValid,
	}, nil
}

// ---- Python-semantics helpers (duplicated per package by design) ----

func splitLines(text string) []string {
	lines := []string{}
	start := 0
	i := 0
	for i < len(text) {
		r, size := decodeRune(text[i:])
		switch r {
		case '\n', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
			lines = append(lines, text[start:i])
			i += size
			start = i
		case '\r':
			lines = append(lines, text[start:i])
			i += size
			if i < len(text) && text[i] == '\n' {
				i++
			}
			start = i
		default:
			i += size
		}
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

func decodeRune(s string) (rune, int) {
	return utf8.DecodeRuneInString(s)
}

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

// pyISO mirrors datetime.isoformat().
func pyISO(t time.Time) string {
	base := t.Format("2006-01-02T15:04:05")
	if micros := t.Nanosecond() / 1000; micros != 0 {
		base += fmt.Sprintf(".%06d", micros)
	}
	_, offset := t.Zone()
	sign := "+"
	if offset < 0 {
		sign, offset = "-", -offset
	}
	return fmt.Sprintf("%s%s%02d:%02d", base, sign, offset/3600, (offset%3600)/60)
}

// parseISO mirrors datetime.fromisoformat(value.replace("Z", "+00:00")).
func parseISO(value string) (time.Time, bool, bool) {
	s := strings.ReplaceAll(value, "Z", "+00:00")
	awareLayouts := []string{
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02T15:04Z07:00",
		"2006-01-02T15:04:05.999999999Z0700",
		"2006-01-02T15:04:05.999999999Z07",
	}
	for _, layout := range awareLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true, true
		}
	}
	naiveLayouts := []string{
		"2006-01-02T15:04:05.999999999",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02T15:04",
		"2006-01-02",
	}
	for _, layout := range naiveLayouts {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t, false, true
		}
	}
	return time.Time{}, false, false
}

// canonicalJSON mirrors json.dumps(v, sort_keys=True,
// separators=(",", ":"), ensure_ascii=False).
func canonicalJSON(v any) string {
	var b bytes.Buffer
	writeCanonical(&b, v)
	return b.String()
}

func writeCanonical(b *bytes.Buffer, v any) {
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

func writeCanonicalMap(b *bytes.Buffer, m map[string]any) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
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

func writeJSONString(b *bytes.Buffer, s string) {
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
