package pagecheck

// sweepBacklog is the shrink-only map of the page-check findings over every
// designed page, as file path relative to the garnish root (slash-separated)
// to rule name to count of findings for that rule in that file.
//
// The gate (TestEveryDesignedPageIsPageChecked in sweep_gate_test.go) fails
// if a file's count rises above its entry, if a finding appears that is not
// listed, or if an entry names a file that no longer exists; a fallen count
// is logged, never failed. Never add or raise an entry: a file leaves the
// map by fixing the page. Burn down: lower or delete the entry when the
// count falls.
//
// liveBacklog is the same map for the live sweep
// (TestRegisteredCardsPassLivePageChecks), which builds each registered card
// with its own constructor and judges the compiled widget with CheckWidget.
//
// Seeded from a full-tier run over the tracked tree at this commit (about
// 125 findings in 41 files; the three pages that did not parse headless then
// were listed in sweepUnparsed instead), burnt down since. The two Blocking button rules
// (single-primary, icon-button-tooltip) match TestButtonRulesGate's
// buttonRuleBacklog entry for entry; cards/refscreens/ (untracked scratch
// work the owner keeps beside cards/, never committed) is out of scope: the
// sweep walks cards/ recursively like any other directory, so such scratch
// pages are flagged when present, and are fixed or removed there, never
// listed here. Directories named testdata are skipped by the walk and never
// listed here either.
var sweepBacklog = map[string]map[string]int{}

// sweepUnparsed lists the designed pages that do not parse headless, with
// the reason each is excused. A parse failure in a file not listed here
// fails the gate; a listed file that parses again fails too ("remove it").
//
// Empty: pages/training, pages/models and pages/theme_page, the three seeded
// here, all parse headless now.
var sweepUnparsed = map[string]string{}

// liveBacklog is the shrink-only map for the live sweep: file to rule to
// count, same contract as sweepBacklog. Seeded from a full-tier run of
// TestRegisteredCardsPassLivePageChecks at this commit: each registered card
// built with its own constructor and judged with CheckWidget.
//
// Seeded on the day the sibling-lookup excuse was retired for built widgets
// (owner decision 2026-12-03) with the empty-container and unbound-view
// findings the stricter rule found; shrink-only since; a card leaves it by
// binding the slot with SetSource or declaring it hidden. The bind panels
// were added the same way on the day they joined the sweep.
var liveBacklog = map[string]map[string]int{
	"cards/bind_filter_panel.glimmer.go":      {"empty-container": 1},
	"cards/board_bind_panel.glimmer.go":       {"unbound-view": 1},
	"cards/buttongroup_bind_panel.glimmer.go": {"unbound-view": 1},
	"cards/training_adopting.glimmer.go":      {"empty-container": 1},
	"cards/training_spec.glimmer.go":          {"empty-container": 1},
	"cards/training_training.glimmer.go":      {"empty-container": 1},
}
