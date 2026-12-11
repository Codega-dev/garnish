package conformance

import (
	"slices"
	"testing"
)

// TestRegisteredRuleWeightComesFromTheRule checks that a rule which registers
// itself satisfies the weight bijection without a score.go edit: its RLWeight
// seeds DefaultRLWeights.
func TestRegisteredRuleWeightComesFromTheRule(t *testing.T) {
	saved := append([]Rule(nil), rules()...)
	t.Cleanup(func() { registry = saved })

	name := "test-throwaway-registered-weight"
	register(Rule{
		Name:     name,
		Severity: Advisory,
		RLWeight: 0.25,
		Check:    func(cfg Config) []Finding { return nil },
	})

	if got := DefaultRLWeights()[name]; got != 0.25 {
		t.Errorf("DefaultRLWeights()[%q] = %v, want 0.25", name, got)
	}

	weights := DefaultRLWeights()
	for _, n := range AllRuleNames() {
		if _, ok := weights[n]; !ok {
			t.Errorf("rule %q has no weight", n)
		}
	}
}

// TestLiteralWeightWinsOverRegistryWeight checks that when a rule is both in
// the literal map and registered with a different RLWeight, the literal value
// wins.
func TestLiteralWeightWinsOverRegistryWeight(t *testing.T) {
	saved := append([]Rule(nil), rules()...)
	t.Cleanup(func() { registry = saved })

	register(Rule{
		Name:     ruleRawColor,
		Severity: Blocking,
		RLWeight: 0.99,
		Check:    func(cfg Config) []Finding { return nil },
	})

	if got := DefaultRLWeights()[ruleRawColor]; got != 0.15 {
		t.Errorf("DefaultRLWeights()[%q] = %v, want literal 0.15", ruleRawColor, got)
	}
}

// TestPreviewParityNameIsDeclared checks that the preview-parity page rule
// name is declared in the page vocabulary and the full rule vocabulary.
func TestPreviewParityNameIsDeclared(t *testing.T) {
	if !slices.Contains(PageRuleNames(), RulePreviewParity) {
		t.Errorf("RulePreviewParity %q not in PageRuleNames() = %v", RulePreviewParity, PageRuleNames())
	}
	if !slices.Contains(AllRuleNames(), RulePreviewParity) {
		t.Errorf("RulePreviewParity %q not in AllRuleNames()", RulePreviewParity)
	}
}
