package conformance_test

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"example.com/garnish/conformance"
	"example.com/garnish/conformance/runtime"

	// Populate the glimmer catalog so the Name-keyed exemptions can be checked
	// against the widgets that actually exist.
	_ "example.com/garnish/app/catalog"
)

// TestExemptionsAreNotStale checks the shrink-only exemption lists in BOTH
// directions, which is what makes "shrink-only" mean anything. A list that is
// only ever checked forwards — "does this entry suppress a finding?" is never
// asked — rots quietly: someone fixes the file, the entry stays, and it goes on
// excusing that file forever. The next regression there lands silently.
//
// This is glimmer's knownBroken discipline (glimmer/tests/scene_sweep_test.go,
// where an entry that starts passing fails the test) applied to
// conformance.DefaultConfig's exemption maps.
//
// It runs each rule once per entry it excuses, so it is not cheap; it skips
// under -short with the rest of the slow gates.
func TestExemptionsAreNotStale(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("TestExemptionsAreNotStale sweeps the real exemption table and is full-tier only; " +
			"under -short TestStaleExemptions_* keep the stale-detection promise on fixtures")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	glimmerSrc := os.Getenv("GLIMMER_SRC")
	if glimmerSrc == "" {
		glimmerSrc = filepath.Join(garnishRoot, "..", "glimmer")
	}
	cfg := conformance.DefaultConfig(glimmerSrc, garnishRoot)

	// An exemption for a rule that does not exist excuses nothing and reads as
	// though it does — the same failure as a stale entry, one level up.
	known := map[string]bool{}
	for _, r := range conformance.AllRuleNames() {
		known[r] = true
	}
	var unknown []string
	for rule := range cfg.Exemptions {
		if !known[rule] {
			unknown = append(unknown, rule)
		}
	}
	sort.Strings(unknown)
	for _, rule := range unknown {
		t.Errorf("exemptions are keyed by rule %q, which no rule declares — remove the whole entry", rule)
	}

	for _, msg := range conformance.StaleExemptions(cfg) {
		t.Error(msg)
	}
	for _, msg := range runtime.StaleExemptions(cfg) {
		t.Error(msg)
	}
}
