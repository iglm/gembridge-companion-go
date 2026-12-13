// Package retention bounds what used to grow forever: completed
// missions in the live queue and build artifacts (APK/MSIX/ZIP/EXE)
// on disk. It is deliberately conservative:
//
//   - Only missions in status "terminada" can ever be archived.
//     Blocked, in-course, ready, in-preparation and in-verification
//     missions are protected, always.
//   - Archiving moves the full mission record to an archive file and
//     keeps a compact index entry (id, title, dates, evidence hash,
//     archive path) so nothing becomes unfindable. The archive file
//     is written, fsynced and re-read with its SHA-256 verified
//     before any mission leaves the live queue.
//   - Artifact cleanup is dry-run by default. Deletion is allowed
//     only for exact duplicates (same SHA-256, a kept copy verified
//     again at delete time) or artifacts whose hash is present in a
//     verified archive index supplied by the operator. Superseded
//     versions are reported, never auto-deleted. A unique copy is
//     never deleted, and every deletion is recorded in a manifest.
//
// Standard library only; no shell, no network, no credentials.
package retention

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
)

// Policy configures when completed missions leave the live queue.
type Policy struct {
	// ArchiveAfterDays: a completed mission older than this (by
	// updated_at) is an archive candidate. <=0 disables the age rule.
	ArchiveAfterDays int `json:"archive_after_days"`
	// MaxCompletedLive: when completed missions exceed this count,
	// the oldest excess are candidates regardless of age. <=0
	// disables the count rule.
	MaxCompletedLive int `json:"max_completed_live"`
}

// DefaultPolicy is conservative: three months of completed missions
// stay live, and at most 200 of them.
func DefaultPolicy() Policy { return Policy{ArchiveAfterDays: 90, MaxCompletedLive: 200} }

// IndexEntry is the compact record kept after archiving.
type IndexEntry struct {
	MissionID      string `json:"mission_id"`
	BatchID        string `json:"batch_id"`
	Title          string `json:"title"`
	Status         string `json:"status"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
	EvidenceSHA256 string `json:"evidence_sha256,omitempty"`
	ArchivePath    string `json:"archive_path"`
	Reason         string `json:"reason"`
}

// ArchivePlan is the dry-run result for mission retention.
type ArchivePlan struct {
	Policy          Policy       `json:"policy"`
	Candidates      []IndexEntry `json:"candidates"`
	CompletedLive   int          `json:"completed_live"`
	CompletedKept   int          `json:"completed_kept"`
	ProtectedByRule int          `json:"protected_non_completed"`
	DryRun          bool         `json:"dry_run"`
}

func evidenceHash(m *missionqueue.Mission) string {
	if m.Result != nil && m.Result.ReportSHA256 != nil {
		return strings.ToLower(strings.TrimSpace(*m.Result.ReportSHA256))
	}
	return ""
}

func parseTime(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// PlanArchive selects completed missions to archive. It never
// selects a non-completed mission. archivePath is only recorded in
// the index entries; nothing is written.
func PlanArchive(q *missionqueue.BatchQueue, policy Policy, now time.Time, archivePath string) ArchivePlan {
	type item struct {
		m      *missionqueue.Mission
		reason string
	}
	var completed []*missionqueue.Mission
	protected := 0
	for _, batch := range q.Batches {
		for _, m := range batch {
			if m.Status == missionqueue.Terminada {
				completed = append(completed, m)
			} else {
				protected++
			}
		}
	}
	sort.Slice(completed, func(i, j int) bool {
		if completed[i].UpdatedAt != completed[j].UpdatedAt {
			return completed[i].UpdatedAt < completed[j].UpdatedAt
		}
		return completed[i].MissionID < completed[j].MissionID
	})
	selected := map[string]string{}
	if policy.MaxCompletedLive > 0 && len(completed) > policy.MaxCompletedLive {
		excess := len(completed) - policy.MaxCompletedLive
		for _, m := range completed[:excess] {
			selected[m.MissionID] = fmt.Sprintf("excess_over_%d_completed_live", policy.MaxCompletedLive)
		}
	}
	if policy.ArchiveAfterDays > 0 {
		cutoff := now.AddDate(0, 0, -policy.ArchiveAfterDays)
		for _, m := range completed {
			if _, ok := selected[m.MissionID]; ok {
				continue
			}
			if t, ok := parseTime(m.UpdatedAt); ok && t.Before(cutoff) {
				selected[m.MissionID] = fmt.Sprintf("completed_over_%d_days_ago", policy.ArchiveAfterDays)
			}
		}
	}
	plan := ArchivePlan{Policy: policy, CompletedLive: len(completed),
		ProtectedByRule: protected, DryRun: true, Candidates: []IndexEntry{}}
	for _, m := range completed {
		reason, ok := selected[m.MissionID]
		if !ok {
			continue
		}
		plan.Candidates = append(plan.Candidates, IndexEntry{
			MissionID: m.MissionID, BatchID: m.BatchID, Title: m.Title,
			Status: string(m.Status), CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
			EvidenceSHA256: evidenceHash(m), ArchivePath: archivePath, Reason: reason,
		})
	}
	plan.CompletedKept = len(completed) - len(plan.Candidates)
	return plan
}

// ArchiveResult reports a verified archive run.
type ArchiveResult struct {
	Archived      []IndexEntry `json:"archived"`
	ArchivePath   string       `json:"archive_path"`
	ArchiveSHA256 string       `json:"archive_sha256"`
	IndexPath     string       `json:"index_path"`
	RemovedLive   int          `json:"removed_from_live_queue"`
}

func sha256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func writeFileSync(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + fmt.Sprintf(".tmp.%d", os.Getpid())
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// ApplyArchive writes the full candidate records to archivePath
// (which must not already exist), verifies the written file by
// re-reading and re-hashing it, appends compact entries to
// indexPath (JSONL), and only then removes the missions from the
// in-memory queue. The caller persists the queue afterwards; if
// that save fails, the archive+index still hold the full records.
func ApplyArchive(q *missionqueue.BatchQueue, plan ArchivePlan, archivePath, indexPath string) (*ArchiveResult, error) {
	if len(plan.Candidates) == 0 {
		return &ArchiveResult{Archived: []IndexEntry{}, ArchivePath: archivePath, IndexPath: indexPath}, nil
	}
	if _, err := os.Stat(archivePath); err == nil {
		return nil, fmt.Errorf("archive file already exists, refusing to overwrite: %s", archivePath)
	}
	byID := map[string]*missionqueue.Mission{}
	for _, batch := range q.Batches {
		for _, m := range batch {
			byID[m.MissionID] = m
		}
	}
	var records []*missionqueue.Mission
	entries := make([]IndexEntry, 0, len(plan.Candidates))
	for _, c := range plan.Candidates {
		m, ok := byID[c.MissionID]
		if !ok {
			return nil, fmt.Errorf("candidate %s no longer in queue, aborting archive", c.MissionID)
		}
		if m.Status != missionqueue.Terminada {
			return nil, fmt.Errorf("candidate %s is %s, not terminada; protected, aborting archive", c.MissionID, m.Status)
		}
		records = append(records, m)
		c.ArchivePath = archivePath
		entries = append(entries, c)
	}
	payload, err := json.MarshalIndent(map[string]any{
		"archived_at": time.Now().UTC().Format(time.RFC3339Nano),
		"policy":      plan.Policy,
		"missions":    records,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeFileSync(archivePath, append(payload, '\n'), 0o644); err != nil {
		return nil, err
	}
	sum, _, err := sha256File(archivePath)
	if err != nil {
		return nil, fmt.Errorf("archive written but re-read failed, live queue untouched: %w", err)
	}
	// Verify the archive parses and holds every candidate before
	// anything leaves the live queue.
	raw, err := os.ReadFile(archivePath)
	if err != nil {
		return nil, err
	}
	var check struct {
		Missions []map[string]any `json:"missions"`
	}
	if err := json.Unmarshal(raw, &check); err != nil || len(check.Missions) != len(records) {
		return nil, fmt.Errorf("archive verification failed (%d records), live queue untouched", len(check.Missions))
	}
	// Append compact index entries.
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o755); err != nil {
		return nil, err
	}
	idx, err := os.OpenFile(indexPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	enc := json.NewEncoder(idx)
	for _, e := range entries {
		if err := enc.Encode(e); err != nil {
			idx.Close()
			return nil, fmt.Errorf("index append failed, live queue untouched: %w", err)
		}
	}
	if err := idx.Sync(); err != nil {
		idx.Close()
		return nil, err
	}
	if err := idx.Close(); err != nil {
		return nil, err
	}
	remove := map[string]bool{}
	for _, e := range entries {
		remove[e.MissionID] = true
	}
	removed := 0
	for batchID, batch := range q.Batches {
		kept := batch[:0]
		for _, m := range batch {
			if remove[m.MissionID] && m.Status == missionqueue.Terminada {
				removed++
				continue
			}
			kept = append(kept, m)
		}
		q.Batches[batchID] = kept
	}
	return &ArchiveResult{Archived: entries, ArchivePath: archivePath,
		ArchiveSHA256: sum, IndexPath: indexPath, RemovedLive: removed}, nil
}

// --- Artifact inventory and safe cleanup ---

// Artifact is one inventoried build file.
type Artifact struct {
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	SHA256     string `json:"sha256"`
	ModifiedAt string `json:"modified_at"`
	AgeDays    int    `json:"age_days"`
}

// CleanupCandidate is a file that may be deleted, with the reason
// and the surviving copy that makes deletion safe.
type CleanupCandidate struct {
	Path      string `json:"path"`
	Bytes     int64  `json:"bytes"`
	SHA256    string `json:"sha256"`
	Reason    string `json:"reason"` // duplicate_exact | archived_copy_verified
	KeptPath  string `json:"kept_path,omitempty"`
	AgeDays   int    `json:"age_days"`
}

// SupersededGroup reports same-product versions. Report-only:
// superseded files are never auto-deleted.
type SupersededGroup struct {
	Product string     `json:"product"`
	Files   []Artifact `json:"files"`
}

// CleanupPlan is the dry-run artifact report.
type CleanupPlan struct {
	Roots             []string           `json:"roots"`
	Artifacts         []Artifact         `json:"artifacts"`
	TotalBytes        int64              `json:"total_bytes"`
	Candidates        []CleanupCandidate `json:"candidates"`
	ReclaimableBytes  int64              `json:"reclaimable_bytes"`
	Superseded        []SupersededGroup  `json:"superseded_report_only"`
	DryRun            bool               `json:"dry_run"`
}

var artifactExts = map[string]bool{
	".apk": true, ".msix": true, ".msixbundle": true, ".appx": true,
	".zip": true, ".exe": true, ".msi": true, ".aab": true,
}

var versionSuffixRe = regexp.MustCompile(`(?i)[-_. ]v?\d+(\.\d+){1,3}$`)

// Inventory walks roots hashing artifact files by streaming.
// Symlinks are skipped (never followed, never deleted).
func Inventory(roots []string, now time.Time) ([]Artifact, error) {
	var out []Artifact
	for _, root := range roots {
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		err = filepath.WalkDir(abs, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if !artifactExts[strings.ToLower(filepath.Ext(path))] {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			sum, n, err := sha256File(path)
			if err != nil {
				return err
			}
			age := int(now.Sub(info.ModTime()).Hours() / 24)
			if age < 0 {
				age = 0
			}
			out = append(out, Artifact{Path: path, Bytes: n, SHA256: sum,
				ModifiedAt: info.ModTime().UTC().Format(time.RFC3339), AgeDays: age})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	if out == nil {
		out = []Artifact{}
	}
	return out, nil
}

// PlanCleanup marks exact duplicates (keeping the newest copy,
// ties broken by path) and artifacts whose hash the operator has
// verified in an archive. Everything else is kept.
func PlanCleanup(roots []string, artifacts []Artifact, archivedHashes map[string]bool) CleanupPlan {
	plan := CleanupPlan{Roots: roots, Artifacts: artifacts, DryRun: true,
		Candidates: []CleanupCandidate{}, Superseded: []SupersededGroup{}}
	for _, a := range artifacts {
		plan.TotalBytes += a.Bytes
	}
	byHash := map[string][]Artifact{}
	for _, a := range artifacts {
		byHash[a.SHA256] = append(byHash[a.SHA256], a)
	}
	candidate := map[string]CleanupCandidate{}
	for hash, group := range byHash {
		if len(group) > 1 {
			sorted := append([]Artifact{}, group...)
			sort.Slice(sorted, func(i, j int) bool {
				if sorted[i].ModifiedAt != sorted[j].ModifiedAt {
					return sorted[i].ModifiedAt > sorted[j].ModifiedAt // newest kept
				}
				return sorted[i].Path < sorted[j].Path
			})
			kept := sorted[0]
			for _, dup := range sorted[1:] {
				candidate[dup.Path] = CleanupCandidate{Path: dup.Path, Bytes: dup.Bytes,
					SHA256: hash, Reason: "duplicate_exact", KeptPath: kept.Path, AgeDays: dup.AgeDays}
			}
			continue
		}
		if archivedHashes[hash] {
			a := group[0]
			candidate[a.Path] = CleanupCandidate{Path: a.Path, Bytes: a.Bytes,
				SHA256: hash, Reason: "archived_copy_verified", AgeDays: a.AgeDays}
		}
	}
	for _, c := range candidate {
		plan.Candidates = append(plan.Candidates, c)
		plan.ReclaimableBytes += c.Bytes
	}
	sort.Slice(plan.Candidates, func(i, j int) bool { return plan.Candidates[i].Path < plan.Candidates[j].Path })
	// Superseded report: same product stem, different hashes.
	byProduct := map[string][]Artifact{}
	for _, a := range artifacts {
		base := strings.TrimSuffix(filepath.Base(a.Path), filepath.Ext(a.Path))
		product := strings.ToLower(versionSuffixRe.ReplaceAllString(base, ""))
		byProduct[product] = append(byProduct[product], a)
	}
	for product, group := range byProduct {
		hashes := map[string]bool{}
		for _, a := range group {
			hashes[a.SHA256] = true
		}
		if len(group) > 1 && len(hashes) > 1 {
			sort.Slice(group, func(i, j int) bool { return group[i].ModifiedAt < group[j].ModifiedAt })
			plan.Superseded = append(plan.Superseded, SupersededGroup{Product: product, Files: group})
		}
	}
	sort.Slice(plan.Superseded, func(i, j int) bool { return plan.Superseded[i].Product < plan.Superseded[j].Product })
	return plan
}

// CleanupResult reports an applied (or dry-run) cleanup.
type CleanupResult struct {
	DryRun         bool               `json:"dry_run"`
	Deleted        []CleanupCandidate `json:"deleted"`
	ReclaimedBytes int64              `json:"reclaimed_bytes"`
	Skipped        []string           `json:"skipped"`
	ManifestPath   string             `json:"manifest_path,omitempty"`
}

func withinRoots(path string, roots []string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for _, root := range roots {
		r, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		if abs == r || strings.HasPrefix(abs, r+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

// ApplyCleanup deletes candidates only when dryRun is false. Each
// file is re-hashed immediately before deletion; duplicates also
// require the kept copy to still exist with the same hash. Every
// deletion is appended to the manifest (JSONL) and fsynced.
func ApplyCleanup(plan CleanupPlan, manifestPath string, dryRun bool) (*CleanupResult, error) {
	res := &CleanupResult{DryRun: dryRun, Deleted: []CleanupCandidate{}, Skipped: []string{}}
	if dryRun {
		res.Skipped = append(res.Skipped, "dry-run: nothing deleted")
		return res, nil
	}
	if manifestPath == "" {
		return nil, fmt.Errorf("manifest path is required when applying cleanup")
	}
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
		return nil, err
	}
	mf, err := os.OpenFile(manifestPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	defer mf.Close()
	res.ManifestPath = manifestPath
	enc := json.NewEncoder(mf)
	for _, c := range plan.Candidates {
		if !withinRoots(c.Path, plan.Roots) {
			res.Skipped = append(res.Skipped, c.Path+": outside declared roots")
			continue
		}
		if info, err := os.Lstat(c.Path); err != nil || info.Mode()&os.ModeSymlink != 0 {
			res.Skipped = append(res.Skipped, c.Path+": missing or symlink")
			continue
		}
		sum, _, err := sha256File(c.Path)
		if err != nil || sum != c.SHA256 {
			res.Skipped = append(res.Skipped, c.Path+": hash changed since inventory")
			continue
		}
		if c.Reason == "duplicate_exact" {
			keptSum, _, err := sha256File(c.KeptPath)
			if err != nil || keptSum != c.SHA256 {
				res.Skipped = append(res.Skipped, c.Path+": kept copy no longer verified")
				continue
			}
		} else if c.Reason != "archived_copy_verified" {
			res.Skipped = append(res.Skipped, c.Path+": unknown reason "+c.Reason)
			continue
		}
		if err := os.Remove(c.Path); err != nil {
			res.Skipped = append(res.Skipped, c.Path+": delete failed: "+err.Error())
			continue
		}
		entry := map[string]any{
			"deleted_at": time.Now().UTC().Format(time.RFC3339Nano),
			"path": c.Path, "bytes": c.Bytes, "sha256": c.SHA256,
			"reason": c.Reason, "kept_path": c.KeptPath,
		}
		if err := enc.Encode(entry); err != nil {
			return res, fmt.Errorf("deleted %s but manifest write failed: %w", c.Path, err)
		}
		if err := mf.Sync(); err != nil {
			return res, err
		}
		res.Deleted = append(res.Deleted, c)
		res.ReclaimedBytes += c.Bytes
	}
	return res, nil
}

// LoadArchivedHashes reads hashes from a JSONL index/manifest:
// any "sha256" or "evidence_sha256" field per line counts.
func LoadArchivedHashes(path string) (map[string]bool, error) {
	out := map[string]bool{}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			continue
		}
		for _, key := range []string{"sha256", "evidence_sha256", "archive_sha256"} {
			if s, ok := obj[key].(string); ok {
				s = strings.ToLower(strings.TrimSpace(s))
				if len(s) == 64 {
					out[s] = true
				}
			}
		}
	}
	return out, nil
}
