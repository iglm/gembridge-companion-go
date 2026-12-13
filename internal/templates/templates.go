// Package templates is a faithful Go port of the Python
// gembridge_companion.mission_queue.templates_generic registry: generic,
// domain-free developer mission templates (refactor, review, bugfix,
// migration, onboarding, release, ...). Standard library only.
package templates

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Version is the template registry version, embedded in every template id.
const Version = "1"

// MissionTemplate mirrors the Python MissionTemplate dataclass.
type MissionTemplate struct {
	TemplateID         string
	Title              string
	ObjectiveTemplate  string
	RequiredParams     []string
	VerificationChecks []string
	DefaultOwner       string
}

// ToMap returns the template as a map[string]any with Python field names.
func (t MissionTemplate) ToMap() map[string]any {
	return map[string]any{
		"template_id":         t.TemplateID,
		"title":               t.Title,
		"objective_template":  t.ObjectiveTemplate,
		"required_params":     append([]string{}, t.RequiredParams...),
		"verification_checks": append([]string{}, t.VerificationChecks...),
		"default_owner":       t.DefaultOwner,
	}
}

var paramNameRx = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var placeholderRx = regexp.MustCompile(`\{\{([a-zA-Z0-9_-]+)\}\}`)

// ValidateParameterNames rejects parameter names outside [a-zA-Z0-9_-]{1,64}.
func ValidateParameterNames(params map[string]any) error {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys) // deterministic; Python uses insertion order
	for _, k := range keys {
		if !paramNameRx.MatchString(k) {
			return fmt.Errorf("Nombre de parametro invalido: '%s'", k)
		}
	}
	return nil
}

// RenderTemplateText substitutes {{name}} placeholders; a missing
// parameter is an error, never a silent blank.
func RenderTemplateText(templateText string, parameters map[string]any) (string, error) {
	if err := ValidateParameterNames(parameters); err != nil {
		return "", err
	}
	var renderErr error
	out := placeholderRx.ReplaceAllStringFunc(templateText, func(match string) string {
		name := placeholderRx.FindStringSubmatch(match)[1]
		value, ok := parameters[name]
		if !ok {
			renderErr = fmt.Errorf("Parametro faltante para plantilla: '%s'", name)
			return match
		}
		return pyStr(value)
	})
	if renderErr != nil {
		return "", renderErr
	}
	return out, nil
}

func pyStr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return t
	case bool:
		if t {
			return "True"
		}
		return "False"
	case float64:
		s := strconv.FormatFloat(t, 'g', -1, 64)
		if !strings.ContainsAny(s, ".eE") {
			s += ".0"
		}
		return s
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case json.Number:
		return t.String()
	default:
		return fmt.Sprintf("%v", t)
	}
}

// Instantiate renders the template into a mission item map. Empty owner
// falls back to DefaultOwner; empty status defaults to "lista" (the
// Python MissionStatus.LISTA default); empty reopenedFrom becomes nil.
func (t MissionTemplate) Instantiate(missionID, batchID string, parameters map[string]any, owner, status, reopenedFrom string) (map[string]any, error) {
	if parameters == nil {
		parameters = map[string]any{}
	}
	if err := ValidateParameterNames(parameters); err != nil {
		return nil, err
	}
	var missing []string
	for _, p := range t.RequiredParams {
		if v, ok := parameters[p]; !ok || v == nil {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		quoted := make([]string, len(missing))
		for i, m := range missing {
			quoted[i] = "'" + m + "'"
		}
		return nil, fmt.Errorf(
			"Faltan parametros obligatorios en plantilla '%s': [%s]",
			t.TemplateID, strings.Join(quoted, ", "))
	}
	objective, err := RenderTemplateText(t.ObjectiveTemplate, parameters)
	if err != nil {
		return nil, err
	}
	title, err := RenderTemplateText(t.Title, parameters)
	if err != nil {
		return nil, err
	}
	if owner == "" {
		owner = t.DefaultOwner
	}
	if status == "" {
		status = "lista"
	}
	paramsCopy := map[string]any{}
	for k, v := range parameters {
		paramsCopy[k] = v
	}
	var reopened any
	if reopenedFrom != "" {
		reopened = reopenedFrom
	}
	return map[string]any{
		"mission_id":          missionID,
		"batch_id":            batchID,
		"template_id":         t.TemplateID,
		"title":               title,
		"objective":           objective,
		"parameters":          paramsCopy,
		"status":              status,
		"owner":               owner,
		"verification_checks": append([]string{}, t.VerificationChecks...),
		"reopened_from":       reopened,
	}, nil
}

// GetGenericTemplates returns a fresh copy of the generic registry.
func GetGenericTemplates() map[string]MissionTemplate {
	return map[string]MissionTemplate{
		"refactor-with-tests": {
			TemplateID:         "tpl-refactor-with-tests-v1",
			Title:              "Refactor {{module}} with regression tests",
			ObjectiveTemplate:  "Map dependencies of '{{module}}', add regression tests, refactor in small steps, keep coverage >= {{coverage_pct}}%.",
			RequiredParams:     []string{"module", "coverage_pct"},
			VerificationChecks: []string{"Regression tests existed before the refactor", "Full suite green after, coverage target met or waived in writing", "Diff reviewed by someone other than the producer"},
			DefaultOwner:       "developer",
		},
		"review-pr": {
			TemplateID:         "tpl-review-pr-v1",
			Title:              "Review PR {{pr_ref}}",
			ObjectiveTemplate:  "Review '{{pr_ref}}' for correctness, tests, security boundaries and docs; report findings by severity.",
			RequiredParams:     []string{"pr_ref"},
			VerificationChecks: []string{"Every finding cites file and line", "No finding invented without reading the diff", "Approve/request-changes decision stated explicitly"},
			DefaultOwner:       "reviewer",
		},
		"fix-bug": {
			TemplateID:         "tpl-fix-bug-v1",
			Title:              "Fix bug {{bug_ref}}",
			ObjectiveTemplate:  "Reproduce '{{bug_ref}}' with a failing test, fix the root cause in '{{area}}', prove the test passes.",
			RequiredParams:     []string{"bug_ref", "area"},
			VerificationChecks: []string{"Failing reproduction test recorded before the fix", "Root cause stated, not just symptom patched", "Regression suite green"},
			DefaultOwner:       "developer",
		},
		"migration": {
			TemplateID:         "tpl-migration-v1",
			Title:              "Migrate {{subject}} from {{source}} to {{target}}",
			ObjectiveTemplate:  "Plan and execute migration of '{{subject}}' from '{{source}}' to '{{target}}' with a tested rollback.",
			RequiredParams:     []string{"subject", "source", "target"},
			VerificationChecks: []string{"Rollback rehearsed on a copy before production", "Data integrity checks before/after match", "Cutover window and owner named"},
			DefaultOwner:       "developer",
		},
		"onboarding": {
			TemplateID:         "tpl-onboarding-v1",
			Title:              "Onboard to {{project}}",
			ObjectiveTemplate:  "Map '{{project}}' architecture, run it locally, document the three riskiest areas and open questions.",
			RequiredParams:     []string{"project"},
			VerificationChecks: []string{"Local run reproduced from documented steps only", "Architecture map cites real modules", "Open questions listed, not guessed"},
			DefaultOwner:       "developer",
		},
		"release-check": {
			TemplateID:         "tpl-release-check-v1",
			Title:              "Release check {{version}}",
			ObjectiveTemplate:  "Verify release '{{version}}': changelog, version bump, CI green, artifact built from a clean tree.",
			RequiredParams:     []string{"version"},
			VerificationChecks: []string{"Changelog entry matches shipped changes", "CI green on the exact release commit", "Rollback/revert path stated"},
			DefaultOwner:       "maintainer",
		},
		"verify-others-work": {
			TemplateID:         "tpl-verify-others-work-v1",
			Title:              "Verify {{subject}} (read-only)",
			ObjectiveTemplate:  "Cold-review '{{subject}}' from {{source}} without editing it; verdict with structured findings.",
			RequiredParams:     []string{"subject", "source"},
			VerificationChecks: []string{"Producer and verifier differ", "Findings cite location/expected/found/correction", "Report saved in workspace"},
			DefaultOwner:       "verifier",
		},
		"research-with-sources": {
			TemplateID:         "tpl-research-with-sources-v1",
			Title:              "Research {{question}}",
			ObjectiveTemplate:  "Answer '{{question}}' only from preserved sources; every numeric claim carries value, unit, base, condition and source or is marked unverified.",
			RequiredParams:     []string{"question"},
			VerificationChecks: []string{"Claims CSV validates", "Verified claims have preserved sources", "Unverified items carry blocker codes"},
			DefaultOwner:       "researcher",
		},
		"csv-audit": {
			TemplateID:         "tpl-csv-audit-v1",
			Title:              "Audit CSV {{path}}",
			ObjectiveTemplate:  "Profile and schema-validate '{{path}}'; report corrupt rows, null semantics and duplicate claim ids.",
			RequiredParams:     []string{"path"},
			VerificationChecks: []string{"Schema validator output attached", "Nulls declared with blocker codes"},
			DefaultOwner:       "auditor",
		},
		"content-batch": {
			TemplateID:         "tpl-content-batch-v1",
			Title:              "Content batch from {{source}}",
			ObjectiveTemplate:  "Produce the declared content batch from '{{source}}' with claims CSV and full workspace report; publish nothing.",
			RequiredParams:     []string{"source"},
			VerificationChecks: []string{"Deliverables exist in workspace", "Claims validate", "No publication performed"},
			DefaultOwner:       "producer",
		},
		"quota-handover": {
			TemplateID:         "tpl-quota-handover-v1",
			Title:              "Handover {{subject}}",
			ObjectiveTemplate:  "Package state, evidence hashes, blockers and next step for '{{subject}}' so another agent resumes without the chat.",
			RequiredParams:     []string{"subject"},
			VerificationChecks: []string{"Handover report in workspace", "Evidence hashes match", "Next step is executable"},
			DefaultOwner:       "producer",
		},
		"cold-review": {
			TemplateID:         "tpl-cold-review-v1",
			Title:              "Cold review {{subject}}",
			ObjectiveTemplate:  "Review '{{subject}}' with no prior conversation context through numbers, logic and completeness lenses.",
			RequiredParams:     []string{"subject"},
			VerificationChecks: []string{"Reviewer had no producer context", "Graduated verdict stated"},
			DefaultOwner:       "verifier",
		},
		"apply-after-verification": {
			TemplateID:         "tpl-apply-after-verification-v1",
			Title:              "Apply verified {{subject}}",
			ObjectiveTemplate:  "Apply '{{subject}}' only after its verification dependency is done by a different verifier.",
			RequiredParams:     []string{"subject"},
			VerificationChecks: []string{"Dependency done before start", "Rollback path stated"},
			DefaultOwner:       "producer",
		},
	}
}

// ListTemplates returns the sorted template keys.
func ListTemplates() []string {
	keys := make([]string, 0)
	for k := range GetGenericTemplates() {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
