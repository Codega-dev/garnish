package pagecheck

// buttonRuleBacklog is the shrink-only map of the remaining Blocking button
// findings, as "rule file" -> count of findings for that rule in that file.
// Keys are the rule name plus the repo-relative file with forward slashes
// (e.g. "icon-button-tooltip pages/tickets.glimmer.go"), matching the sweepRel
// style the gate reports in. Only the two Blocking rules (single-primary,
// icon-button-tooltip) are tracked here; the four advisory rules never enter.
//
// The test (TestButtonRulesGate in buttonsweep_test.go) fails if a file's
// count rises or a finding appears that is not listed, and fails as stale if
// a count falls, a file has no finding, or the file no longer exists.
// Never add an entry: fix the button instead (set Tooltip, keep one Filled
// primary per region). Burn down: lower or delete the entry when the count
// falls.
//
// single-primary has no entries: the sibling sweep brought every page and
// card to one Filled primary per region.
var buttonRuleBacklog = map[string]int{}

// buttonBacklogKey joins a rule and a repo-relative file into the backlog key.
func buttonBacklogKey(rule, file string) string { return rule + " " + file }
