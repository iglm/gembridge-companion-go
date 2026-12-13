package opsruntime

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/iglm/gembridge-companion-go/internal/opspatterns"
)

var now = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

const hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func mission(id, status string, ageSeconds int, extra map[string]any) map[string]any {
	stamp := pyISO(now.Add(-time.Duration(ageSeconds) * time.Second))
	out := map[string]any{
		"mission_id": id, "batch_id": "B1", "owner": "w1",
		"status": status, "created_at": stamp, "updated_at": stamp,
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func TestParseClockInjected(t *testing.T) {
	out, err := ParseClock("2026-12-11T12:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out["clock_source"] != "injected" || !out["now"].(time.Time).Equal(now) ||
		out["now_iso"] != "2026-12-11T12:00:00+00:00" {
		t.Fatalf("clock: %v", out)
	}
	out, err = ParseClock("", func() time.Time { return now })
	if err != nil || out["clock_source"] != "injected" {
		t.Fatalf("callable clock: %v %v", out, err)
	}
	out, err = ParseClock("", nil)
	if err != nil || out["clock_source"] != "system" {
		t.Fatalf("system clock: %v %v", out, err)
	}
}

func TestParseClockFailsClosed(t *testing.T) {
	for _, bad := range []string{"2026-12-11T12:00:00", "not-a-date", "2026-12-11"} {
		if _, err := ParseClock(bad, nil); err == nil {
			t.Fatalf("naive/bad clock %q accepted", bad)
		}
	}
}

func TestObserveMissionsFreshAndStaleParity(t *testing.T) {
	out, err := ObserveMissions([]map[string]any{mission("M1", "in-progress", 60, nil)}, now, 3600)
	if err != nil || out["healthy"] != true || len(out["stalled"].([]string)) != 0 {
		t.Fatalf("fresh: %v %v", out, err)
	}
	out, err = ObserveMissions([]map[string]any{mission("M1", "in-progress", 7200, nil)}, now, 3600)
	if err != nil {
		t.Fatal(err)
	}
	if out["healthy"] != false || !reflect.DeepEqual(out["stalled"], []string{"M1"}) {
		t.Fatalf("stale: %v", out)
	}
	row := out["missions"].([]map[string]any)[0]
	if row["age_seconds"] != 7200 ||
		!strings.Contains(row["reasons"].([]string)[0], "no update") {
		t.Fatalf("stale row: %v", row)
	}
	// Receipt hash computed from the Python implementation.
	want := "925a608fde89ffd4406f123b0f23eefa5cbd9d2b2432ed033cbf95bd9153574f"
	if out["receipt_sha256"] != want {
		t.Fatalf("receipt = %v, want %v", out["receipt_sha256"], want)
	}
}

func TestObserveMissionsDoneLeaseUnknown(t *testing.T) {
	out, err := ObserveMissions([]map[string]any{mission("M1", "done", 999999, nil)}, now, 60)
	if err != nil || out["healthy"] != true {
		t.Fatalf("done: %v %v", out, err)
	}
	lease := map[string]any{"claim_lease": map[string]any{
		"expires_at": pyISO(now.Add(-time.Second)),
	}}
	out, err = ObserveMissions([]map[string]any{mission("M1", "in-progress", 10, lease)}, now, 3600)
	if err != nil || !reflect.DeepEqual(out["stalled"], []string{"M1"}) {
		t.Fatalf("lease: %v %v", out, err)
	}
	row := out["missions"].([]map[string]any)[0]
	if !strings.Contains(row["reasons"].([]string)[0], "lease expired") {
		t.Fatalf("lease reason: %v", row)
	}
	out, err = ObserveMissions([]map[string]any{
		mission("M1", "mystery", 60, nil),
		{"mission_id": "M2", "batch_id": "B1", "status": "ready", "updated_at": "garbage"},
		mission("M3", "ready", -60, nil), // timestamp in the future
	}, now, 3600)
	if err != nil || out["healthy"] != false || out["stalled_count"] != 3 {
		t.Fatalf("unknown/bad/future: %v %v", out, err)
	}
	for _, bad := range []int{0, -1} {
		if _, err := ObserveMissions(nil, now, bad); err == nil {
			t.Fatalf("threshold %d accepted", bad)
		}
	}
}

func TestHashChainRoundtripParity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "records.jsonl")
	r1, err := AppendRecord(path, "observation",
		map[string]any{"healthy": false, "nota": "ñ"}, pyISO(now))
	if err != nil {
		t.Fatal(err)
	}
	// Record hash computed from the Python implementation.
	if r1["record_sha256"] != "0ab3b511e0a35e19d9cb8850bc7e94f05df2b15aa262a5deb1f662dd5e009506" {
		t.Fatalf("record hash = %v", r1["record_sha256"])
	}
	r2, err := AppendRecord(path, "observation",
		map[string]any{"healthy": true}, pyISO(now))
	if err != nil {
		t.Fatal(err)
	}
	if r2["record_sha256"] != "1a43b69bbae1ae3cfca608a4b8bed38fa67e4985accc2c24b3f20faa95f9edfa" {
		t.Fatalf("record2 hash = %v", r2["record_sha256"])
	}
	records, err := ReadRecords(path)
	if err != nil || len(records) != 2 {
		t.Fatalf("records: %v %v", records, err)
	}
	if seq, _ := asInt(records[1]["seq"]); seq != 2 {
		t.Fatalf("seq: %v", records[1])
	}
	if records[1]["prev_sha256"] != records[0]["record_sha256"] {
		t.Fatalf("chain link: %v", records)
	}
	if got := TrailingUnhealthy(records); got != 0 {
		t.Fatalf("trailing unhealthy = %d, want 0 (healthy tail)", got)
	}
	// The flock lock file remains after release, as with Python's
	// fcntl path; a further append must still succeed.
	if _, err := AppendRecord(path, "observation",
		map[string]any{"healthy": true}, pyISO(now)); err != nil {
		t.Fatalf("append after lock release: %v", err)
	}
}

func TestTrailingUnhealthy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "records.jsonl")
	for _, healthy := range []bool{false, false, true, false} {
		if _, err := AppendRecord(path, "observation",
			map[string]any{"healthy": healthy}, pyISO(now)); err != nil {
			t.Fatal(err)
		}
	}
	records, err := ReadRecords(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := TrailingUnhealthy(records); got != 1 {
		t.Fatalf("trailing = %d, want 1", got)
	}
	if got := TrailingUnhealthy(nil); got != 0 {
		t.Fatalf("empty trailing = %d", got)
	}
}

func TestTamperedAndCorruptChainRefused(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "records.jsonl")
	if _, err := AppendRecord(path, "observation",
		map[string]any{"healthy": true}, pyISO(now)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(data), `"healthy":true`, `"healthy":false`, 1)
	if err := os.WriteFile(path, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRecords(path); err == nil {
		t.Fatal("tampered chain read OK")
	}
	if _, err := AppendRecord(path, "observation",
		map[string]any{"healthy": true}, pyISO(now)); err == nil {
		t.Fatal("extended a broken chain")
	}
	corrupt := filepath.Join(dir, "corrupt.jsonl")
	if err := os.WriteFile(corrupt, []byte("{not json}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRecords(corrupt); err == nil {
		t.Fatal("corrupt line read OK")
	}
	blank := filepath.Join(dir, "blank.jsonl")
	if err := os.WriteFile(blank, []byte("\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRecords(blank); err == nil {
		t.Fatal("blank record line read OK")
	}
	// Missing file reads as empty, as in Python.
	records, err := ReadRecords(filepath.Join(dir, "missing.jsonl"))
	if err != nil || len(records) != 0 {
		t.Fatalf("missing: %v %v", records, err)
	}
}

func TestAppendRecordValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "records.jsonl")
	if _, err := AppendRecord(path, "  ", map[string]any{}, pyISO(now)); err == nil {
		t.Fatal("blank kind accepted")
	}
	if _, err := AppendRecord(path, "observation", nil, pyISO(now)); err == nil {
		t.Fatal("nil payload accepted")
	}
	if _, err := AppendRecord(path, "observation", map[string]any{}, "2026-12-11T12:00:00"); err == nil {
		t.Fatal("naive now_iso accepted")
	}
}

func TestPersistentDeliveryReceipts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	receipt, err := opspatterns.DeliveryReceipt("M1", "producer-a", "verifier-b",
		"approved", []string{hashA}, "")
	if err != nil {
		t.Fatal(err)
	}
	out, err := PersistDeliveryReceipt(path, receipt, pyISO(now))
	if err != nil || out["persisted"] != true || out["seq"] != 1 {
		t.Fatalf("persist: %v %v", out, err)
	}
	listed, err := ListDeliveryReceipts(path, "M1")
	if err != nil || listed["count"] != 1 || listed["all_valid"] != true ||
		listed["chain_valid"] != true {
		t.Fatalf("listed: %v %v", listed, err)
	}
	other, err := ListDeliveryReceipts(path, "ZZ")
	if err != nil || other["count"] != 0 {
		t.Fatalf("filtered: %v %v", other, err)
	}
}

func TestInvalidReceiptNotPersisted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	receipt, err := opspatterns.DeliveryReceipt("M1", "producer-a", "verifier-b",
		"approved", []string{hashA}, "")
	if err != nil {
		t.Fatal(err)
	}
	receipt["verdict"] = "rejected" // tamper after hashing
	if _, err := PersistDeliveryReceipt(path, receipt, pyISO(now)); err == nil {
		t.Fatal("invalid receipt persisted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file written for invalid receipt: %v", err)
	}
}

func TestWatchdogDryRun(t *testing.T) {
	out, err := WatchdogDryRun(false, 2, 0, 3, 5, 300, 3)
	if err != nil {
		t.Fatal(err)
	}
	if out["action"] != "restart" || out["would_restart"] != true ||
		out["executed"] != false || out["systemd_touched"] != false ||
		out["mode"] != "dry-run" || out["actuator"] != "none-dry-run" ||
		out["consecutive_unhealthy_observations"] != 3 {
		t.Fatalf("dry run: %v", out)
	}
	out, err = WatchdogDryRun(true, 9, 0, 3, 5, 300, 3)
	if err != nil || out["action"] != "watch" ||
		out["consecutive_unhealthy_observations"] != 0 {
		t.Fatalf("healthy dry run: %v %v", out, err)
	}
}

func ledgerEntry(tokens, ageSeconds int) map[string]any {
	return map[string]any{
		"mission_id": "M1", "tokens": tokens,
		"timestamp": pyISO(now.Add(-time.Duration(ageSeconds) * time.Second)),
	}
}

func TestLiveQuotaReadinessParity(t *testing.T) {
	out, err := LiveQuotaReadiness(
		[]map[string]any{ledgerEntry(900, 60), ledgerEntry(50, 60)},
		map[string]any{"M1": 1000}, 100, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out["source"] != "quota-ledger" || out["entries"] != 2 ||
		out["data_age_seconds"] != 60 ||
		out["latest_entry_at"] != "2026-12-11T11:59:00+00:00" {
		t.Fatalf("live: %v", out)
	}
	workers := out["workers"].([]map[string]any)
	if workers[0]["used"] != 950 || !reflect.DeepEqual(out["degraded"], []string{"M1"}) {
		t.Fatalf("workers: %v", workers)
	}
	// Single-entry receipt hash computed from Python (receipt is not
	// recomputed after source/age fields are added).
	single, err := LiveQuotaReadiness(
		[]map[string]any{ledgerEntry(950, 60)},
		map[string]any{"M1": 1000}, 100, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "59227ef9a71f4c3881c4927ee229e70369ba76119d4bb5bea304b068bd8a63ad"
	if single["receipt_sha256"] != want {
		t.Fatalf("receipt = %v, want %v", single["receipt_sha256"], want)
	}
}

func TestLiveQuotaReadinessFailsClosed(t *testing.T) {
	maxAge := 3600
	cases := []struct {
		name    string
		entries []map[string]any
		budgets map[string]any
		maxAge  *int
	}{
		{"missing budget", []map[string]any{ledgerEntry(1, 60)}, map[string]any{"OTHER": 10}, nil},
		{"empty ledger", nil, map[string]any{"M1": 10}, nil},
		{"empty budgets", []map[string]any{ledgerEntry(1, 60)}, nil, nil},
		{"stale", []map[string]any{ledgerEntry(1, 7200)}, map[string]any{"M1": 1000}, &maxAge},
		{"future", []map[string]any{ledgerEntry(1, -60)}, map[string]any{"M1": 1000}, nil},
		{"corrupt tokens", []map[string]any{
			{"mission_id": "M1", "tokens": "lots", "timestamp": pyISO(now)},
		}, map[string]any{"M1": 1000}, nil},
		{"bad timestamp", []map[string]any{
			{"mission_id": "M1", "tokens": 1, "timestamp": "garbage"},
		}, map[string]any{"M1": 1000}, nil},
	}
	for _, c := range cases {
		if _, err := LiveQuotaReadiness(c.entries, c.budgets, 0, now, c.maxAge); err == nil {
			t.Fatalf("%s: expected error", c.name)
		}
	}
	zero := 0
	if _, err := LiveQuotaReadiness([]map[string]any{ledgerEntry(1, 60)},
		map[string]any{"M1": 1000}, 0, now, &zero); err == nil {
		t.Fatal("non-positive max age accepted")
	}
}
