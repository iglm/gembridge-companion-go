package opspatterns

import (
	"reflect"
	"strings"
	"testing"
)

const (
	hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hashB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func watchdog(t *testing.T, failures, used, maxRestarts, base, cap, threshold int) map[string]any {
	t.Helper()
	d, err := WatchdogDecision(failures, used, maxRestarts, base, cap, threshold)
	if err != nil {
		t.Fatalf("WatchdogDecision: %v", err)
	}
	return d
}

func TestWatchdogHealthyAndBelowThreshold(t *testing.T) {
	d := watchdog(t, 0, 0, 3, 5, 300, 3)
	if d["action"] != "watch" || d["healthy"] != true || d["backoff_seconds"] != 0 {
		t.Fatalf("healthy: %v", d)
	}
	if got := watchdog(t, 2, 0, 3, 5, 300, 3)["action"]; got != "watch" {
		t.Fatalf("below threshold: %v", got)
	}
}

func TestWatchdogRestartBackoffCapEscalate(t *testing.T) {
	if d := watchdog(t, 3, 0, 3, 5, 300, 3); d["action"] != "restart" || d["backoff_seconds"] != 5 {
		t.Fatalf("threshold: %v", d)
	}
	if d := watchdog(t, 5, 2, 3, 5, 300, 3); d["backoff_seconds"] != 20 {
		t.Fatalf("backoff: %v", d)
	}
	if d := watchdog(t, 9, 2, 10, 100, 300, 3); d["backoff_seconds"] != 300 {
		t.Fatalf("capped: %v", d)
	}
	d := watchdog(t, 9, 3, 3, 5, 300, 3)
	if d["action"] != "escalate" || d["restarts_remaining"] != 0 || d["backoff_seconds"] != 300 {
		t.Fatalf("escalate: %v", d)
	}
}

// Receipt hashes must match the Python implementation byte for byte
// (constants computed from gembridge_companion.ops_patterns).
func TestWatchdogReceiptParityWithPython(t *testing.T) {
	d := watchdog(t, 3, 0, 3, 5, 300, 3)
	want := "8d4395e3ac87531f4b1ed5806d5c9bd07f3cbc9673831bb833fb200ec63f9a54"
	if d["receipt_sha256"] != want {
		t.Fatalf("receipt = %v, want %v", d["receipt_sha256"], want)
	}
	if watchdog(t, 3, 0, 3, 5, 300, 3)["receipt_sha256"] != want {
		t.Fatal("receipt not deterministic")
	}
}

func TestWatchdogInvalidFailsClosed(t *testing.T) {
	cases := [][6]int{
		{-1, 0, 3, 5, 300, 3}, // negative failures
		{3, 0, 3, 5, 300, 0},  // threshold 0
		{3, 0, 3, 0, 300, 3},  // base 0
		{3, 0, 3, 10, 5, 3},   // cap < base
		{3, -1, 3, 5, 300, 3}, // negative restarts used
	}
	for _, c := range cases {
		if _, err := WatchdogDecision(c[0], c[1], c[2], c[3], c[4], c[5]); err == nil {
			t.Fatalf("expected error for %v", c)
		}
	}
}

func TestQuotaReadinessStatuses(t *testing.T) {
	out, err := QuotaReadiness([]map[string]any{
		{"name": "w1", "budget": 100, "used": 10, "reserve": 20},
		{"name": "w2", "budget": 100, "used": 85, "reserve": 20},
		{"name": "w3", "budget": 100, "used": 100, "reserve": 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out["ready"], []string{"w1"}) ||
		!reflect.DeepEqual(out["degraded"], []string{"w2"}) ||
		!reflect.DeepEqual(out["exhausted"], []string{"w3"}) ||
		!reflect.DeepEqual(out["assignable"], []string{"w1", "w2"}) {
		t.Fatalf("statuses: %v", out)
	}
	workers := out["workers"].([]map[string]any)
	if workers[0]["usable_before_reserve"] != 70 {
		t.Fatalf("usable_before_reserve: %v", workers[0])
	}
}

func TestQuotaReadinessParityAndClamp(t *testing.T) {
	out, err := QuotaReadiness([]map[string]any{
		{"name": "w1", "budget": 100, "used": 10, "reserve": 20},
		{"name": "w2", "budget": 100, "used": 85, "reserve": 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "69dd55fdea6d45fdba8465e2406f7fd197f8753ab4ccc2c638b113285f277fcd"
	if out["receipt_sha256"] != want {
		t.Fatalf("receipt = %v, want %v", out["receipt_sha256"], want)
	}
	over, err := QuotaReadiness([]map[string]any{{"name": "w", "budget": 10, "used": 25}})
	if err != nil {
		t.Fatal(err)
	}
	row := over["workers"].([]map[string]any)[0]
	if row["remaining"] != 0 || row["status"] != "exhausted" || row["reserve"] != 0 {
		t.Fatalf("overuse clamp: %v", row)
	}
}

func TestQuotaReadinessInvalidFailsClosed(t *testing.T) {
	bad := [][]map[string]any{
		{},
		{{"name": "", "budget": 1, "used": 0}},
		{{"name": "w", "budget": 0, "used": 0}},
		{{"name": "w", "budget": 10, "used": 0, "reserve": 11}},
		{{"name": "w", "budget": 10, "used": 0}, {"name": "w", "budget": 10, "used": 0}},
		{{"name": "w", "budget": 10, "used": true}},              // bool is not an int
		{{"name": "w", "budget": 10, "used": 1.5}},               // non-integral
		{{"name": "w", "budget": 10, "used": 0, "reserve": nil}}, // present nil reserve
		{{"name": "w", "used": 0}},                               // missing budget
	}
	for i, workers := range bad {
		if _, err := QuotaReadiness(workers); err == nil {
			t.Fatalf("case %d: expected error", i)
		}
	}
}

func TestDeliveryReceiptBuildVerifyParity(t *testing.T) {
	r, err := DeliveryReceipt("M-1", "producer-a", "verifier-b", "approved",
		[]string{hashA, hashB}, "nóte")
	if err != nil {
		t.Fatal(err)
	}
	want := "ffa4802e418a92690005e64b2ce70d1cb0471c9a67c6df205c8ba181da152ca2"
	if r["receipt_sha256"] != want {
		t.Fatalf("receipt = %v, want %v", r["receipt_sha256"], want)
	}
	out, err := VerifyDeliveryReceipt(r)
	if err != nil {
		t.Fatal(err)
	}
	if out["valid"] != true || out["verdict"] != "approved" || out["claimed_sha256"] != want {
		t.Fatalf("verify: %v", out)
	}
}

func TestDeliveryReceiptTamperingDetected(t *testing.T) {
	r, err := DeliveryReceipt("M-1", "producer-a", "verifier-b", "rejected",
		[]string{hashA}, "")
	if err != nil {
		t.Fatal(err)
	}
	r["verdict"] = "approved"
	out, err := VerifyDeliveryReceipt(r)
	if err != nil {
		t.Fatal(err)
	}
	if out["valid"] != false {
		t.Fatalf("tamper not detected: %v", out)
	}
	// Missing claimed hash: valid=false, claimed_sha256=nil.
	delete(r, "receipt_sha256")
	r["verdict"] = "rejected"
	out, err = VerifyDeliveryReceipt(r)
	if err != nil {
		t.Fatal(err)
	}
	if out["valid"] != false || out["claimed_sha256"] != nil {
		t.Fatalf("missing claim: %v", out)
	}
}

func TestDeliveryReceiptInvalidFailsClosed(t *testing.T) {
	if _, err := DeliveryReceipt("M-1", "same", "same", "approved", []string{hashA}, ""); err == nil {
		t.Fatal("producer == verifier accepted")
	}
	for _, tc := range []struct {
		verdict  string
		evidence []string
	}{
		{"looks-fine", []string{hashA}},
		{"approved", []string{"not-a-hash"}},
		{"approved", []string{}},
		{"approved", nil},
	} {
		if _, err := DeliveryReceipt("M-1", "a", "b", tc.verdict, tc.evidence, ""); err == nil {
			t.Fatalf("accepted verdict=%q evidence=%v", tc.verdict, tc.evidence)
		}
	}
	if _, err := VerifyDeliveryReceipt(nil); err == nil {
		t.Fatal("nil receipt accepted")
	}
}

func TestSelfUpdateProposeParity(t *testing.T) {
	d, err := SelfUpdateCheck("0.5.1", "0.6.0", hashA, hashA, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if d["action"] != "propose" || d["may_apply"] != false ||
		d["requires_human_approval"] != true || d["auto_execute"] != false {
		t.Fatalf("propose: %v", d)
	}
	want := "919351f7a4e4750aed2909ebdc2ba1e50fb4cfb0b1499db2f6760f58805904ca"
	if d["receipt_sha256"] != want {
		t.Fatalf("receipt = %v, want %v", d["receipt_sha256"], want)
	}
	approved, err := SelfUpdateCheck("0.5.1", "0.6.0", hashA, hashA, true, true)
	if err != nil || approved["may_apply"] != true {
		t.Fatalf("approved: %v %v", approved, err)
	}
}

func TestSelfUpdateRejections(t *testing.T) {
	cases := []struct {
		current, candidate, expected, actual string
		signed                               bool
		reason                               string
	}{
		{"0.6.0", "0.5.1", hashA, hashA, true, "not newer"},
		{"0.5.1", "0.6.0", hashA, hashB, true, "hash does not match"},
		{"0.5.1", "0.6.0", hashA, hashA, false, "no signature"},
		{"1.2.3", "1.2.3-rc1", hashA, hashA, true, "not newer"},
	}
	for _, c := range cases {
		d, err := SelfUpdateCheck(c.current, c.candidate, c.expected, c.actual, c.signed, true)
		if err != nil {
			t.Fatal(err)
		}
		if d["action"] != "reject" || d["may_apply"] != false {
			t.Fatalf("case %+v: %v", c, d)
		}
		reasons := d["reasons"].([]string)
		if len(reasons) == 0 || !strings.Contains(reasons[0], c.reason) {
			t.Fatalf("case %+v reasons: %v", c, reasons)
		}
	}
	// Suffix versions normalise to the numeric triple, as in Python.
	d, err := SelfUpdateCheck("0.5.1+build", "0.6.0-rc1", hashA, hashA, true, false)
	if err != nil || d["current_version"] != "0.5.1" || d["candidate_version"] != "0.6.0" {
		t.Fatalf("suffix normalise: %v %v", d, err)
	}
}

func TestSelfUpdateInvalidFailsClosed(t *testing.T) {
	if _, err := SelfUpdateCheck("v1", "0.6.0", hashA, hashA, true, false); err == nil {
		t.Fatal("bad version accepted")
	}
	if _, err := SelfUpdateCheck("0.5.1", "0.6.0", "xyz", hashA, true, false); err == nil {
		t.Fatal("bad hash accepted")
	}
}
