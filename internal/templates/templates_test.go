package templates

import (
	"reflect"
	"strings"
	"testing"
)

func TestRegistryContents(t *testing.T) {
	want := []string{
		"apply-after-verification", "cold-review", "content-batch",
		"csv-audit", "fix-bug", "migration", "onboarding",
		"quota-handover", "refactor-with-tests", "release-check",
		"research-with-sources", "review-pr", "verify-others-work",
	}
	if got := ListTemplates(); !reflect.DeepEqual(got, want) {
		t.Fatalf("ListTemplates = %v, want %v", got, want)
	}
	for key, tpl := range GetGenericTemplates() {
		if tpl.TemplateID != "tpl-"+key+"-v"+Version {
			t.Fatalf("%s: template_id %q", key, tpl.TemplateID)
		}
		if tpl.DefaultOwner == "" || len(tpl.VerificationChecks) == 0 {
			t.Fatalf("%s: incomplete template %+v", key, tpl)
		}
	}
}

func TestNoDomainVocabulary(t *testing.T) {
	domainWords := []string{"checkout-page", "streaming-platform",
		"fertilizer", "field-plot", "course-platform"}
	for _, tpl := range GetGenericTemplates() {
		blob := strings.ToLower(tpl.Title + tpl.ObjectiveTemplate +
			" " + strings.Join(tpl.VerificationChecks, " "))
		for _, word := range domainWords {
			if strings.Contains(blob, word) {
				t.Fatalf("%s leaks domain word %q", tpl.TemplateID, word)
			}
		}
	}
}

func TestInstantiateRendersParams(t *testing.T) {
	tpl := GetGenericTemplates()["fix-bug"]
	item, err := tpl.Instantiate("M1", "B1",
		map[string]any{"bug_ref": "#42", "area": "auth"}, "", "lista", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(item["objective"].(string), "#42") {
		t.Fatalf("objective: %v", item["objective"])
	}
	if item["owner"] != "developer" || item["status"] != "lista" ||
		item["template_id"] != "tpl-fix-bug-v1" {
		t.Fatalf("unexpected item: %v", item)
	}
	if _, err := tpl.Instantiate("M2", "B1", map[string]any{}, "", "", ""); err == nil {
		t.Fatal("missing required params must fail")
	}
	if _, err := tpl.Instantiate("M3", "B1",
		map[string]any{"bug_ref": nil, "area": "auth"}, "", "", ""); err == nil {
		t.Fatal("nil required param must fail")
	}
	if _, err := RenderTemplateText("hi {{name}}", map[string]any{}); err == nil {
		t.Fatal("missing placeholder param must fail")
	}
	if _, err := RenderTemplateText("hi", map[string]any{"bad name!": 1}); err == nil {
		t.Fatal("invalid parameter name must fail")
	}
}
