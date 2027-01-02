package conformance

// Page-structure rule names. These checks run in conformance/pagecheck, which
// materializes a whole .glimmer.go document and walks the composed, preview-
// populated widget tree — so they catch cross-widget composition smells that a
// single-widget check can't see (a pill that repeats its neighbour's tone, a
// panel that redundantly wraps another, a row of columns nobody sized). The
// names live in the base package (like the runtime rule names) so score.go can
// weight them and CI can report them alongside the static + runtime rules.
//
// All three are Advisory heuristics: they encode composition taste, not a hard
// invariant, so they inform a developer or the RL scorer without failing CI.
const (
	RuleChipContrast     = "chip-contrast"     // a filled pill paints a surface tone, or a container mimics a chip
	RuleRedundantNesting = "redundant-nesting" // a container nests a single same-fill container
	RuleRaggedWidth      = "ragged-width"      // sibling panels in a horizontal row set no width directive

	// The rules below read the laid-out tree (real Bounds + resolved styles), so
	// they catch defects that only appear after Measure+Layout — the geometry and
	// contrast smells a structure-only walk can't see. Also Advisory heuristics.
	RuleWidgetOverlap   = "widget-overlap"   // siblings in a linear layout intersect after layout
	RuleOffGridSpacing  = "off-grid-spacing" // a gap between siblings isn't a grid-unit multiple
	RuleTextTruncation  = "text-truncation"  // a single-line label is narrower than its text (clips)
	RuleTextContrast    = "text-contrast"    // text vs its background is below the WCAG AA ratio
	RuleUnboundView     = "unbound-view"     // a collection widget has no data source and no content
	RuleEmptyContainer  = "empty-container"  // a container renders with no visible children and no empty-state message
	RuleTouchingButtons = "touching-buttons" // sibling buttons in a linear layout abut instead of sharing a ButtonGroup

	// Button emphasis and icon use (conformance/pagecheck/buttonrules.go,
	// docs/kb/conformance/buttons.md). Advisory: the owner's composition
	// preference for which buttons fill, which become icons, and how many
	// share a row.
	RuleSinglePrimary     = "single-primary"      // more than one Filled button among ungrouped siblings
	RuleActionRun         = "action-run"          // three or more labelled, contained buttons in a row
	RuleIconFirstAction   = "icon-first-action"   // a labelled button whose verb has a recognised glyph in its context
	RuleIconNeedsLabel    = "icon-needs-label"    // an icon-only button whose glyph is not universally known
	RuleIconButtonTooltip = "icon-button-tooltip" // an icon-only button sets no Tooltip
	RuleButtonAreaBudget  = "button-area-budget"  // Filled buttons cover too much of the page

	RulePreviewParity     = "preview-parity"     // a widget of the compiled page and the same id in the designer's materialized preview disagree on visibility, text or type; run by `pagecheck.CheckPreviewParity`, Advisory
	RuleUndeclaredRunning = "undeclared-running" // a widget in the constructor-built tree is missing from the file: a running-only id, extra children, or a Go cell builder (Tree.CellFor / SetCellFor) the preview does not have; run by `pagecheck.CheckUndeclaredRunning`, Advisory

	// Live icon and glyph checks (conformance/pagecheck/iconglyph.go,
	// docs/kb/conformance/live-icons-and-glyphs.md). Both are Blocking: each
	// is a defect a user sees, not a composition taste.
	RuleIconUnresolved = "icon-unresolved" // a widget on the built page names an icon the active theme cannot resolve, so it shows the missing-icon glyph
	RuleUndrawableText = "undrawable-text" // a widget's visible text holds a rune the bundled UI font cannot draw

	// Row alignment (conformance/pagecheck/rowalignment.go): two single
	// items in a horizontal row whose alignment-box centres differ by more
	// than glimmer's layoutcheck tolerance. Blocking when the sweep is
	// clean: a misaligned row is a visible defect, not composition taste.
	RuleRowAlignment = "row-alignment" // single items in a horizontal row are not vertically aligned

)

// PageRuleNames is the page-structure vocabulary, for the same reason
// RuntimeRuleNames exists: the checks live in conformance/pagecheck, which the
// Ebiten-free consumers never link, but the weight map and the rule-name
// bijection test still have to see every name. RuleClipping is not here — it is
// a runtime rule name that pagecheck reuses for the same defect on a whole
// page, and it must be counted once.
func PageRuleNames() []string {
	return []string{
		RuleChipContrast, RuleRedundantNesting, RuleRaggedWidth,
		RuleWidgetOverlap, RuleOffGridSpacing, RuleTextTruncation,
		RuleTextContrast, RuleUnboundView, RuleEmptyContainer,
		RuleTouchingButtons,
		RuleSinglePrimary, RuleActionRun, RuleIconFirstAction,
		RuleIconNeedsLabel, RuleIconButtonTooltip, RuleButtonAreaBudget,
		RulePreviewParity, RuleUndeclaredRunning,
		RuleIconUnresolved, RuleUndrawableText, RuleRowAlignment,
	}
}
