package pagecheck

import (
	"testing"

	"example.com/garnish/conformance"
)

func TestRuleBacklogCountsPageRules(t *testing.T) {
	oldSweep, oldLive := sweepBacklog, liveBacklog
	oldButton, oldParity := buttonRuleBacklog, parityBacklog
	t.Cleanup(func() {
		sweepBacklog, liveBacklog = oldSweep, oldLive
		buttonRuleBacklog, parityBacklog = oldButton, oldParity
	})

	sweepBacklog = map[string]map[string]int{"a.glimmer": {"r-x": 4}}
	liveBacklog = map[string]map[string]int{"b": {"r-x": 2, "r-y": 1}}
	buttonRuleBacklog = map[string]int{"r-x c.go": 1, "r-xy d.go": 1}
	parityBacklog = map[string]int{"e": 3}

	cases := []struct {
		rule string
		want int
	}{
		{"r-x", 3},
		{"r-y", 1},
		{"r-xy", 1},
		{conformance.RulePreviewParity, 1},
		{"none", 0},
	}
	for _, c := range cases {
		if got := RuleBacklog(c.rule); got != c.want {
			t.Errorf("RuleBacklog(%q) = %d, want %d", c.rule, got, c.want)
		}
	}
}
