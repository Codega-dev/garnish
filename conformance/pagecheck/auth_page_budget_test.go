package pagecheck

import (
	"testing"

	"example.com/garnish/conformance"
)

// TestBug_8a9e1b69_AuthPageButtonBudget pins that the sign-in page's one
// Filled primary stays inside the button-area budget: the card declares a
// fixed width, so the full-width button spans the card, not the page. The
// file has no sweepBacklog entry, so any finding fails.
func TestBug_8a9e1b69_AuthPageButtonBudget(t *testing.T) {
	findings, err := CheckGlimmerFile("../../pages/auth_page.glimmer.go", DefaultPageW, DefaultPageH)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleButtonAreaBudget {
			t.Errorf("button-area-budget at %dx%d: %s", DefaultPageW, DefaultPageH, f.Message)
		}
		t.Errorf("finding [%s]: %s", f.Rule, f.Message)
	}
}
