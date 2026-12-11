package conformance_test

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/conformance"
)

// TestAdvisoryFindingsNeverRise is the ratchet on advisory conformance
// findings: advisory findings are allowed to exist but not allowed to grow.
// It runs the same collection as TestConformance and fails for every
// advisory (rule, file) group whose count exceeds its
// advisoryBaseline entry (a missing entry counts as zero), except the
// rules that carry their own ceiling (advisoryOwnCeiling: hand-compose,
// hand-wiring, raw-type, go-built-cells, wire-config). A group counted
// below its entry is logged so the entry gets lowered; a baseline entry
// naming a rule that does not exist, or a file that is gone, fails.
//
// It repeats TestConformance's collection work rather than sharing it: the
// shared result would live in conformance_ci_test.go, which this plan may
// not modify, so the extra run (about TestConformance's cost again) is
// accepted. Like TestConformance it skips nothing under -short.
//
// Determinism: the comparison is order-independent (groups are counted,
// output is sorted), but confirm with -count=3 in an environment with the
// glimmer sibling present. If a rule's findings vary between runs (a
// runtime rule), key that rule by rule name alone (key "*" in
// advisory_baseline.go) and say so in a comment.
func TestAdvisoryFindingsNeverRise(t *testing.T) {
	// Reads the real trees and writes nothing; no theme, env or cwd.
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	glimmerSrc := os.Getenv("GLIMMER_SRC")
	if glimmerSrc == "" {
		glimmerSrc = filepath.Join(garnishRoot, "..", "glimmer")
	}

	cfg := conformance.DefaultConfig(glimmerSrc, garnishRoot)
	findings := runAllConcurrently(cfg)

	problems, notes := conformance.CheckAdvisoryBaseline(findings, garnishRoot)
	for _, n := range notes {
		t.Logf("%s", n)
	}
	for _, p := range problems {
		t.Error(p)
	}
}
