// Package coordination holds the pure, deterministic rules that keep
// several agents from stepping on each other in GemBridge:
//
//   - file concessions: an agent claims the paths it will edit before
//     editing and releases them when done; overlapping claims by another
//     agent are rejected with an explicit conflict, never silently merged;
//   - handoffs: a structured record (files touched, tests run, risks,
//     next step) that is rejected when any field is empty, so state and
//     evidence survive the agent that produced them;
//   - blockers: cause, who unblocks and what keeps advancing are all
//     mandatory; an ambiguous "blocked" is not representable;
//   - producer != verifier: completion requires a verifier different
//     from the producer, the mission owner and the submitter.
//
// The package is deliberately side-effect free: it never runs commands,
// touches systemd, a desktop or a console. In the GemBridge environment
// allow_shell=false, so execution happens wherever each agent works and
// only the records are validated here. Persistence and MCP wiring live in
// the server package; these functions are the shared contract.
package coordination

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
)

// Concession is one agent's exclusive claim over a set of paths for one
// mission. Paths are workspace-relative; a trailing "/" claims a whole
// directory subtree.
type Concession struct {
	MissionID string    `json:"mission_id"`
	Agent     string    `json:"agent"`
	Paths     []string  `json:"paths"`
	ClaimedAt time.Time `json:"claimed_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// NormalizePath cleans a workspace-relative path and rejects absolute
// paths and parent escapes, so two spellings of the same file collide.
func NormalizePath(p string) (string, error) {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" {
		return "", fmt.Errorf("empty path")
	}
	if strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("path %q must be workspace-relative", p)
	}
	dir := strings.HasSuffix(p, "/")
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("path %q escapes the workspace", p)
	}
	if dir {
		clean += "/"
	}
	return clean, nil
}

// PathsOverlap reports whether two normalized paths claim the same file:
// equal paths, or one directory claim covering the other path.
func PathsOverlap(a, b string) bool {
	if a == b {
		return true
	}
	if strings.HasSuffix(a, "/") && strings.HasPrefix(b, a) {
		return true
	}
	if strings.HasSuffix(b, "/") && strings.HasPrefix(a, b) {
		return true
	}
	return false
}

// Registry is the in-memory set of live file concessions. Callers persist
// it with the queue; expiry is evaluated against an injected clock so
// tests and replays stay deterministic.
type Registry struct {
	Concessions []Concession `json:"concessions"`
}

// Claim registers an exclusive concession. It fails, naming the holder,
// when another agent already claims an overlapping path and that claim
// has not expired. Re-claiming your own paths renews the concession.
func (r *Registry) Claim(missionID, agent string, paths []string, ttl time.Duration, now time.Time) (Concession, error) {
	missionID = strings.TrimSpace(missionID)
	agent = strings.TrimSpace(agent)
	if missionID == "" || agent == "" {
		return Concession{}, fmt.Errorf("claim requires mission_id and agent")
	}
	if ttl <= 0 {
		return Concession{}, fmt.Errorf("claim requires a positive ttl")
	}
	if len(paths) == 0 {
		return Concession{}, fmt.Errorf("claim requires at least one path")
	}
	normalized := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, p := range paths {
		n, err := NormalizePath(p)
		if err != nil {
			return Concession{}, err
		}
		if !seen[n] {
			seen[n] = true
			normalized = append(normalized, n)
		}
	}
	sort.Strings(normalized)
	r.prune(now)
	for _, existing := range r.Concessions {
		if existing.Agent == agent && existing.MissionID == missionID {
			continue
		}
		for _, held := range existing.Paths {
			for _, want := range normalized {
				if PathsOverlap(held, want) {
					return Concession{}, fmt.Errorf(
						"path %q is claimed by agent %q for mission %q until %s; coordinate or wait for release/expiry",
						want, existing.Agent, existing.MissionID,
						existing.ExpiresAt.UTC().Format(time.RFC3339))
				}
			}
		}
	}
	// Renewal replaces the agent's previous concession for this mission.
	kept := r.Concessions[:0]
	for _, existing := range r.Concessions {
		if !(existing.Agent == agent && existing.MissionID == missionID) {
			kept = append(kept, existing)
		}
	}
	r.Concessions = kept
	c := Concession{
		MissionID: missionID,
		Agent:     agent,
		Paths:     normalized,
		ClaimedAt: now.UTC(),
		ExpiresAt: now.UTC().Add(ttl),
	}
	r.Concessions = append(r.Concessions, c)
	return c, nil
}

// Release drops the agent's concession for a mission. Releasing a claim
// you do not hold is an error, so a lost update cannot free another
// agent's files. It returns the paths that were released.
func (r *Registry) Release(missionID, agent string, now time.Time) ([]string, error) {
	r.prune(now)
	for i, existing := range r.Concessions {
		if existing.MissionID == missionID && existing.Agent == agent {
			r.Concessions = append(r.Concessions[:i], r.Concessions[i+1:]...)
			return existing.Paths, nil
		}
	}
	return nil, fmt.Errorf("agent %q holds no concession for mission %q", agent, missionID)
}

// Holder returns the live concession covering a path, if any.
func (r *Registry) Holder(p string, now time.Time) (Concession, bool) {
	n, err := NormalizePath(p)
	if err != nil {
		return Concession{}, false
	}
	r.prune(now)
	for _, existing := range r.Concessions {
		for _, held := range existing.Paths {
			if PathsOverlap(held, n) {
				return existing, true
			}
		}
	}
	return Concession{}, false
}

func (r *Registry) prune(now time.Time) {
	kept := r.Concessions[:0]
	for _, c := range r.Concessions {
		if now.Before(c.ExpiresAt) {
			kept = append(kept, c)
		}
	}
	r.Concessions = kept
}

// Handoff is the minimum record an agent leaves when it stops, delegates
// or submits for verification. Empty fields are rejected: a handoff that
// does not say what was touched, what was tested, what is risky and what
// comes next loses state the moment the session ends.
type Handoff struct {
	MissionID    string   `json:"mission_id"`
	Agent        string   `json:"agent"`
	FilesTouched []string `json:"files_touched"`
	TestsRun     []string `json:"tests_run"`
	Risks        []string `json:"risks"`
	NextStep     string   `json:"next_step"`
}

func cleanList(in []string) []string {
	var out []string
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// ValidateHandoff returns the cleaned handoff or an error listing every
// missing field at once, so the agent fixes it in one round trip.
func ValidateHandoff(h Handoff) (Handoff, error) {
	h.MissionID = strings.TrimSpace(h.MissionID)
	h.Agent = strings.TrimSpace(h.Agent)
	h.FilesTouched = cleanList(h.FilesTouched)
	h.TestsRun = cleanList(h.TestsRun)
	h.Risks = cleanList(h.Risks)
	h.NextStep = strings.TrimSpace(h.NextStep)
	var missing []string
	if h.MissionID == "" {
		missing = append(missing, "mission_id")
	}
	if h.Agent == "" {
		missing = append(missing, "agent")
	}
	if len(h.FilesTouched) == 0 {
		missing = append(missing, "files_touched")
	}
	if len(h.TestsRun) == 0 {
		missing = append(missing, "tests_run (name the check, or state explicitly that none could run and why)")
	}
	if len(h.Risks) == 0 {
		missing = append(missing, "risks (write 'none known' explicitly if so)")
	}
	if h.NextStep == "" {
		missing = append(missing, "next_step")
	}
	if len(missing) > 0 {
		return Handoff{}, fmt.Errorf("handoff incomplete, missing: %s", strings.Join(missing, ", "))
	}
	return h, nil
}

// Blocker is an explicit stop: cause, who unblocks and what keeps
// advancing meanwhile. All three are mandatory.
type Blocker struct {
	Reason               string   `json:"reason"`
	UnblockedBy          string   `json:"unblocked_by"`
	AdvancesWhileBlocked []string `json:"advances_while_blocked"`
}

// ValidateBlocker rejects ambiguous blockers that name no owner or no
// parallel progress.
func ValidateBlocker(b Blocker) (Blocker, error) {
	b.Reason = strings.TrimSpace(b.Reason)
	b.UnblockedBy = strings.TrimSpace(b.UnblockedBy)
	b.AdvancesWhileBlocked = cleanList(b.AdvancesWhileBlocked)
	var missing []string
	if b.Reason == "" {
		missing = append(missing, "reason (the concrete cause)")
	}
	if b.UnblockedBy == "" {
		missing = append(missing, "unblocked_by (who or what removes the block)")
	}
	if len(b.AdvancesWhileBlocked) == 0 {
		missing = append(missing, "advances_while_blocked (what still moves, or 'nothing' explicitly)")
	}
	if len(missing) > 0 {
		return Blocker{}, fmt.Errorf("blocker incomplete, missing: %s", strings.Join(missing, ", "))
	}
	return b, nil
}

// CheckVerifier enforces producer != verifier at completion time. The
// verifier must differ from the producer, the mission owner and whoever
// submitted the mission for verification; empty identities never pass.
func CheckVerifier(producer, owner, submitter, verifier string) error {
	verifier = strings.TrimSpace(verifier)
	if verifier == "" {
		return fmt.Errorf("completion requires a named verifier")
	}
	for _, role := range []struct{ name, who string }{
		{"producer", producer}, {"owner", owner}, {"submitter", submitter},
	} {
		if who := strings.TrimSpace(role.who); who != "" && who == verifier {
			return fmt.Errorf("verifier %q is also the %s; producer and verifier must differ", verifier, role.name)
		}
	}
	return nil
}
