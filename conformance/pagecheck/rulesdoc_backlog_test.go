package pagecheck

import (
	"os"
	"testing"

	"example.com/garnish/conformance"
)

// TestPageRuleIndexBacklog checks one direction of the Backlog column in
// docs/kb/conformance/rules.md: every rule (pagecheck's sweep maps can list
// non-page rules such as `clipping`) that this package's RuleBacklog lists
// entries for must say `listed` in the index.
func TestPageRuleIndexBacklog(t *testing.T) {
	raw, err := os.ReadFile("../../docs/kb/conformance/rules.md")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := conformance.ParseRuleIndex(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if m := RuleBacklog(row.Rule); m > 0 && row.Backlog != "listed" {
			t.Errorf("rule %s: index says %s, backlogs list %d entries; write listed", row.Rule, row.Backlog, m)
		}
	}
}
