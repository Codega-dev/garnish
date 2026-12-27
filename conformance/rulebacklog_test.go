package conformance

import "testing"

func TestRuleBacklogCounts(t *testing.T) {
	t.Parallel()
	if got := RuleBacklog("no-such-rule"); got != 0 {
		t.Errorf(`RuleBacklog("no-such-rule") = %d, want 0`, got)
	}

	exemptions := defaultExemptions()
	for _, rule := range []string{"hand-compose", "doc-invariant", "scan", "ignore-directive-budget"} {
		want := len(exemptions[rule]) + len(advisoryBaseline[rule])
		switch rule {
		case "hand-compose":
			want += len(handComposeBacklog) + len(handComposeFindingsBacklog)
		case "doc-invariant":
			want += len(pkgDocBacklog) + len(cmdInvariantBacklog)
		case "scan":
			want += len(unscannedWidgetBuilders)
		case "ignore-directive-budget":
			want += len(ignoreBudget)
		}
		if got := RuleBacklog(rule); got != want {
			t.Errorf("RuleBacklog(%q) = %d, want %d", rule, got, want)
		}
	}
}
