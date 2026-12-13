// Command gembridge-companion-go is the Go companion for GemBridge:
// a standalone stdio MCP server (48 workflow_* tools) ported from the
// Python companion, plus the original synthetic demo. It never touches
// the production GemBridge service unless an operator points it at a
// state directory of their own choosing.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/iglm/gembridge-companion-go/internal/companion"
	"github.com/iglm/gembridge-companion-go/internal/contexttools"
	"github.com/iglm/gembridge-companion-go/internal/ecosystem"
	"github.com/iglm/gembridge-companion-go/internal/evidence"
	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
	"github.com/iglm/gembridge-companion-go/internal/packagecheck"
	"github.com/iglm/gembridge-companion-go/internal/retention"
	"github.com/iglm/gembridge-companion-go/internal/routehealth"
	"github.com/iglm/gembridge-companion-go/internal/server"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "version", "--version", "-version":
			fmt.Println("gembridge-companion-go", server.Version)
			return
		case "demo":
			if err := demo(); err != nil {
				fmt.Fprintln(os.Stderr, "demo:", err)
				os.Exit(1)
			}
			return
		case "ecosystem":
			if err := ecosystemDemo(); err != nil {
				fmt.Fprintln(os.Stderr, "ecosystem:", err)
				os.Exit(1)
			}
			return
		case "route-check":
			os.Exit(routeCheck(args[1:]))
		case "ecosystem-eval":
			os.Exit(ecosystemEval(args[1:]))
		case "queue-brief":
			os.Exit(queueBrief(args[1:]))
		case "context":
			os.Exit(contexttools.Main(args[1:], os.Stdout, os.Stderr))
		case "package-check":
			os.Exit(packageCheck(args[1:]))
		case "retention":
			os.Exit(retentionCmd(args[1:]))
		}
	}
	// Default: MCP stdio server, same flags/env as the Python companion.
	fs := flag.NewFlagSet("gembridge-companion-go", flag.ExitOnError)
	home, _ := os.UserHomeDir()
	defaultState := os.Getenv("GEMBRIDGE_COMPANION_HOME")
	if defaultState == "" {
		defaultState = filepath.Join(home, ".gembridge-companion")
	}
	defaultWorkspace := os.Getenv("GEMBRIDGE_COMPANION_WORKSPACE")
	if defaultWorkspace == "" {
		defaultWorkspace, _ = os.Getwd()
	}
	stateDir := fs.String("state-dir", defaultState,
		"Directory for persisted queue state (default: $GEMBRIDGE_COMPANION_HOME or ~/.gembridge-companion)")
	workspace := fs.String("workspace", defaultWorkspace,
		"Workspace root confining context/checkpoint/CSV tools (default: $GEMBRIDGE_COMPANION_WORKSPACE or cwd)")
	fs.Parse(args)
	companionSvc := server.NewCompanion(*stateDir, *workspace)
	os.Exit(server.NewMCPServer(companionSvc).Serve(os.Stdin, os.Stdout))
}

// demo runs one synthetic mission through the full lifecycle with
// invented data only: create, claim, evidence, distinct verifier.
func demo() error {
	q := companion.NewQueue()
	if _, err := q.Create("M-demo", "synthetic demo mission", companion.SizeS); err != nil {
		return err
	}
	if _, err := q.Claim("M-demo", "agent-producer", time.Minute); err != nil {
		return err
	}
	receipt := evidence.ForBytes("demo-evidence.txt", []byte("synthetic evidence"))
	if _, err := q.SubmitForVerification("M-demo", []string{"sha256:" + receipt.SHA256}); err != nil {
		return err
	}
	m, err := q.Verify("M-demo", "agent-verifier", true)
	if err != nil {
		return err
	}
	out := map[string]any{
		"mission":  m.ID,
		"status":   m.Status,
		"producer": m.Producer,
		"verifier": m.Verifier,
		"evidence": receipt,
		"tools":    len(server.Tools),
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// ecosystemDemo runs the five ecosystem policies on synthetic data:
// honest ignition, verification reassignment, avalanche containment,
// anti-noise silence and the light startup pack.
func ecosystemDemo() error {
	now := time.Date(2026, 12, 13, 6, 4, 0, 0, time.UTC)
	notices := ecosystem.IgnitionNotices([]ecosystem.Worker{
		{ID: "worker-synthetic", LastActivity: now.Add(-4 * time.Hour), ReadyMission: "M-synthetic", Authorized: true},
	}, now, 3*time.Hour)
	reassigned := ecosystem.ReassignStaleVerifications(
		[]ecosystem.PendingVerification{{Mission: "M-synthetic", Producer: "producer", Verifier: "stale"}},
		[]ecosystem.AgentActivity{
			{ID: "stale", LastActivity: now.Add(-6 * time.Hour)},
			{ID: "producer", LastActivity: now},
			{ID: "verifier", LastActivity: now.Add(-time.Minute)},
		}, now, 3*time.Hour)
	contained := ecosystem.Contain([]ecosystem.Incoming{
		{ID: "L1", Size: "L", ArrivedAt: now, NeedsHuman: true},
		{ID: "S1", Size: "S", ArrivedAt: now},
		{ID: "M1", Size: "M", ArrivedAt: now},
	}, 0, 2)
	filter := ecosystem.NewNoiseFilter(4*time.Hour, 22, 6)
	alert := ecosystem.Alert{Key: "synthetic", Hash: ecosystem.HashState("idle")}
	first := filter.ShouldSend(alert, now)
	repeat := filter.ShouldSend(alert, now.Add(24*time.Hour))
	pack := ecosystem.BuildStartupPack(
		[]string{"cola primero S/M/L", "verificador distinto del productor"},
		"sintético: 1 en curso, 2 en cola",
		[]ecosystem.Pointer{{Title: "Cerebro", Ref: "repo/cerebro"}, {Title: "Cola", Ref: "cola.json"}},
		40000)
	decision := ""
	if contained.Decision != nil {
		decision = contained.Decision.ID
	}
	out := map[string]any{
		"ignition_notices":       notices,
		"reassignments":          reassigned,
		"admitted":               contained.Admitted,
		"queued":                 contained.Queued,
		"one_decision":           decision,
		"alert_first":            first,
		"alert_repeat_same_hash": repeat,
		"startup_pack_bytes":     pack.Bytes,
		"startup_pack_budget":    pack.Budget,
		"startup_pack_sha256":    pack.SHA256,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// routeCheck probes the public GemBridge route with bounded retries
// and backoff. Exit 0 when any HTTP response arrives (401 counts:
// the MCP endpoint requires auth), 2 when the route stays silent.
// It sends no credentials and never claims a mission.
func routeCheck(args []string) int {
	fs := flag.NewFlagSet("route-check", flag.ExitOnError)
	attempts := fs.Int("attempts", 4, "probe attempts before declaring the route silent")
	timeout := fs.Duration("timeout", 12*time.Second, "per-attempt timeout")
	baseWait := fs.Duration("base-wait", 2*time.Second, "first backoff wait, doubling per retry")
	fs.Parse(args)
	url := "https://gembridge.lucasmateo.cloud/mcp"
	if fs.NArg() > 0 {
		url = fs.Arg(0)
	}
	rep := routehealth.Probe(context.Background(), url, routehealth.Options{
		Attempts: *attempts, Timeout: *timeout, BaseWait: *baseWait,
		Jitter: routehealth.DefaultJitter,
	})
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(rep)
	if rep.Healthy {
		return 0
	}
	return 2
}

// ecosystemEval runs the five ecosystem policies against the real
// queue in --state-dir. Read-only by default; --apply first recovers
// expired leases (grace 5m, max 3 attempts, then B-SIN-ACTIVIDAD)
// and persists anti-noise state so restarts do not re-announce.
// --authorized lists workers a human authorized to ignite (comma
// separated); without it, honest ignition stays silent by design.
func ecosystemEval(args []string) int {
	fs := flag.NewFlagSet("ecosystem-eval", flag.ExitOnError)
	home, _ := os.UserHomeDir()
	defaultState := os.Getenv("GEMBRIDGE_COMPANION_HOME")
	if defaultState == "" {
		defaultState = filepath.Join(home, ".gembridge-companion")
	}
	stateDir := fs.String("state-dir", defaultState, "queue state directory")
	apply := fs.Bool("apply", false, "recover expired leases and persist anti-noise state")
	authorizedFlag := fs.String("authorized", "", "comma-separated workers authorized for ignition notices")
	fs.Parse(args)
	authorized := map[string]bool{}
	for _, w := range splitComma(*authorizedFlag) {
		authorized[w] = true
	}
	companionSvc := server.NewCompanion(*stateDir, ".")
	out := map[string]any{}
	if *apply {
		recoveries, err := companionSvc.RecoverLeases()
		if err != nil {
			fmt.Fprintln(os.Stderr, "ecosystem-eval recover:", err)
			return 1
		}
		out["lease_recoveries"] = recoveries
	}
	eval, err := companionSvc.EvaluateNow(authorized, *apply)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ecosystem-eval:", err)
		return 1
	}
	out["ecosystem"] = eval
	out["applied"] = *apply
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
	return 0
}

func splitComma(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			if part := s[start:i]; part != "" {
				out = append(out, part)
			}
			start = i + 1
		}
	}
	return out
}

// queueBrief prints the one-call queue summary (exact counts, compact
// entries, declared omission, one human decision) as JSON, or with
// --markdown the ready-to-send text. --route-check adds the bounded
// public-route probe. Read-only: never claims or sends credentials.
func queueBrief(args []string) int {
	fs := flag.NewFlagSet("queue-brief", flag.ExitOnError)
	home, _ := os.UserHomeDir()
	defaultState := os.Getenv("GEMBRIDGE_COMPANION_HOME")
	if defaultState == "" {
		defaultState = filepath.Join(home, ".gembridge-companion")
	}
	stateDir := fs.String("state-dir", defaultState, "queue state directory")
	maxPer := fs.Int("max-per-status", 8, "compact entries shown per status")
	maxBytes := fs.Int("max-bytes", 12000, "hard byte budget for the JSON brief")
	markdown := fs.Bool("markdown", false, "print only the Markdown brief")
	route := fs.Bool("route-check", false, "also probe the public route (bounded, no credentials)")
	fs.Parse(args)
	companionSvc := server.NewCompanion(*stateDir, ".")
	out, err := companionSvc.QueueBrief(map[string]any{
		"max_per_status": *maxPer, "max_bytes": *maxBytes,
		"include_route_health": *route,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "queue-brief:", err)
		return 1
	}
	if *markdown {
		fmt.Print(out["markdown"])
		return 0
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
	return 0
}

// packageCheck runs the Xbox/Windows/Android package preflight over a
// JSON metadata file chosen by the operator. Exit 0 only when the
// package is ready (server metadata OK and device proof complete);
// exit 2 when checks are still owed or metadata fails. It installs
// and controls nothing.
func packageCheck(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: gembridge-companion-go package-check <metadata.json>")
		return 2
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "package-check:", err)
		return 2
	}
	var in packagecheck.Input
	if err := json.Unmarshal(data, &in); err != nil {
		fmt.Fprintln(os.Stderr, "package-check: invalid JSON:", err)
		return 2
	}
	res := packagecheck.Validate(in)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{
		"result":                 res,
		"required_assets":        packagecheck.RequiredAssets(res.Platform),
		"required_device_checks": packagecheck.RequiredDeviceChecks(res.Platform),
	})
	if res.Ready {
		return 0
	}
	return 2
}

// retentionCmd bounds growth without blind deletion. Dry-run is
// the default everywhere; --apply is explicit and still refuses
// unique copies (see internal/retention).
//
//	retention plan      --state-dir DIR [--archive-after-days 90] [--max-completed 200]
//	retention archive   --state-dir DIR [--apply]   (archive+index under DIR/archive/)
//	retention artifacts --root DIR [--root DIR2] [--archived-index index.jsonl] [--apply --manifest FILE]
//	retention backups   --state-dir DIR [--keep-recent 20] [--daily-days 14] [--weekly-weeks 8] [--apply]
//	retention budget    --root DIR [--root DIR2] --max-bytes N   (exit 2 when over budget)
func retentionCmd(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: gembridge-companion-go retention plan|archive|artifacts|backups|budget [flags]")
		return 2
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	switch args[0] {
	case "plan", "archive":
		fs := flag.NewFlagSet("retention "+args[0], flag.ExitOnError)
		home, _ := os.UserHomeDir()
		defaultState := os.Getenv("GEMBRIDGE_COMPANION_HOME")
		if defaultState == "" {
			defaultState = filepath.Join(home, ".gembridge-companion")
		}
		stateDir := fs.String("state-dir", defaultState, "queue state directory")
		days := fs.Int("archive-after-days", 90, "archive completed missions older than N days (0=off)")
		maxCompleted := fs.Int("max-completed", 200, "max completed missions kept live (0=off)")
		apply := fs.Bool("apply", false, "actually archive (default dry-run)")
		fs.Parse(args[1:])
		queuePath := filepath.Join(*stateDir, "queue.json")
		q, err := missionqueue.LoadJSON(queuePath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "retention:", err)
			return 1
		}
		stamp := time.Now().UTC().Format("20060102T150405Z")
		archivePath := filepath.Join(*stateDir, "archive", "missions-"+stamp+".json")
		indexPath := filepath.Join(*stateDir, "archive", "index.jsonl")
		policy := retention.Policy{ArchiveAfterDays: *days, MaxCompletedLive: *maxCompleted}
		plan := retention.PlanArchive(q, policy, time.Now().UTC(), archivePath)
		if args[0] == "plan" || !*apply {
			_ = enc.Encode(map[string]any{"plan": plan, "applied": false})
			return 0
		}
		res, err := retention.ApplyArchive(q, plan, archivePath, indexPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "retention archive:", err)
			return 1
		}
		if res.RemovedLive > 0 {
			if err := q.SaveJSON(queuePath); err != nil {
				fmt.Fprintln(os.Stderr, "retention archive: archive written but queue save failed:", err)
				return 1
			}
		}
		_ = enc.Encode(map[string]any{"plan": plan, "applied": true, "result": res})
		return 0
	case "artifacts":
		fs := flag.NewFlagSet("retention artifacts", flag.ExitOnError)
		var roots multiFlag
		fs.Var(&roots, "root", "artifact root directory (repeatable)")
		archivedIndex := fs.String("archived-index", "", "JSONL index/manifest with verified archived sha256 values")
		apply := fs.Bool("apply", false, "actually delete safe candidates (default dry-run)")
		manifest := fs.String("manifest", "", "deletion manifest JSONL (required with --apply)")
		fs.Parse(args[1:])
		if len(roots) == 0 {
			fmt.Fprintln(os.Stderr, "retention artifacts: at least one --root is required")
			return 2
		}
		archived := map[string]bool{}
		if *archivedIndex != "" {
			var err error
			archived, err = retention.LoadArchivedHashes(*archivedIndex)
			if err != nil {
				fmt.Fprintln(os.Stderr, "retention artifacts:", err)
				return 1
			}
		}
		arts, err := retention.Inventory(roots, time.Now().UTC())
		if err != nil {
			fmt.Fprintln(os.Stderr, "retention artifacts:", err)
			return 1
		}
		plan := retention.PlanCleanup(roots, arts, archived)
		res, err := retention.ApplyCleanup(plan, *manifest, !*apply)
		if err != nil {
			fmt.Fprintln(os.Stderr, "retention artifacts:", err)
			return 1
		}
		_ = enc.Encode(map[string]any{"plan": plan, "result": res})
		return 0
	case "backups":
		fs := flag.NewFlagSet("retention backups", flag.ExitOnError)
		home, _ := os.UserHomeDir()
		defaultState := os.Getenv("GEMBRIDGE_COMPANION_HOME")
		if defaultState == "" {
			defaultState = filepath.Join(home, ".gembridge-companion")
		}
		stateDir := fs.String("state-dir", defaultState, "queue state directory")
		def := missionqueue.DefaultBackupPolicy()
		keepRecent := fs.Int("keep-recent", def.KeepRecent, "newest queue.json.bak-* snapshots kept")
		dailyDays := fs.Int("daily-days", def.DailyDays, "keep newest snapshot per day for N days")
		weeklyWeeks := fs.Int("weekly-weeks", def.WeeklyWeeks, "keep newest snapshot per ISO week for N weeks")
		apply := fs.Bool("apply", false, "archive excess compressed with verified manifest (default dry-run)")
		fs.Parse(args[1:])
		policy := missionqueue.BackupPolicy{KeepRecent: *keepRecent, DailyDays: *dailyDays, WeeklyWeeks: *weeklyWeeks}
		now := time.Now().UTC()
		plan, err := missionqueue.PlanQueueBackups(*stateDir, "queue.json", policy, now)
		if err != nil {
			fmt.Fprintln(os.Stderr, "retention backups:", err)
			return 1
		}
		if !*apply {
			_ = enc.Encode(map[string]any{"plan": plan, "applied": false})
			return 0
		}
		res, err := missionqueue.ApplyQueueBackupRotation(*stateDir, "queue.json", plan, now)
		if err != nil {
			fmt.Fprintln(os.Stderr, "retention backups:", err)
			return 1
		}
		_ = enc.Encode(map[string]any{"plan": plan, "applied": true, "result": res})
		return 0
	case "budget":
		fs := flag.NewFlagSet("retention budget", flag.ExitOnError)
		var roots multiFlag
		fs.Var(&roots, "root", "directory to measure (repeatable)")
		maxBytes := fs.Int64("max-bytes", 0, "total byte budget across roots (required)")
		fs.Parse(args[1:])
		if len(roots) == 0 || *maxBytes <= 0 {
			fmt.Fprintln(os.Stderr, "retention budget: --root and --max-bytes are required")
			return 2
		}
		perRoot := map[string]int64{}
		var total int64
		for _, root := range roots {
			var sum int64
			err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.Type().IsRegular() {
					if info, ierr := d.Info(); ierr == nil {
						sum += info.Size()
					}
				}
				return nil
			})
			if err != nil {
				fmt.Fprintln(os.Stderr, "retention budget:", err)
				return 1
			}
			perRoot[root] = sum
			total += sum
		}
		over := total > *maxBytes
		_ = enc.Encode(map[string]any{
			"roots": perRoot, "total_bytes": total,
			"max_bytes": *maxBytes, "over_budget": over,
		})
		if over {
			return 2
		}
		return 0
	default:
		fmt.Fprintln(os.Stderr, "usage: gembridge-companion-go retention plan|archive|artifacts|backups|budget [flags]")
		return 2
	}
}

type multiFlag []string

func (m *multiFlag) String() string { return fmt.Sprint([]string(*m)) }
func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}
