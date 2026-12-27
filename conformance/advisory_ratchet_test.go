package conformance_test

import (
	"testing"

	"example.com/garnish/conformance"
)

// TestAdvisoryFindingsNeverRise is the ratchet on advisory conformance
// findings: advisory findings are allowed to exist but not allowed to grow.
// It runs the same collection as TestConformance and fails for every
// advisory (rule, file) group whose count exceeds its
// advisoryBaseline entry (a missing entry counts as zero), except the
// rules that carry their own ceiling (advisoryOwnCeiling: hand-wiring,
// raw-type, wire-config, named-spacing, go-built-cells). A group counted
// below its entry is logged so the entry gets lowered; a baseline entry
// naming a rule that does not exist, or a file that is gone, fails.
//
// It shares TestConformance's collection through the sync.Once-guarded
// realTreeCollection helper in conformance_ci_test.go: the collection runs
// once per process and both tests read the same findings slice, so the
// ratchet no longer repeats TestConformance's work. Like TestConformance
// it skips nothing under -short.
//
// Determinism: the comparison is order-independent (groups are counted,
// output is sorted), but confirm with -count=3 in an environment with the
// glimmer sibling present. If a rule's findings vary between runs (a
// runtime rule), key that rule by rule name alone (key "*" in
// advisory_baseline.go) and say so in a comment.
func TestAdvisoryFindingsNeverRise(t *testing.T) {
	t.Parallel()
	// Reads the real trees and writes nothing; no theme, env or cwd.
	garnishRoot, findings := realTreeCollection(t)

	problems, notes := conformance.CheckAdvisoryBaseline(findings, garnishRoot)
	for _, n := range notes {
		t.Logf("%s", n)
	}
	for _, p := range problems {
		t.Error(p)
	}
}
