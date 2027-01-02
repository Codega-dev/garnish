package conformance

import "sort"

// Score maps a finding set to a reward in [0, 1] for the RL harness: start at a
// perfect 1.0 and subtract each finding's per-rule weight, floored at 0. The
// static + runtime checks thus serve both consumers from one Finding stream —
// CI gates on BlockingFindings; RL scores with a weight profile.
//
// A rule absent from weights costs nothing. That is deliberate now that
// DefaultRLWeights names every rule (TestRLWeightsCoverEveryRule enforces the
// bijection): a caller passing a narrow profile is scoring the rules it chose,
// not silently taxing the ones it forgot. The old weights["*"] fallback did the
// opposite — eight rules, including every advisory heuristic the package
// promises to keep out of the reward, inherited 0.10 by omission.
func Score(findings []Finding, weights map[string]float64) float64 {
	s := 1.0
	for _, f := range findings {
		s -= weights[f.Rule]
	}
	if s < 0 {
		return 0
	}
	return s
}

// AllRuleNames is every rule name the suite can stamp on a Finding: the
// registered static rules, the runtime rules (whose Checks live in
// conformance/runtime), the page-structure rules (conformance/pagecheck), and
// the scan pseudo-rule. Sorted, deduplicated.
//
// It exists because the three tiers are registered three different ways —
// registry, name constant, name constant — and nothing else could tell a
// reporter or a weight profile what the complete vocabulary is.
func AllRuleNames() []string {
	seen := map[string]bool{}
	var out []string
	add := func(names ...string) {
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	for _, r := range Rules() {
		add(r.Name)
	}
	add(RuntimeRuleNames()...)
	add(PageRuleNames()...)
	add(RuleScan)
	sort.Strings(out)
	return out
}

// DefaultRLWeights is the reward profile for fine-tuning a widget-generating
// policy. High-precision violations carry a penalty; the fuzzy/heuristic rules
// are weighted 0 — their false positives would punish correct code and
// mis-teach the model, so they stay CI-only advisories. The visual/behavioral
// match (not part of this package) remains the dominant reward term that keeps
// these guards honest against reward hacking.
//
// Every rule is named explicitly, including the ones weighted 0. A 0 here is a
// decision on the record — "this rule must not enter the reward" — where an
// omission was just an omission, and under the old "*" fallback an omission
// silently became a 0.10 penalty on precisely the heuristics documented as
// excluded. TestRLWeightsCoverEveryRule keeps the map and AllRuleNames in
// bijection, so a new rule cannot be scored by accident either way.
func DefaultRLWeights() map[string]float64 {
	m := map[string]float64{
		// Source that will not parse is worth nothing: the weight is a full
		// point, so any scan finding floors the score at 0 no matter what else
		// the run got right. This is the one rule that is not a subtraction so
		// much as a verdict.
		RuleScan: 1.0,

		// High-precision violations — penalize.
		ruleRawColor:           0.15,
		ruleStateLayer:         0.10,
		ruleHandDrawing:        0.15,
		ruleLeakyImport:        0.20,
		ruleNoReflect:          0.10,
		ruleChildrenDraw:       0.20,
		ruleMagicGeometry:      0.10,
		ruleCustomSpacing:      0.10,
		ruleRedundantChrome:    0.15,
		ruleSingleActiveSignal: 0.15,
		RulePurity:             0.20,
		RuleFieldFuzz:          0.25,
		// A widget that reports the height it is offered claims the whole
		// vertical stack before stretch weights are considered — a structural
		// Measure defect like the purity violation, Blocking like the other
		// runtime soundness rules.
		RuleClaimsHeight: 0.20,
		// A container that routes AddChild but not InsertChild/RemoveChild is a
		// structural fact the AST reads exactly — the check has no judgment in
		// it, and the bug it catches (children accepted into a list the widget
		// never draws) is silent at runtime.
		ruleChildHost: 0.15,
		// A half-implemented drop target compiles and is simply never routed
		// to — the AST reads the method set exactly, like child-host.
		ruleDndContract: 0.15,
		// The containment walk is geometric, not heuristic: a child escaping
		// its parent is wrong in a generated widget even when a hand-written
		// scroll viewport would be excused by exemption.
		RuleClipping: 0.15,

		// Fuzzy / heuristic — excluded from reward (false positives mis-teach).
		RuleCatalogDrift: 0.0,
		RuleMinSize:      0.0,
		ruleCompose:      0.0,
		ruleTabReinvent:  0.0,
		ruleVariantTable: 0.0,
		ruleGofmt:        0.0,
		// High precision on the pattern, but whether a hardcoded role is an
		// offense or a legit decoration is a judgment call — advisory, out of
		// reward like the other style-intent heuristics.
		ruleLiteralShapeRole: 0.0,
		// Wiring heuristics: "this looks hand-wired" and "this record scope
		// reaches nothing" are both readings of intent, and a correct page can
		// trip either. dual-wiring joins them — it only fires where both
		// owners are proven — but stays out of reward with the family.
		ruleHandWiring:      0.0,
		ruleDeadRecordScope: 0.0,
		ruleDualWiring:      0.0,
		ruleHandCompose:     0.0,
		// Content heuristics: an Icon button with no recorded glyph, and a
		// hand-painted tree cell, are both readings of intent — the glyph
		// may live in wire(), the painter may be legitimately custom — so
		// both stay advisory and out of the reward like the other heuristics.
		ruleIconButtonContent: 0.0,
		ruleComposedCell:      0.0,
		// A dead drop target is a cross-package flow reading (accepted MIME
		// vs produced payloads): precise enough to gate CI as advisory, but
		// heuristic enough to stay out of the reward.
		ruleDndDeadTarget: 0.0,
		// A suppression directive is metadata about the check, not the widget:
		// a malformed one (unknown rule, no reason) or one past its budget is
		// a housekeeping defect a person fixes, never something the reward
		// should teach a widget-writing policy about.
		ruleSuppressionReason: 0.0,
		ruleIgnoreBudget:      0.0,
		// doc-invariant is high-precision but trivially satisfiable — the check
		// is the presence of a literal "**invariant:**" substring, so rewarding
		// it teaches a policy to emit the token, not to state an invariant.
		// Blocking in CI, where a person reads what the line says; worth zero in
		// the reward, where nobody does.
		ruleDocInvariant: 0.0,
		// Page-structure composition heuristics (conformance/pagecheck) — also
		// advisory-only, so they stay out of the reward for the same reason.
		RuleChipContrast:     0.0,
		RuleRedundantNesting: 0.0,
		RuleRaggedWidth:      0.0,
		RuleWidgetOverlap:    0.0,
		RuleOffGridSpacing:   0.0,
		RuleTextTruncation:   0.0,
		RuleTextContrast:     0.0,
		RuleUnboundView:      0.0,
		RuleEmptyContainer:   0.0,
		RuleTouchingButtons:  0.0,
		// Button emphasis and icon-use rules (pagecheck/buttonrules.go): the two
		// exact Blocking rules carry the high-precision composition penalty
		// (0.15, like RuleClipping, ruleChildHost and ruleRedundantChrome);
		// the four advisory taste rules stay out of the reward like the other
		// page heuristics, until the owner weights them.
		RuleSinglePrimary:     0.15,
		RuleActionRun:         0.0,
		RuleIconFirstAction:   0.0,
		RuleIconNeedsLabel:    0.0,
		RuleIconButtonTooltip: 0.15,
		RuleButtonAreaBudget:  0.0,
		RulePreviewParity:     0.0,
		RuleUndeclaredRunning: 0.0,
		// Live icon and glyph checks (pagecheck/iconglyph.go): a widget that
		// names an icon the theme cannot resolve, or that paints a rune the
		// bundled UI font lacks, shows a placeholder box to the user — a
		// high-precision defect like the other Blocking composition
		// penalties (0.15), not a taste heuristic.
		RuleIconUnresolved: 0.15,
		RuleUndrawableText: 0.15,
		// Row alignment (pagecheck/rowalignment.go): a misaligned row is a
		// visible defect like the other Blocking composition rules, so it
		// carries the same high-precision penalty.
		RuleRowAlignment: 0.15,
	}
	// A rule that registers itself satisfies the weight bijection without a
	// score.go edit: seed every registered rule's RLWeight unless the literal
	// map above already names it (the literal wins when both exist).
	for _, r := range Rules() {
		if _, ok := m[r.Name]; !ok {
			m[r.Name] = r.RLWeight
		}
	}
	return m
}
