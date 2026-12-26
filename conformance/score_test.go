package conformance

import "testing"

func TestScore_weightsAndExclusions(t *testing.T) {
	t.Parallel()
	w := DefaultRLWeights()

	if s := Score(nil, w); s != 1.0 {
		t.Errorf("clean output scores 1.0, got %v", s)
	}
	// A high-precision violation costs its weight.
	one := []Finding{{Rule: ruleRawColor}}
	if s := Score(one, w); s != 1.0-w[ruleRawColor] {
		t.Errorf("raw-color penalty: want %v, got %v", 1.0-w[ruleRawColor], s)
	}
	// A fuzzy/advisory rule is weighted 0 — does not punish the policy.
	adv := []Finding{{Rule: RuleMinSize}, {Rule: ruleGofmt}, {Rule: ruleVariantTable}}
	if s := Score(adv, w); s != 1.0 {
		t.Errorf("advisory rules must not affect reward, got %v", s)
	}
	// Every heuristic the package documents as excluded really is excluded.
	// These used to inherit weights["*"] = 0.10 by being absent from the map,
	// which taxed a policy for tripping a check that admits false positives.
	for _, rule := range []string{
		ruleHandWiring, ruleDeadRecordScope, RuleWidgetOverlap, RuleOffGridSpacing,
		RuleTextTruncation, RuleTextContrast, RuleUnboundView, ruleDocInvariant,
	} {
		if s := Score([]Finding{{Rule: rule}}, w); s != 1.0 {
			t.Errorf("%s is documented as advisory-only but costs %v", rule, 1.0-s)
		}
	}
}

// A file the suite could not read or parse denies every rule its evidence, so
// the run is worth nothing rather than nearly everything — the score floors at
// 0 whatever else the candidate got right.
func TestScore_unparseableSourceIsAHardZero(t *testing.T) {
	t.Parallel()
	w := DefaultRLWeights()
	if s := Score([]Finding{{Rule: RuleScan}}, w); s != 0 {
		t.Errorf("a scan failure must score 0, got %v", s)
	}
}

// An unknown rule costs nothing now that the default profile names every rule:
// a caller scoring with a narrow profile is scoring what it chose, and the old
// wildcard would tax it for the rules it did not.
func TestScore_unknownRuleIsFree(t *testing.T) {
	t.Parallel()
	if s := Score([]Finding{{Rule: "a-rule-from-the-future"}}, DefaultRLWeights()); s != 1.0 {
		t.Errorf("an unweighted rule must not be charged, got %v", s)
	}
}
