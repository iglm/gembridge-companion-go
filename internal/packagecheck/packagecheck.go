// Package packagecheck is the deterministic preflight for app/game
// packages (Xbox, Windows, Android) before anyone tries to install or
// submit them. It validates only what a server can validate from
// declared metadata: identity format, strictly increasing version,
// artifact hash/size, required assets with dimensions and hashes.
//
// It deliberately does NOT install, launch or control any console,
// desktop or phone (allow_shell=false; no device control from here).
// Device proof is a separate checklist that must be executed on the
// final device and reported back with evidence hashes; this package
// only checks that the reported checklist is complete and bound to
// evidence, and keeps the two stages visibly separate in its result:
// server_ok (metadata) vs device_ok (reported device proof).
package packagecheck

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/iglm/gembridge-companion-go/internal/missionqueue"
)

type Asset struct {
	Kind   string `json:"kind"` // icon | splash | screenshot | feature
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type DeviceCheck struct {
	ID             string `json:"id"`
	Status         string `json:"status"` // passed | failed | pending
	EvidenceSHA256 string `json:"evidence_sha256,omitempty"`
	Note           string `json:"note,omitempty"`
}

type Input struct {
	Platform            string        `json:"platform"` // xbox | windows | android
	PackageName         string        `json:"package_name"`
	Publisher           string        `json:"publisher"`
	Version             string        `json:"version"`
	VersionCode         int           `json:"version_code"`
	PreviousVersion     string        `json:"previous_version,omitempty"`
	PreviousVersionCode int           `json:"previous_version_code,omitempty"`
	ArtifactName        string        `json:"artifact_name"`
	ArtifactBytes       int64         `json:"artifact_bytes"`
	ArtifactSHA256      string        `json:"artifact_sha256"`
	Assets              []Asset       `json:"assets"`
	DeviceChecklist     []DeviceCheck `json:"device_checklist"`
}

type Result struct {
	Platform string   `json:"platform"`
	ServerOK bool     `json:"server_ok"`
	DeviceOK bool     `json:"device_ok"`
	Ready    bool     `json:"ready_for_submission"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
	// DeviceRequired lists the checklist ids still owed on the final
	// device; the server cannot discharge them.
	DeviceRequired []string `json:"device_required"`
	Stage          string   `json:"stage"` // metadata | device-proof | ready
}

var (
	androidPackageRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
	// Partner Center identity names: letters, digits, dots, hyphens.
	storeIdentityRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.\-]{2,}$`)
	versionRe       = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

// RequiredAssets is the house minimum per platform. It is a floor for
// catching missing/undersized assets early, not a substitute for the
// store's own certification rules.
func RequiredAssets(platform string) map[string][2]int {
	switch platform {
	case "xbox":
		return map[string][2]int{"icon": {512, 512}, "splash": {1920, 1080}, "screenshot": {1280, 720}}
	case "windows":
		return map[string][2]int{"icon": {512, 512}, "screenshot": {1280, 720}}
	case "android":
		return map[string][2]int{"icon": {512, 512}, "feature": {1024, 500}, "screenshot": {720, 1280}}
	}
	return nil
}

// RequiredDeviceChecks must be executed on the final device; each one
// needs status=passed plus an evidence hash (photo/screenshot/log).
func RequiredDeviceChecks(platform string) []string {
	base := []string{"install", "launch", "core_flow", "restart_persistence"}
	switch platform {
	case "xbox":
		return append(base, "controller_navigation", "tv_safe_area")
	case "windows":
		return append(base, "uninstall_reinstall")
	case "android":
		return append(base, "uninstall_reinstall", "offline_launch")
	}
	return base
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	if !versionRe.MatchString(v) {
		return out, false
	}
	for i, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func versionGreater(a, b [3]int) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// Validate runs the full preflight. Errors are server-side metadata
// failures; device gaps land in DeviceRequired (and block Ready)
// without being misreported as server failures.
func Validate(in Input) Result {
	platform := strings.ToLower(strings.TrimSpace(in.Platform))
	res := Result{Platform: platform, Errors: []string{}, Warnings: []string{},
		DeviceRequired: []string{}, Stage: "metadata"}
	errf := func(format string, args ...any) {
		res.Errors = append(res.Errors, fmt.Sprintf(format, args...))
	}
	if RequiredAssets(platform) == nil {
		errf("platform must be xbox, windows or android, got %q", in.Platform)
		return res
	}
	// Identity.
	name := strings.TrimSpace(in.PackageName)
	if platform == "android" {
		if !androidPackageRe.MatchString(name) {
			errf("package_name %q is not a valid Android applicationId (lowercase reverse-domain)", name)
		}
	} else if !storeIdentityRe.MatchString(name) {
		errf("package_name %q is not a valid store identity name (letters/digits/dots/hyphens)", name)
	}
	if strings.TrimSpace(in.Publisher) == "" {
		errf("publisher is required and must match the store account identity exactly")
	}
	// Version must be well-formed and strictly increasing.
	version, ok := parseVersion(strings.TrimSpace(in.Version))
	if !ok {
		errf("version %q must be numeric x.y.z", in.Version)
	}
	if in.PreviousVersion != "" {
		prev, pok := parseVersion(strings.TrimSpace(in.PreviousVersion))
		if !pok {
			errf("previous_version %q must be numeric x.y.z", in.PreviousVersion)
		} else if ok && !versionGreater(version, prev) {
			errf("version %s is not greater than previous_version %s", in.Version, in.PreviousVersion)
		}
	}
	if in.VersionCode < 0 || in.PreviousVersionCode < 0 {
		errf("version_code values cannot be negative")
	}
	if platform == "android" && in.VersionCode == 0 {
		errf("android requires version_code >= 1")
	}
	if in.PreviousVersionCode > 0 && in.VersionCode <= in.PreviousVersionCode {
		errf("version_code %d is not greater than previous_version_code %d", in.VersionCode, in.PreviousVersionCode)
	}
	// Artifact binding.
	if strings.TrimSpace(in.ArtifactName) == "" {
		errf("artifact_name is required")
	}
	if in.ArtifactBytes <= 0 {
		errf("artifact_bytes must be > 0")
	}
	if !missionqueue.IsSHA256Hex(strings.ToLower(strings.TrimSpace(in.ArtifactSHA256))) {
		errf("artifact_sha256 must be a 64-char hex SHA-256 of the exact package file")
	}
	// Assets: required kinds present, sized, hashed, icon square.
	byKind := map[string][]Asset{}
	for _, a := range in.Assets {
		kind := strings.ToLower(strings.TrimSpace(a.Kind))
		byKind[kind] = append(byKind[kind], a)
		if a.Width <= 0 || a.Height <= 0 || a.Bytes <= 0 {
			errf("asset %q (%s) needs positive width/height/bytes", a.Name, kind)
		}
		if !missionqueue.IsSHA256Hex(strings.ToLower(strings.TrimSpace(a.SHA256))) {
			errf("asset %q (%s) sha256 must be a 64-char hex digest", a.Name, kind)
		}
		if kind == "icon" && a.Width != a.Height {
			errf("icon asset %q must be square, got %dx%d", a.Name, a.Width, a.Height)
		}
	}
	for kind, min := range RequiredAssets(platform) {
		found := false
		for _, a := range byKind[kind] {
			// Screenshots may be portrait or landscape; accept either
			// orientation meeting both minimums.
			if (a.Width >= min[0] && a.Height >= min[1]) ||
				(kind == "screenshot" && a.Width >= min[1] && a.Height >= min[0]) {
				found = true
			}
		}
		if !found {
			errf("missing required %s asset at least %dx%d for %s", kind, min[0], min[1], platform)
		}
	}
	res.ServerOK = len(res.Errors) == 0
	// Device proof: reported, evidence-bound, never executed here.
	reported := map[string]DeviceCheck{}
	for _, c := range in.DeviceChecklist {
		reported[strings.TrimSpace(c.ID)] = c
	}
	for _, id := range RequiredDeviceChecks(platform) {
		c, present := reported[id]
		switch {
		case !present:
			res.DeviceRequired = append(res.DeviceRequired, id)
		case strings.ToLower(strings.TrimSpace(c.Status)) != "passed":
			res.DeviceRequired = append(res.DeviceRequired, id)
			if strings.ToLower(strings.TrimSpace(c.Status)) == "failed" {
				res.Warnings = append(res.Warnings,
					fmt.Sprintf("device check %s reported FAILED on the final device; fix and re-run there", id))
			}
		case !missionqueue.IsSHA256Hex(strings.ToLower(strings.TrimSpace(c.EvidenceSHA256))):
			res.DeviceRequired = append(res.DeviceRequired, id)
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("device check %s claims passed without evidence_sha256; declared is not verified", id))
		}
	}
	sort.Strings(res.DeviceRequired)
	res.DeviceOK = len(res.DeviceRequired) == 0
	res.Ready = res.ServerOK && res.DeviceOK
	switch {
	case res.Ready:
		res.Stage = "ready"
	case res.ServerOK:
		res.Stage = "device-proof"
	}
	return res
}
