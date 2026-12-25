package conformance

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// Ceilings on the shrink-only lists.
//
// defaultExemptions, customSpacingBacklog and handComposeBacklog are
// shrink-only by convention ("never add an
// entry"), and TestExemptionsAreNotStale only checks that an entry still
// earns its keep — not that the list did not grow. TestShrinkOnlyListsDoNotGrow
// pins each list's size (and, for the file→count maps, the sum of counts)
// to a constant recorded HERE, in the test file, never derived from the
// lists. Growth now needs two edits in two files, one of them an explicit
// number in a test named for the rule, so it shows in review and in
// git blame.
//
// What this does not prevent: someone raising both the list and its
// ceiling in the same commit. That is acceptable because it is a
// deliberate, owner-visible act — the ceiling edit says why in the commit
// ("raising a ceiling needs the owner: say why in the commit"), and
// review plus blame see both numbers move together. What this does
// prevent is silent growth: adding an exemption entry without touching
// this file fails, which is exactly the accident the comment-only
// discipline allowed.

// exemptionCeiling pins, for each rule key of defaultExemptions(), the
// number of entries that rule excuses.
var exemptionCeiling = map[string]int{
	"raw-color":             4,
	"hand-drawing":          7,
	"magic-geometry":        1,
	"custom-spacing":        5,
	"catalog-drift":         1,
	"children-draw-pairing": 1,
	"redundant-chrome":      1,
	"min-size-floor":        13,
	"clipping":              1,
	"claims-offered-height": 2,
}

// Scalar ceilings, seeded with the current values. A new shrink-only list
// gets its own ceiling key here before it can grow.
const (
	customSpacingLenCeiling = 2

	handComposeBacklogLenCeiling = 8
	handComposeBacklogSumCeiling = 20
	// +1 for the design-tab AddTab in pages/designer_designs.go: a design
	// tab is opened at run time from the designs list, so the tab strip is
	// the live home, not a declared tree; the site carries an entry in
	// handComposeFindingsBacklog (Epic 1200.1, step 3).
	handComposeFindingsBacklogLenCeiling = 69
	handComposeFindingsBacklogSumCeiling = 223
)

// actualShrinkSizes reads the live shrink-only lists into the same key
// space as the ceilings: per-rule exemption entry counts plus the length
// (and count sums) of the backlog maps.
func actualShrinkSizes() map[string]int {
	actual := map[string]int{}
	for rule, keys := range defaultExemptions() {
		actual["exemption:"+rule] = len(keys)
	}
	actual["customSpacingBacklog.len"] = len(customSpacingBacklog())
	actual["handComposeBacklog.len"] = len(handComposeBacklog)
	for _, n := range handComposeBacklog {
		actual["handComposeBacklog.sum"] += n
	}
	actual["handComposeFindingsBacklog.len"] = len(handComposeFindingsBacklog)
	for _, n := range handComposeFindingsBacklog {
		actual["handComposeFindingsBacklog.sum"] += n
	}
	return actual
}

// ceilingSizes is the ceiling key space: the per-rule pin plus the scalar
// pins, so one comparison covers every list.
func ceilingSizes() map[string]int {
	ceiling := map[string]int{}
	for rule, n := range exemptionCeiling {
		ceiling["exemption:"+rule] = n
	}
	ceiling["customSpacingBacklog.len"] = customSpacingLenCeiling
	ceiling["handComposeBacklog.len"] = handComposeBacklogLenCeiling
	ceiling["handComposeBacklog.sum"] = handComposeBacklogSumCeiling
	ceiling["handComposeFindingsBacklog.len"] = handComposeFindingsBacklogLenCeiling
	ceiling["handComposeFindingsBacklog.sum"] = handComposeFindingsBacklogSumCeiling
	return ceiling
}

// ceilingProblems diffs live list sizes against their ceilings. Every
// ceiling must equal its live count exactly: a list counted above its ceiling
// fails naming the list (raising a ceiling needs the owner, said why in the
// commit), and a list counted below its ceiling fails telling the reader to
// lower the ceiling. A list with no ceiling entry fails: growth must arrive
// with its pin. Output is sorted, so repeated runs agree.
func ceilingProblems(actual, ceiling map[string]int) (problems, notes []string) {
	seen := map[string]bool{}
	var keys []string
	for k := range actual {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for k := range ceiling {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		have, want := actual[k], ceiling[k]
		switch {
		case have > want:
			problems = append(problems, fmt.Sprintf(
				"shrink-only list %q grew %d -> %d — raising a ceiling needs the owner: say why in the commit", k, want, have))
		case have < want:
			problems = append(problems, fmt.Sprintf(
				"%s shrank %d -> %d — lower the ceiling", k, want, have))
		}
	}
	return problems, notes
}

// TestCeilingsEqualCounts fails when any ceiling or per-file backlog count
// differs from its live count: larger leaves room for new findings to slip in,
// and smaller fails telling the reader to lower the number (a note is not
// enough). Reads the live tree and writes nothing; no theme, env or cwd.
func TestCeilingsEqualCounts(t *testing.T) {
	problems, _ := ceilingProblems(actualShrinkSizes(), ceilingSizes())
	for _, p := range problems {
		t.Error(p)
	}
	for _, p := range liveBacklogProblems(t) {
		t.Error(p)
	}
}

// TestCeilingProblems pins the comparison itself on fixtures: at the
// ceiling passes quietly, one over fails naming the list, under fails telling
// the reader to lower the ceiling, and a list with no ceiling entry fails.
func TestCeilingProblems(t *testing.T) {
	t.Run("at ceiling passes", func(t *testing.T) {
		problems, notes := ceilingProblems(
			map[string]int{"handComposeBacklog.len": 8},
			map[string]int{"handComposeBacklog.len": 8})
		if len(problems) != 0 || len(notes) != 0 {
			t.Errorf("at ceiling: want no problems or notes, got %v / %v", problems, notes)
		}
	})
	t.Run("one over fails naming the list", func(t *testing.T) {
		problems, _ := ceilingProblems(
			map[string]int{"handComposeBacklog.len": 9},
			map[string]int{"handComposeBacklog.len": 8})
		if len(problems) != 1 {
			t.Fatalf("one over: want 1 problem, got %v", problems)
		}
		if got := problems[0]; !strings.Contains(got, "handComposeBacklog.len") {
			t.Errorf("problem must name the list, got %q", got)
		}
	})
	t.Run("smaller fails to lower the ceiling", func(t *testing.T) {
		problems, notes := ceilingProblems(
			map[string]int{"handComposeBacklog.len": 7},
			map[string]int{"handComposeBacklog.len": 8})
		if len(notes) != 0 {
			t.Errorf("smaller: want no notes, got %v", notes)
		}
		if len(problems) != 1 || !strings.Contains(problems[0], "lower the ceiling") {
			t.Errorf("smaller: want 1 problem to lower the ceiling, got %v", problems)
		}
	})
	t.Run("no ceiling entry fails", func(t *testing.T) {
		problems, _ := ceilingProblems(
			map[string]int{"exemption:new-rule": 1},
			map[string]int{})
		if len(problems) != 1 {
			t.Fatalf("new list without ceiling: want 1 problem, got %v", problems)
		}
		if got := problems[0]; !strings.Contains(got, "exemption:new-rule") {
			t.Errorf("problem must name the list, got %q", got)
		}
	})
}
