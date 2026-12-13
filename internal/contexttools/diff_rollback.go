package contexttools

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// StoreDir is the checkpoint store directory under the workspace root.
const StoreDir = ".gembridge-checkpoints"

var checkpointIDRx = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// safeRel confines rel to root: absolute paths are refused and the fully
// resolved target (symlinks in every existing component followed) must
// stay inside the resolved root. The root itself and empty paths are
// refused too: a checkpoint entry must name something below the root.
func safeRel(root, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path escapes workspace: %s", rel)
	}
	target := resolvePath(filepath.Join(root, filepath.FromSlash(rel)))
	if target == root || !within(root, target) {
		return "", fmt.Errorf("path escapes workspace: %s", rel)
	}
	return target, nil
}

func normalizedRel(root, rel string) (string, error) {
	target, err := safeRel(root, rel)
	if err != nil {
		return "", err
	}
	r, err := filepath.Rel(root, target)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(r), nil
}

// storedPath confines a manifest path to the checkpoint directory dest.
func storedPath(dest, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) {
		return "", fmt.Errorf("checkpoint manifest path escapes store: %s", rel)
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == ".." {
			return "", fmt.Errorf("checkpoint manifest path escapes store: %s", rel)
		}
	}
	destResolved := resolvePath(dest)
	target := resolvePath(filepath.Join(destResolved, filepath.FromSlash(rel)))
	if target == destResolved || !within(destResolved, target) {
		return "", fmt.Errorf("checkpoint manifest path escapes store: %s", rel)
	}
	return target, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// CreateCheckpoint snapshots paths under <root>/.gembridge-checkpoints/<id>/
// with a sha256 manifest. Missing files are recorded as exists=false so a
// rollback removes files created later. Paths outside root are refused.
func CreateCheckpoint(root string, paths []string, label string) (map[string]any, error) {
	root = resolvePath(root)
	stamp := time.Now().UTC().Format("20060102T150405.000000Z")
	stamp = strings.Replace(stamp, ".", "", 1) // Python %Y%m%dT%H%M%S%fZ
	cid := stamp
	if label != "" {
		var b []rune
		for _, c := range label {
			if unicode.IsLetter(c) || unicode.IsDigit(c) {
				b = append(b, c)
			} else {
				b = append(b, '-')
			}
		}
		if len(b) > 40 {
			b = b[:40]
		}
		cid = stamp + "-" + strings.Trim(string(b), "-")
	}
	dest := filepath.Join(root, StoreDir, cid)
	if err := os.MkdirAll(filepath.Join(root, StoreDir), 0o755); err != nil {
		return nil, err
	}
	if err := os.Mkdir(dest, 0o755); err != nil {
		return nil, err // like Python exist_ok=False
	}
	files := map[string]any{}
	manifest := map[string]any{"id": cid, "label": label, "files": files}
	for _, rel := range paths {
		norm, err := normalizedRel(root, rel)
		if err != nil {
			return nil, err
		}
		src, err := safeRel(root, norm)
		if err != nil {
			return nil, err
		}
		info, statErr := os.Stat(src)
		if statErr != nil || !info.Mode().IsRegular() {
			files[norm] = map[string]any{"exists": false}
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, err
		}
		out, err := storedPath(dest, norm)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(out, data, 0o644); err != nil {
			return nil, err
		}
		files[norm] = map[string]any{
			"exists": true, "sha256": sha256Hex(data), "bytes": len(data),
		}
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dest, "manifest.json"), encoded, 0o644); err != nil {
		return nil, err
	}
	return manifest, nil
}

// ListCheckpoints returns every checkpoint manifest, sorted by directory
// name; unreadable manifests are reported as corrupt entries.
func ListCheckpoints(root string) []map[string]any {
	store := filepath.Join(resolvePath(root), StoreDir)
	entries, err := os.ReadDir(store)
	if err != nil {
		return []map[string]any{}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	out := []map[string]any{}
	for _, e := range entries {
		mf := filepath.Join(store, e.Name(), "manifest.json")
		data, err := os.ReadFile(mf)
		if err != nil {
			continue
		}
		var manifest map[string]any
		if err := json.Unmarshal(data, &manifest); err != nil {
			out = append(out, map[string]any{
				"id": e.Name(), "files": map[string]any{}, "corrupt": true,
			})
			continue
		}
		out = append(out, manifest)
	}
	return out
}

// loadCheckpoint validates the id, confines the checkpoint directory to
// the store (a symlinked checkpoint dir pointing out is refused), and
// verifies every manifest path and stored file hash before use.
func loadCheckpoint(root, checkpointID string) (string, map[string]any, error) {
	if !checkpointIDRx.MatchString(checkpointID) || strings.Contains(checkpointID, "..") {
		return "", nil, fmt.Errorf("invalid checkpoint_id: %q", checkpointID)
	}
	store := resolvePath(filepath.Join(root, StoreDir))
	dest := resolvePath(filepath.Join(root, StoreDir, checkpointID))
	if dest == store || !within(store, dest) {
		return "", nil, fmt.Errorf("invalid checkpoint_id: %q", checkpointID)
	}
	data, err := os.ReadFile(filepath.Join(dest, "manifest.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil, fmt.Errorf("checkpoint not found: %s", checkpointID)
		}
		return "", nil, err
	}
	var manifest map[string]any
	if err := json.Unmarshal(data, &manifest); err != nil {
		return "", nil, err
	}
	files, filesOK := asMap(manifest["files"])
	if manifest["id"] != checkpointID || !filesOK {
		return "", nil, fmt.Errorf("corrupt checkpoint manifest: %s", checkpointID)
	}
	for rel, metaAny := range files {
		if _, err := safeRel(root, rel); err != nil {
			return "", nil, err
		}
		stored, err := storedPath(dest, rel)
		if err != nil {
			return "", nil, err
		}
		meta, _ := asMap(metaAny)
		if truthy(meta["exists"]) {
			content, err := os.ReadFile(stored)
			if err != nil {
				return "", nil, fmt.Errorf("checkpoint file missing: %s", rel)
			}
			if meta["sha256"] != sha256Hex(content) ||
				asInt(meta["bytes"]) != len(content) {
				return "", nil, fmt.Errorf(
					"checkpoint hash mismatch for %s; refusing to use it", rel)
			}
		}
	}
	return dest, manifest, nil
}

// DiffCheckpoint renders a unified diff of the worktree against a
// checkpoint, or "(no differences)\n".
func DiffCheckpoint(root, checkpointID string) (string, error) {
	root = resolvePath(root)
	dest, manifest, err := loadCheckpoint(root, checkpointID)
	if err != nil {
		return "", err
	}
	files, _ := asMap(manifest["files"])
	rels := make([]string, 0, len(files))
	for rel := range files {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	var chunks []string
	for _, rel := range rels {
		meta, _ := asMap(files[rel])
		current, err := safeRel(root, rel)
		if err != nil {
			return "", err
		}
		var old, newData []byte
		if truthy(meta["exists"]) {
			stored, err := storedPath(dest, rel)
			if err != nil {
				return "", err
			}
			old, _ = os.ReadFile(stored)
		}
		if info, err := os.Stat(current); err == nil && info.Mode().IsRegular() {
			newData, _ = os.ReadFile(current)
		}
		if sha256Hex(old) == sha256Hex(newData) {
			continue
		}
		if utf8.Valid(old) && utf8.Valid(newData) {
			chunks = append(chunks, unifiedDiff(
				splitLinesKeepEnds(string(old)), splitLinesKeepEnds(string(newData)),
				"checkpoint/"+rel, "worktree/"+rel))
		} else {
			chunks = append(chunks, fmt.Sprintf(
				"Binary file %s changed (%d -> %d bytes)\n", rel, len(old), len(newData)))
		}
	}
	if len(chunks) == 0 {
		return "(no differences)\n", nil
	}
	return strings.Join(chunks, ""), nil
}

// Rollback restores checkpoint files (all of them, or only paths),
// snapshotting the current state first so the rollback is itself
// reversible via the returned safety_checkpoint id.
func Rollback(root, checkpointID string, paths []string) (map[string]any, error) {
	root = resolvePath(root)
	dest, manifest, err := loadCheckpoint(root, checkpointID)
	if err != nil {
		return nil, err
	}
	files, _ := asMap(manifest["files"])
	targets := paths
	if len(targets) == 0 {
		for rel := range files {
			targets = append(targets, rel)
		}
		sort.Strings(targets)
	}
	var unknown []string
	for _, t := range targets {
		if _, ok := files[t]; !ok {
			unknown = append(unknown, t)
		}
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("not in checkpoint: %v", unknown)
	}
	safety, err := CreateCheckpoint(root, targets, "pre-rollback-"+checkpointID)
	if err != nil {
		return nil, err
	}
	restored := []string{}
	removed := []string{}
	for _, rel := range targets {
		meta, _ := asMap(files[rel])
		target, err := safeRel(root, rel)
		if err != nil {
			return nil, err
		}
		if truthy(meta["exists"]) {
			stored, err := storedPath(dest, rel)
			if err != nil {
				return nil, err
			}
			data, err := os.ReadFile(stored)
			if err != nil {
				return nil, err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return nil, err
			}
			// Write through a fresh file when the target is a symlink so
			// rollback never writes outside the root via a planted link;
			// safeRel already refused links resolving outside.
			if info, err := os.Lstat(target); err == nil &&
				info.Mode()&os.ModeSymlink != 0 {
				if err := os.Remove(target); err != nil {
					return nil, err
				}
			}
			if err := os.WriteFile(target, data, 0o644); err != nil {
				return nil, err
			}
			restored = append(restored, rel)
		} else if info, err := os.Lstat(target); err == nil && !info.IsDir() {
			if err := os.Remove(target); err != nil {
				return nil, err
			}
			removed = append(removed, rel)
		}
	}
	return map[string]any{
		"checkpoint": checkpointID, "restored": restored,
		"removed": removed, "safety_checkpoint": safety["id"],
	}, nil
}

// splitLinesKeepEnds splits after each \n, keeping terminators, like
// Python str.splitlines(keepends=True) for \n-terminated text.
func splitLinesKeepEnds(s string) []string {
	var lines []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, s)
			break
		}
		lines = append(lines, s[:i+1])
		s = s[i+1:]
	}
	return lines
}

type diffOp struct {
	kind byte // ' ', '-', '+'
	line string
}

// unifiedDiff renders a difflib-style unified diff with 3 lines of context.
func unifiedDiff(oldLines, newLines []string, fromFile, toFile string) string {
	ops := diffOps(oldLines, newLines)
	// Group into hunks with 3 context lines, merging close groups.
	const ctx = 3
	var groups [][]int // indices into ops
	var group []int
	lastChange := -1 << 30
	for i, op := range ops {
		if op.kind == ' ' {
			continue
		}
		if len(group) > 0 && i-lastChange > 2*ctx+1 {
			for j := lastChange + 1; j <= lastChange+ctx; j++ {
				group = append(group, j)
			}
			groups = append(groups, group)
			group = nil
		}
		if len(group) == 0 {
			start := i - ctx
			if start < 0 {
				start = 0
			}
			for j := start; j < i; j++ {
				group = append(group, j)
			}
		} else {
			for j := lastChange + 1; j < i; j++ {
				group = append(group, j)
			}
		}
		group = append(group, i)
		lastChange = i
	}
	if len(group) > 0 {
		end := lastChange + ctx + 1
		if end > len(ops) {
			end = len(ops)
		}
		for j := lastChange + 1; j < end; j++ {
			group = append(group, j)
		}
		groups = append(groups, group)
	}
	if len(groups) == 0 {
		return ""
	}
	// Prefix counts of old/new lines consumed before each op.
	oldBefore := make([]int, len(ops)+1)
	newBefore := make([]int, len(ops)+1)
	for i, op := range ops {
		oldBefore[i+1], newBefore[i+1] = oldBefore[i], newBefore[i]
		if op.kind != '+' {
			oldBefore[i+1]++
		}
		if op.kind != '-' {
			newBefore[i+1]++
		}
	}
	var b strings.Builder
	b.WriteString("--- " + fromFile + "\n")
	b.WriteString("+++ " + toFile + "\n")
	rangeStr := func(start, count int) string {
		// difflib: a zero-length range starts at the line before.
		beginning := start + 1
		if count == 0 {
			beginning--
		}
		if count == 1 {
			return itoa(beginning)
		}
		return itoa(beginning) + "," + itoa(count)
	}
	for _, g := range groups {
		first, last := g[0], g[len(g)-1]
		oldCount := oldBefore[last+1] - oldBefore[first]
		newCount := newBefore[last+1] - newBefore[first]
		b.WriteString("@@ -" + rangeStr(oldBefore[first], oldCount) +
			" +" + rangeStr(newBefore[first], newCount) + " @@\n")
		for _, idx := range g {
			b.WriteByte(ops[idx].kind)
			b.WriteString(ops[idx].line)
			if !strings.HasSuffix(ops[idx].line, "\n") {
				b.WriteString("\n")
			}
		}
	}
	return b.String()
}

// diffOps computes an LCS edit script. Common prefix/suffix are trimmed
// first; very large middles fall back to a whole-block replace so memory
// stays bounded.
func diffOps(a, b []string) []diffOp {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix &&
		a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	var ops []diffOp
	for _, line := range a[:prefix] {
		ops = append(ops, diffOp{' ', line})
	}
	midA := a[prefix : len(a)-suffix]
	midB := b[prefix : len(b)-suffix]
	if int64(len(midA))*int64(len(midB)) > 4_000_000 {
		for _, line := range midA {
			ops = append(ops, diffOp{'-', line})
		}
		for _, line := range midB {
			ops = append(ops, diffOp{'+', line})
		}
	} else {
		// LCS lengths table.
		lcs := make([][]int, len(midA)+1)
		for i := range lcs {
			lcs[i] = make([]int, len(midB)+1)
		}
		for i := len(midA) - 1; i >= 0; i-- {
			for j := len(midB) - 1; j >= 0; j-- {
				if midA[i] == midB[j] {
					lcs[i][j] = lcs[i+1][j+1] + 1
				} else if lcs[i+1][j] >= lcs[i][j+1] {
					lcs[i][j] = lcs[i+1][j]
				} else {
					lcs[i][j] = lcs[i][j+1]
				}
			}
		}
		i, j := 0, 0
		for i < len(midA) && j < len(midB) {
			switch {
			case midA[i] == midB[j]:
				ops = append(ops, diffOp{' ', midA[i]})
				i++
				j++
			case lcs[i+1][j] >= lcs[i][j+1]:
				ops = append(ops, diffOp{'-', midA[i]})
				i++
			default:
				ops = append(ops, diffOp{'+', midB[j]})
				j++
			}
		}
		for ; i < len(midA); i++ {
			ops = append(ops, diffOp{'-', midA[i]})
		}
		for ; j < len(midB); j++ {
			ops = append(ops, diffOp{'+', midB[j]})
		}
	}
	for _, line := range a[len(a)-suffix:] {
		ops = append(ops, diffOp{' ', line})
	}
	return ops
}
