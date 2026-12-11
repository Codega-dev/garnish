package conformance

import "testing"

func TestRuleBacklogCounts(t *testing.T) {
	if got := RuleBacklog("no-such-rule"); got != 0 {
		t.Errorf(`RuleBacklog("no-such-rule") = %d, want 0`, got)
	}

	exemptions := defaultExemptions()
	for _, rule := range []string{"hand-compose", "doc-invariant", "scan"} {
		want := len(exemptions[rule]) + len(advisoryBaseline[rule])
		switch rule {
		case "hand-compose":
			want += len(handComposeBacklog) + len(handComposeUnconverted)
		case "doc-invariant":
			want += len(pkgDocBacklog) + len(cmdInvariantBacklog)
		case "scan":
			want += len(unscannedWidgetBuilders)
		}
		if got := RuleBacklog(rule); got != want {
			t.Errorf("RuleBacklog(%q) = %d, want %d", rule, got, want)
		}
	}

	saved := goBuiltCellsBacklog
	goBuiltCellsBacklog = map[string]int{"a.go": 5, "b.go": 1}
	t.Cleanup(func() { goBuiltCellsBacklog = saved })
	want := len(exemptions["go-built-cells"]) + len(advisoryBaseline["go-built-cells"]) + 2
	if got := RuleBacklog("go-built-cells"); got != want {
		t.Errorf(`RuleBacklog("go-built-cells") = %d, want %d (files counted, not their counts)`, got, want)
	}
}