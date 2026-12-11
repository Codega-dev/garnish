package pages

import (
	"os"
	"testing"

	"example.com/garnish/conformance"
	"example.com/garnish/conformance/pagecheck"
)

// TestRuleIndexBacklogAllBacklogs checks both directions of the Backlog
// column in docs/kb/conformance/rules.md against every backlog. This is
// the one test that sees every backlog, so it decides `empty`: only this
// package can see conformance's, pagecheck's and pagesLiveBacklog's
// entries at once, so only here can a rule be proved to be listed nowhere.
func TestRuleIndexBacklogAllBacklogs(t *testing.T) {
	raw, err := os.ReadFile("../docs/kb/conformance/rules.md")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := conformance.ParseRuleIndex(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		m := conformance.RuleBacklog(row.Rule) + pagecheck.RuleBacklog(row.Rule)
		for _, inner := range pagesLiveBacklog {
			if _, ok := inner[row.Rule]; ok {
				m++
			}
		}
		want := "empty"
		if m > 0 {
			want = "listed"
		}
		if row.Backlog != want {
			t.Errorf("rule %s: index says %s, backlogs list %d entries; write %s", row.Rule, row.Backlog, m, want)
		}
	}
}
