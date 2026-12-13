// Package features ports features.py: findings, criteria, attachments,
// health helpers. Pure stdlib, no network. Everything is deterministic and
// fail-closed: unknown types, escaped paths, secret-looking names and
// oversize files are rejected instead of guessed at.
package features

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxAttachmentBytes is the 20 MiB attachment size cap.
const MaxAttachmentBytes = 20 * 1024 * 1024

var secretNameRx = regexp.MustCompile(
	`(?i)(^\.env($|\.)|\.(pem|key|p12|pfx)$|id_rsa|id_ed25519|credentials|secret)`)

var magicBytes = []struct {
	name  string
	magic []byte
}{
	{"png", []byte("\x89PNG\r\n\x1a\n")},
	{"jpeg", []byte("\xff\xd8\xff")},
	{"gif", []byte("GIF8")},
	{"pdf", []byte("%PDF-")},
}

// Severities is the closed set of finding severities.
var Severities = map[string]bool{
	"blocker": true, "major": true, "minor": true, "nit": true}

// CriterionTypes is the closed set of acceptance-criterion types.
var CriterionTypes = map[string]bool{
	"file_exists": true, "report_sections_present": true, "csv_schema_ok": true,
	"claims_unverified_max": true, "privacy_clean": true, "links_ok": true,
	"evidence_hashes_match": true, "manual": true,
}

// SHA256Stream hashes a file in 1 MiB chunks.
func SHA256Stream(path string) (string, error) {
	fh, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer fh.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, fh); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func suffix(path string) string {
	base := filepath.Base(path)
	if strings.HasPrefix(base, ".") && strings.Count(base, ".") == 1 {
		return ""
	}
	return strings.ToLower(filepath.Ext(base))
}

// DetectMediaType identifies an attachment by magic bytes; text types
// (.md/.txt/.csv/.json) must decode as UTF-8. ok=false mirrors Python None.
func DetectMediaType(path string, head []byte) (string, bool) {
	for _, entry := range magicBytes {
		if bytes.HasPrefix(head, entry.magic) {
			return entry.name, true
		}
	}
	if len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP" {
		return "webp", true
	}
	switch suffix(path) {
	case ".md", ".txt", ".csv", ".json":
		if utf8.Valid(head) {
			return "text", true
		}
		return "", false
	}
	return "", false
}

// AttachmentEntry validates one attachment fail-closed and returns its
// manifest entry. Empty previewStatus takes the Python default "pending";
// empty missionID is reported as nil.
func AttachmentEntry(path, rel, previewStatus, missionID string) (map[string]any, error) {
	if previewStatus == "" {
		previewStatus = "pending"
	}
	if secretNameRx.MatchString(filepath.Base(path)) {
		return nil, fmt.Errorf("attachment rejected (secret-looking name): %s", rel)
	}
	if previewStatus != "pending" && previewStatus != "confirmed" &&
		previewStatus != "failed" {
		return nil, fmt.Errorf("invalid preview_status: %q", previewStatus)
	}
	info, err := os.Lstat(path)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("attachment missing or symlink: %s", rel)
	}
	size := info.Size()
	if size == 0 || size > MaxAttachmentBytes {
		return nil, fmt.Errorf("attachment size out of range (1..20MiB): %s", rel)
	}
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(fh, head)
	fh.Close()
	media, ok := DetectMediaType(path, head[:n])
	if !ok {
		return nil, fmt.Errorf(
			"attachment type not allowed (png/jpeg/webp/gif/pdf/text "+
				"by magic bytes): %s", rel)
	}
	digest, err := SHA256Stream(path)
	if err != nil {
		return nil, err
	}
	var mission any
	if missionID != "" {
		mission = missionID
	}
	return map[string]any{
		"path": rel, "media_type": media, "bytes": size,
		"sha256": digest, "preview_status": previewStatus,
		"mission_id": mission,
		// datetime.now(timezone.utc).isoformat() shape: +00:00 offset.
		"registered_at": time.Now().UTC().Format("2006-01-02T15:04:05.999999-07:00"),
	}, nil
}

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

func sortedKeys(set map[string]bool) string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	quoted := make([]string, len(keys))
	for i, k := range keys {
		quoted[i] = "'" + k + "'"
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// NormalizeFindings validates structured rejection findings; each needs a
// known severity and non-empty location/expected/found/correction.
func NormalizeFindings(raw any, roundNo int) ([]map[string]any, error) {
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil, fmt.Errorf(
			"rejection requires findings[] with at least one structured finding")
	}
	out := []map[string]any{}
	for i, entry := range items {
		n := i + 1
		item, ok := entry.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("finding %d must be an object", n)
		}
		severity := "major"
		if truthy(item["severity"]) {
			severity = strings.ToLower(pyStr(item["severity"]))
		}
		if !Severities[severity] {
			return nil, fmt.Errorf("finding %d: severity must be one of %s",
				n, sortedKeys(Severities))
		}
		for _, field := range []string{"location", "expected", "found", "correction"} {
			value := ""
			if truthy(item[field]) {
				value = pyStr(item[field])
			}
			if strings.TrimSpace(value) == "" {
				return nil, fmt.Errorf("finding %d missing '%s'", n, field)
			}
		}
		id := fmt.Sprintf("R%d-F%d", roundNo, n)
		if truthy(item["id"]) {
			id = pyStr(item["id"])
		}
		out = append(out, map[string]any{
			"id": id, "round": roundNo, "severity": severity,
			"location":   strings.TrimSpace(pyStr(item["location"])),
			"expected":   strings.TrimSpace(pyStr(item["expected"])),
			"found":      strings.TrimSpace(pyStr(item["found"])),
			"correction": strings.TrimSpace(pyStr(item["correction"])),
			"status":     "open",
		})
	}
	return out, nil
}

// NormalizeCriteria validates acceptance criteria; bare strings become
// manual criteria. nil raw yields an empty list.
func NormalizeCriteria(raw any) ([]map[string]any, error) {
	out := []map[string]any{}
	if raw == nil {
		return out, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("acceptance_criteria must be a list")
	}
	for i, entry := range items {
		n := i + 1
		var item map[string]any
		switch x := entry.(type) {
		case string:
			item = map[string]any{"type": "manual", "description": x}
		case map[string]any:
			item = x
		default:
			return nil, fmt.Errorf("criterion %d must be an object", n)
		}
		ctype := "manual"
		if truthy(item["type"]) {
			ctype = pyStr(item["type"])
		}
		if !CriterionTypes[ctype] {
			return nil, fmt.Errorf("criterion %d: unknown type %q; use one of %s",
				n, ctype, sortedKeys(CriterionTypes))
		}
		id := fmt.Sprintf("C%d", n)
		if truthy(item["id"]) {
			id = pyStr(item["id"])
		}
		description := ctype
		if truthy(item["description"]) {
			description = pyStr(item["description"])
		}
		normalized := map[string]any{
			"id": id, "type": ctype, "description": description}
		for _, key := range []string{"path", "max"} {
			if item[key] != nil {
				normalized[key] = item[key]
			}
		}
		out = append(out, normalized)
	}
	return out, nil
}

// NormalizeDependencies validates mission dependencies; bare strings are
// mission ids in the default batch. nil raw yields an empty list.
func NormalizeDependencies(raw any, defaultBatch string) ([]map[string]string, error) {
	out := []map[string]string{}
	if raw == nil {
		return out, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("dependencies must be a list")
	}
	for _, entry := range items {
		var item map[string]any
		switch x := entry.(type) {
		case string:
			item = map[string]any{"mission_id": x}
		case map[string]any:
			item = x
		default:
			return nil, fmt.Errorf("invalid dependency: %v", entry)
		}
		if !truthy(item["mission_id"]) || pyStr(item["mission_id"]) == "" {
			return nil, fmt.Errorf("invalid dependency: %v", entry)
		}
		batch := defaultBatch
		if truthy(item["batch_id"]) {
			batch = pyStr(item["batch_id"])
		}
		out = append(out, map[string]string{
			"batch_id": batch, "mission_id": pyStr(item["mission_id"])})
	}
	return out, nil
}

var isoLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04",
	"2006-01-02 15:04",
	"2006-01-02",
}

// AgeSeconds returns seconds since an ISO timestamp, clamped at 0; naive
// timestamps are read as UTC. ok=false mirrors Python None (empty or
// unparseable). now nil means the current time.
func AgeSeconds(iso string, now *time.Time) (float64, bool) {
	if iso == "" {
		return 0, false
	}
	text := strings.Replace(iso, "Z", "+00:00", 1)
	var then time.Time
	parsed := false
	for _, layout := range isoLayouts {
		if t, err := time.Parse(layout, text); err == nil {
			then, parsed = t, true
			break
		}
	}
	if !parsed {
		return 0, false
	}
	// Layouts without a zone parse as UTC in Go, matching Python's
	// replace(tzinfo=timezone.utc) for naive values.
	current := time.Now().UTC()
	if now != nil {
		current = *now
	}
	age := current.Sub(then).Seconds()
	if age < 0 {
		age = 0
	}
	return age, true
}
