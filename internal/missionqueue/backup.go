package missionqueue

// Backup rotation for queue.json.bak-* snapshots.
//
// External watchdogs and operators historically dropped a full
// queue.json.bak-<reason>-<stamp> copy before every sweep, with no
// bound: 428 files / ~347 MB accumulated on the production server by
// 2026-12-13. This file bounds that growth. Policy (configurable):
// keep the newest KeepRecent snapshots, plus the newest snapshot of
// each of the last DailyDays days, plus the newest snapshot of each
// of the last WeeklyWeeks ISO weeks. Everything else is archived
// compressed (tar.gz) with a sha256 manifest that is re-read and
// verified before any original is removed. The live queue file and
// the single queue.json.bak recovery copy are never touched.

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// BackupPolicy bounds queue.json.bak-* growth. Zero disables a rule;
// all zero disables rotation entirely.
type BackupPolicy struct {
	KeepRecent  int `json:"keep_recent"`
	DailyDays   int `json:"daily_days"`
	WeeklyWeeks int `json:"weekly_weeks"`
}

// DefaultBackupPolicy is the house policy: 20 recent + 1/day for
// 14 days + 1/week for 8 weeks (worst case ~42 files).
func DefaultBackupPolicy() BackupPolicy {
	return BackupPolicy{KeepRecent: 20, DailyDays: 14, WeeklyWeeks: 8}
}

// BackupPolicyFromEnv applies GEMBRIDGE_BACKUP_KEEP_RECENT,
// GEMBRIDGE_BACKUP_DAILY_DAYS and GEMBRIDGE_BACKUP_WEEKLY_WEEKS
// overrides over the default policy. Invalid values are ignored.
func BackupPolicyFromEnv() BackupPolicy {
	p := DefaultBackupPolicy()
	if v, err := strconv.Atoi(os.Getenv("GEMBRIDGE_BACKUP_KEEP_RECENT")); err == nil && v >= 0 {
		p.KeepRecent = v
	}
	if v, err := strconv.Atoi(os.Getenv("GEMBRIDGE_BACKUP_DAILY_DAYS")); err == nil && v >= 0 {
		p.DailyDays = v
	}
	if v, err := strconv.Atoi(os.Getenv("GEMBRIDGE_BACKUP_WEEKLY_WEEKS")); err == nil && v >= 0 {
		p.WeeklyWeeks = v
	}
	return p
}

type BackupFile struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

type BackupPlan struct {
	Policy       BackupPolicy `json:"policy"`
	Total        int          `json:"total"`
	TotalBytes   int64        `json:"total_bytes"`
	Keep         []BackupFile `json:"keep"`
	Archive      []BackupFile `json:"archive"`
	ArchiveBytes int64        `json:"archive_bytes"`
}

type BackupResult struct {
	Archived     int    `json:"archived"`
	ArchivedByte int64  `json:"archived_bytes"`
	ArchivePath  string `json:"archive_path,omitempty"`
	ManifestPath string `json:"manifest_path,omitempty"`
	ArchiveSHA   string `json:"archive_sha256,omitempty"`
	Kept         int    `json:"kept"`
}

// listQueueBackups returns queue.json.bak-* regular files (never the
// live file, never queue.json.bak itself, never symlinks), newest
// first.
func listQueueBackups(dir, base string) ([]BackupFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	prefix := base + ".bak-"
	var out []BackupFile
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), prefix) || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, BackupFile{Name: e.Name(), Size: info.Size(), ModTime: info.ModTime().UTC()})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].ModTime.Equal(out[j].ModTime) {
			return out[i].ModTime.After(out[j].ModTime)
		}
		return out[i].Name > out[j].Name
	})
	return out, nil
}

// PlanQueueBackups decides keep vs archive under the policy. Pure:
// it reads directory metadata only and deletes nothing.
func PlanQueueBackups(dir, base string, policy BackupPolicy, now time.Time) (BackupPlan, error) {
	files, err := listQueueBackups(dir, base)
	if err != nil {
		return BackupPlan{}, err
	}
	plan := BackupPlan{Policy: policy, Total: len(files)}
	keep := map[string]bool{}
	for _, f := range files {
		plan.TotalBytes += f.Size
	}
	for i, f := range files {
		if i < policy.KeepRecent {
			keep[f.Name] = true
		}
	}
	now = now.UTC()
	// Newest snapshot of each of the last DailyDays calendar days.
	dailySeen := map[string]bool{}
	for _, f := range files { // newest first: first seen per day wins
		day := f.ModTime.Format("2006-01-02")
		ageDays := int(now.Sub(time.Date(f.ModTime.Year(), f.ModTime.Month(), f.ModTime.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
		if policy.DailyDays > 0 && ageDays >= 0 && ageDays < policy.DailyDays && !dailySeen[day] {
			dailySeen[day] = true
			keep[f.Name] = true
		}
	}
	// Newest snapshot of each of the last WeeklyWeeks ISO weeks.
	weeklySeen := map[string]bool{}
	nowYear, nowWeek := now.ISOWeek()
	for _, f := range files {
		y, w := f.ModTime.ISOWeek()
		weeksAgo := (nowYear-y)*52 + (nowWeek - w)
		key := fmt.Sprintf("%d-W%02d", y, w)
		if policy.WeeklyWeeks > 0 && weeksAgo >= 0 && weeksAgo < policy.WeeklyWeeks && !weeklySeen[key] {
			weeklySeen[key] = true
			keep[f.Name] = true
		}
	}
	for _, f := range files {
		if keep[f.Name] {
			plan.Keep = append(plan.Keep, f)
		} else {
			plan.Archive = append(plan.Archive, f)
			plan.ArchiveBytes += f.Size
		}
	}
	if plan.Keep == nil {
		plan.Keep = []BackupFile{}
	}
	if plan.Archive == nil {
		plan.Archive = []BackupFile{}
	}
	return plan, nil
}

func sha256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type backupManifestEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
	ModTime string `json:"mod_time"`
}

// ApplyQueueBackupRotation archives plan.Archive into
// dir/archive/queue-backups-<stamp>.tar.gz plus a sha256 manifest,
// re-reads and verifies the archive against the manifest, and only
// then removes the originals. Any failure leaves originals intact.
func ApplyQueueBackupRotation(dir, base string, plan BackupPlan, now time.Time) (*BackupResult, error) {
	res := &BackupResult{Kept: len(plan.Keep)}
	if len(plan.Archive) == 0 {
		return res, nil
	}
	archiveDir := filepath.Join(dir, "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		return nil, err
	}
	stamp := now.UTC().Format("20060102T150405Z")
	archivePath := filepath.Join(archiveDir, "queue-backups-"+stamp+".tar.gz")
	manifestPath := filepath.Join(archiveDir, "queue-backups-"+stamp+".manifest.jsonl")
	for _, p := range []string{archivePath, manifestPath} {
		if _, err := os.Stat(p); err == nil {
			return nil, fmt.Errorf("archive target already exists, refusing to overwrite: %s", p)
		}
	}

	entries := make([]backupManifestEntry, 0, len(plan.Archive))
	tmpArchive := archivePath + ".tmp"
	out, err := os.OpenFile(tmpArchive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	for _, f := range plan.Archive {
		data, err := os.ReadFile(filepath.Join(dir, f.Name))
		if err != nil {
			tw.Close()
			gz.Close()
			out.Close()
			os.Remove(tmpArchive)
			return nil, err
		}
		hdr := &tar.Header{Name: f.Name, Mode: 0o644, Size: int64(len(data)), ModTime: f.ModTime}
		if err := tw.WriteHeader(hdr); err != nil {
			tw.Close()
			gz.Close()
			out.Close()
			os.Remove(tmpArchive)
			return nil, err
		}
		if _, err := tw.Write(data); err != nil {
			tw.Close()
			gz.Close()
			out.Close()
			os.Remove(tmpArchive)
			return nil, err
		}
		entries = append(entries, backupManifestEntry{
			Name: f.Name, Size: int64(len(data)), SHA256: sha256Bytes(data),
			ModTime: f.ModTime.UTC().Format(time.RFC3339),
		})
	}
	if err := tw.Close(); err != nil {
		gz.Close()
		out.Close()
		os.Remove(tmpArchive)
		return nil, err
	}
	if err := gz.Close(); err != nil {
		out.Close()
		os.Remove(tmpArchive)
		return nil, err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(tmpArchive)
		return nil, err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmpArchive)
		return nil, err
	}

	// Verify: re-read the archive and match every entry's hash and
	// size against the manifest before removing anything.
	if err := verifyBackupArchive(tmpArchive, entries); err != nil {
		os.Remove(tmpArchive)
		return nil, fmt.Errorf("archive verification failed, originals kept: %w", err)
	}
	var manifest strings.Builder
	enc := json.NewEncoder(&manifest)
	for _, e := range entries {
		if err := enc.Encode(e); err != nil {
			os.Remove(tmpArchive)
			return nil, err
		}
	}
	if err := os.WriteFile(manifestPath, []byte(manifest.String()), 0o644); err != nil {
		os.Remove(tmpArchive)
		return nil, err
	}
	if err := os.Rename(tmpArchive, archivePath); err != nil {
		os.Remove(tmpArchive)
		return nil, err
	}
	archiveData, err := os.ReadFile(archivePath)
	if err != nil {
		return nil, err
	}
	res.ArchivePath = archivePath
	res.ManifestPath = manifestPath
	res.ArchiveSHA = sha256Bytes(archiveData)

	for _, f := range plan.Archive {
		if err := os.Remove(filepath.Join(dir, f.Name)); err != nil {
			return res, fmt.Errorf("archived and verified, but removing %s failed: %w", f.Name, err)
		}
		res.Archived++
		res.ArchivedByte += f.Size
	}
	return res, nil
}

func verifyBackupArchive(path string, entries []backupManifestEntry) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	want := map[string]backupManifestEntry{}
	for _, e := range entries {
		want[e.Name] = e
	}
	tr := tar.NewReader(gz)
	seen := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		e, ok := want[hdr.Name]
		if !ok {
			return fmt.Errorf("unexpected entry %s", hdr.Name)
		}
		if int64(len(data)) != e.Size || sha256Bytes(data) != e.SHA256 {
			return fmt.Errorf("hash/size mismatch for %s", hdr.Name)
		}
		seen++
	}
	if seen != len(entries) {
		return fmt.Errorf("archive holds %d entries, manifest expects %d", seen, len(entries))
	}
	return nil
}

// PruneQueueBackups is the automatic hook run after a successful
// queue save: plan under the env-configured policy and archive the
// excess. It is a no-op when rotation is disabled or nothing is due.
func PruneQueueBackups(dir, base string) error {
	policy := BackupPolicyFromEnv()
	if policy.KeepRecent == 0 && policy.DailyDays == 0 && policy.WeeklyWeeks == 0 {
		return nil
	}
	now := time.Now().UTC()
	plan, err := PlanQueueBackups(dir, base, policy, now)
	if err != nil {
		return err
	}
	if len(plan.Archive) == 0 {
		return nil
	}
	_, err = ApplyQueueBackupRotation(dir, base, plan, now)
	return err
}
