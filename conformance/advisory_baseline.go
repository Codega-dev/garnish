package conformance

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Advisory findings are allowed to exist but not allowed to grow. Blocking
// findings fail TestConformance; advisory findings used to be only logged,
// so nothing stopped a new gofmt, literal-shape-role or catalog-drift
// finding from landing silently. This file pins the population the suite
// measured on the day the ratchet landed: TestAdvisoryFindingsNeverRise
// (conformance/advisory_ratchet_test.go) fails when any advisory
// (rule, file) group counts more than its entry here.
//
// Never add an entry or raise a count. When a group rises, either fix the
// finding, or, if the rule is wrong, change the rule. Lowering or removing
// an entry is the normal direction: burn the finding down, then lower the
// entry to the new count (or delete it at zero).
//
// Seeding: advisoryBaseline is transcribed from a real gate run of
// TestAdvisoryFindingsNeverRise (runAllConcurrently(DefaultConfig(...))
// with the glimmer sibling checked out next to garnish), grouping every
// Advisory finding except the rules in advisoryOwnCeiling: 122 (rule,
// file) groups, about 151 findings. Garnish keys are normalised to
// garnish/* (see advisoryKey) so the seed holds in every checkout,
// whatever the worktree directory is named.
//
// cards/refscreens/ (untracked scratch work present only in the owner's
// checkout; executors never see it) is out of scope: never listed here,
// and findings under it are not counted by the collector below.

// advisoryOwnCeiling names the advisory rules that carry their own ceiling
// and are therefore excluded from advisoryBaseline. hand-compose counts
// against handComposeUnconverted, hand-wiring against handWiringBacklog,
// raw-type against rawTypeBacklog, wire-config against wireConfigBacklog,
// named-spacing against namedSpacingBacklog,
// and go-built-cells against its own backlog. Rules from other plans of
// this program may not exist yet when this file compiles; naming them here
// is harmless, because the collector only skips what a finding names.
var advisoryOwnCeiling = map[string]bool{
	"hand-compose":   true,
	"hand-wiring":    true,
	"raw-type":       true,
	"go-built-cells": true,
	"wire-config":    true,
	"named-spacing":  true,
}

// advisoryBaseline is the seeded ratchet: rule name to file key to advisory
// finding count. See the package header for the seeding run and the
// never-add-or-raise discipline.
//
// Complete seed (fix-up run 2 of 2): the 94 groups from the first fix-up
// (tail of the gate transcript) plus the 28 head groups from the next gate
// log, with garnish-plan-task-* keys normalised to garnish/* (see
// advisoryKey) and the catalog-drift date_time_picker count corrected
// 2 -> 6. 122 groups, about 151 findings: the full Advisory population
// minus the own-ceiling rules.
var advisoryBaseline = map[string]map[string]int{
	"catalog-drift": {
		"glimmer/charts/timerange.go":        2,
		"glimmer/dock/floating.go":           1,
		"glimmer/dock/group.go":              1,
		"glimmer/dock/panel.go":              1,
		"glimmer/editors/flavor_regex.go":    1,
		"glimmer/editors/flavor_registry.go": 2,
		"glimmer/editors/node.go":            1,
		"glimmer/editors/node_blocks.go":     1,
		"glimmer/inputs/accordion.go":        1,
		"glimmer/inputs/badgelayer.go":       1,
		"glimmer/inputs/colorpicker.go":      2,
		"glimmer/inputs/draghandle.go":       1,
		"glimmer/inputs/filter_bar.go":       1,
		"glimmer/inputs/popover.go":          1,
		"glimmer/inputs/segmented_row.go":    1,
		"glimmer/inputs/swatchpicker.go":     1,
		"glimmer/uml/editable_label.go":      1,
	},
	"clipping": {
		"garnish/cards/font_card.go":            1,
		"garnish/cards/ticket_chat_panel.go":    1,
		"garnish/pages/designs.go":              1,
		"garnish/pages/plugins.go":              1,
		"garnish/pages/templates.go":            1,
		"glimmer/datetime/duration.go":          2,
		"glimmer/inputs/chipinput.go":           1,
		"glimmer/inputs/color_wheel_chooser.go": 1,
		"glimmer/inputs/discussion.go":          1,
		"glimmer/inputs/gradienteditor.go":      1,
		"glimmer/inputs/notice.go":              1,
		"glimmer/inputs/notificationlist.go":    1,
		"glimmer/inputs/ruleeditor.go":          1,
		"glimmer/uml/diagram.go":                1,
	},
	"dual-wiring": {},
	"gofmt": {
		"glimmer/inputs/label.go": 1,
	},
	"icon-button-content": {
		"glimmer/files/open_file_dialog.glimmer.go": 4,
	},
	"literal-shape-role": {
		"garnish/widgets/colorramp.go":        1,
		"glimmer/datetime/calendar.go":        1,
		"glimmer/datetime/picker_shell.go":    1,
		"glimmer/datetime/segmented_field.go": 1,
		"glimmer/editors/toolbar.go":          1,
		"glimmer/inputs/avatar.go":            2,
		"glimmer/inputs/button.go":            1,
		"glimmer/inputs/buttongroup_draw.go":  3,
		"glimmer/inputs/stepper.go":           1,
		"glimmer/inputs/tabview_draw.go":      1,
		"glimmer/inputs/tree_dnd.go":          1,
	},
	"min-size-floor": {
		"garnish/cards/font_card.go":                      1,
		"garnish/cards/glimmer_view.go":                   1,
		"garnish/cards/ticket_chat_panel.go":              1,
		"garnish/cards/workflow_state_card.go":            1,
		"garnish/pages/designs.go":                        1,
		"garnish/pages/plugins.go":                        1,
		"garnish/pages/templates.go":                      1,
		"glimmer/datetime/analog_clock.go":                1,
		"glimmer/datetime/calendar.go":                    1,
		"glimmer/datetime/date_field.go":                  1,
		"glimmer/datetime/date_picker.go":                 1,
		"glimmer/datetime/date_time_field.go":             1,
		"glimmer/datetime/date_time_picker.go":            1,
		"glimmer/datetime/digital_clock.go":               1,
		"glimmer/datetime/multi_section_digital_clock.go": 1,
		"glimmer/datetime/range_pickers.go":               1,
		"glimmer/datetime/time_field.go":                  1,
		"glimmer/datetime/time_picker.go":                 1,
		"glimmer/editors/editor.go":                       1,
		"glimmer/editors/golang/flavor_go_native.go":      1,
		"glimmer/files/file_explorer.go":                  1,
		"glimmer/graphs/graph_model.go":                   1,
		"glimmer/inputs/accordion.go":                     1,
		"glimmer/inputs/badge.go":                         1,
		"glimmer/inputs/buttongroup.go":                   1,
		"glimmer/inputs/checkbox.go":                      1,
		"glimmer/inputs/chipinput.go":                     1,
		"glimmer/inputs/colorfield.go":                    1,
		"glimmer/inputs/combobox.go":                      1,
		"glimmer/inputs/commandpalette.go":                1,
		"glimmer/inputs/discussion.go":                    1,
		"glimmer/inputs/drawoverlay.go":                   1,
		"glimmer/inputs/fontpicker.go":                    1,
		"glimmer/inputs/gradienteditor.go":                1,
		"glimmer/inputs/icondropdown.go":                  1,
		"glimmer/inputs/kanban.go":                        1,
		"glimmer/inputs/label.go":                         1,
		"glimmer/inputs/link.go":                          1,
		"glimmer/inputs/menu.go":                          1,
		"glimmer/inputs/menubar.go":                       1,
		"glimmer/inputs/notice.go":                        1,
		"glimmer/inputs/radiobutton.go":                   1,
		"glimmer/inputs/ruleeditor.go":                    1,
		"glimmer/inputs/selectablelist.go":                1,
		"glimmer/inputs/stepper.go":                       1,
		"glimmer/inputs/tabview.go":                       1,
		"glimmer/inputs/textinput.go":                     1,
		"glimmer/inputs/timeline.go":                      1,
		"glimmer/inputs/toolbar.go":                       1,
		"glimmer/uml/diagram.go":                          1,
	},
	"variant-style-field": {
		"garnish/cards/review_panel.go": 1,
		"glimmer/inputs/accordion.go":   1,
		"glimmer/uml/editable_label.go": 1,
	},
}

// advisoryKey maps a finding to its baseline key: the finding's file
// relative to the directory that holds both repos (slash form, e.g.
// garnish/pages/designs.go, glimmer/dock/floating.go). A finding whose File
// is not an absolute path (e.g. a runtime "catalog:<Name>" location) is
// used verbatim. The garnish checkout's directory name varies by
// environment (owner checkout "garnish", executor worktrees
// "garnish-plan-task-*"): the first path component is normalised to
// "garnish" so the same baseline holds everywhere. glimmer checkouts are
// always named "glimmer", so they need no normalisation.
func advisoryKey(f Finding, parentDir string) string {
	if !filepath.IsAbs(f.File) {
		return f.File
	}
	rel, err := filepath.Rel(parentDir, f.File)
	if err != nil {
		return f.File
	}
	slash := filepath.ToSlash(rel)
	if i := strings.Index(slash, "/"); i >= 0 {
		if first := slash[:i]; first == "garnish" || strings.HasPrefix(first, "garnish-") || strings.HasPrefix(first, "garnish_") {
			slash = "garnish" + slash[i:]
		}
	}
	return slash
}

// isRefscreen reports whether a baseline key or finding path is under the
// out-of-scope cards/refscreens/ scratch tree.
func isRefscreen(key string) bool {
	return strings.Contains(filepath.ToSlash(key), "cards/refscreens/")
}

// isPathKey reports whether a baseline key names a repository file (as
// opposed to a verbatim non-path location such as "catalog:<Name>" or the
// "*" whole-rule key). Only path keys get the gone-file check.
func isPathKey(key string) bool {
	return strings.Contains(key, "/")
}

// groupAdvisory buckets the advisory findings of a collection by rule and
// advisoryKey, skipping the rules that carry their own ceiling and the
// out-of-scope refscreens tree. It is the single collector behind both the
// ratchet test and its fixture tests, so the test polices exactly what the
// fixtures pin.
func groupAdvisory(findings []Finding, parentDir string) map[string]map[string][]Finding {
	grouped := map[string]map[string][]Finding{}
	for _, f := range findings {
		if f.Severity != Advisory {
			continue
		}
		if advisoryOwnCeiling[f.Rule] {
			continue
		}
		key := advisoryKey(f, parentDir)
		if isRefscreen(key) {
			continue
		}
		byKey, ok := grouped[f.Rule]
		if !ok {
			byKey = map[string][]Finding{}
			grouped[f.Rule] = byKey
		}
		byKey[key] = append(byKey[key], f)
	}
	return grouped
}

// collectAdvisory counts groupAdvisory's buckets: rule name to file key to
// advisory finding count. Pure over its inputs, so the ratchet test and
// the fixture tests measure the same grouping.
func collectAdvisory(findings []Finding, parentDir string) map[string]map[string]int {
	found := map[string]map[string]int{}
	for rule, byKey := range groupAdvisory(findings, parentDir) {
		counts := map[string]int{}
		for key, fs := range byKey {
			counts[key] = len(fs)
		}
		found[rule] = counts
	}
	return found
}

// compareAdvisory diffs a collected advisory population against the
// baseline. A group counted above its entry (a missing entry counts as
// zero) is a problem naming the rule and the key; a group counted below
// its entry is a note to lower the entry. A baseline entry naming a rule
// no rule declares is a problem: a renamed or deleted rule must not leave
// its baseline behind looking meaningful. Output is sorted by rule then
// key, so runs are deterministic.
func compareAdvisory(found, baseline map[string]map[string]int) (problems, notes []string) {
	known := map[string]bool{}
	for _, n := range AllRuleNames() {
		known[n] = true
	}
	for _, rule := range unionSorted(found, baseline) {
		want, listed := baseline[rule]
		if listed && !known[rule] {
			problems = append(problems, fmt.Sprintf(
				"baseline entry for rule %q, which no rule declares — remove the entry "+
					"(a rule renamed or deleted leaves its baseline behind, excusing nothing)", rule))
			continue
		}
		got := found[rule]
		for _, key := range unionSorted(got, want) {
			have, wantN := got[key], want[key]
			switch {
			case have > wantN:
				problems = append(problems, fmt.Sprintf(
					"advisory findings rose for rule %q file %q: baseline %d, found %d — "+
						"fix the finding, or change the rule (never raise the baseline)", rule, key, wantN, have))
			case have < wantN:
				notes = append(notes, fmt.Sprintf(
					"%s %s: advisory findings fell %d -> %d — lower the entry", rule, key, wantN, have))
			}
		}
	}
	return problems, notes
}

// unionSorted returns the sorted union of two string-keyed maps' keys, so
// comparisons over collected and seeded populations visit every group in a
// deterministic order. Either map may be nil.
func unionSorted[V any](a, b map[string]V) []string {
	seen := map[string]bool{}
	var out []string
	for k := range a {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for k := range b {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// CheckAdvisoryBaseline is the ratchet's entry point for the external
// conformance test (which owns the collection): it groups the collection's
// advisory findings, diffs them against advisoryBaseline, checks that every
// baseline entry still names a declared rule and a file that exists, and
// expands each risen group into its excess findings. problems fails the
// test; notes are logged. All output is sorted, so repeated runs agree.
func CheckAdvisoryBaseline(findings []Finding, garnishRoot string) (problems, notes []string) {
	parentDir := filepath.Dir(garnishRoot)
	grouped := groupAdvisory(findings, parentDir)
	found := map[string]map[string]int{}
	for rule, byKey := range grouped {
		counts := map[string]int{}
		for key, fs := range byKey {
			counts[key] = len(fs)
		}
		found[rule] = counts
	}
	problems, notes = compareAdvisory(found, advisoryBaseline)

	known := map[string]bool{}
	for _, n := range AllRuleNames() {
		known[n] = true
	}
	for _, rule := range sortedKeys(advisoryBaseline) {
		if !known[rule] {
			continue // already a problem from compareAdvisory; no double report.
		}
		for _, key := range sortedKeys(advisoryBaseline[rule]) {
			if isRefscreen(key) {
				problems = append(problems, fmt.Sprintf(
					"baseline lists rule %q file %q under cards/refscreens/, which is out of scope — remove the entry", rule, key))
				continue
			}
			if !isPathKey(key) {
				continue // verbatim non-path location ("catalog:<Name>", "*"): nothing to stat.
			}
			// Baseline keys normalise the garnish checkout directory to
			// "garnish" (see advisoryKey), so a garnish key is resolved
			// under the live garnishRoot rather than parentDir, which
			// would only exist when the checkout itself is named garnish.
			// glimmer keys keep the parentDir form: that sibling is always
			// named glimmer.
			checkPath := filepath.Join(parentDir, filepath.FromSlash(key))
			if strings.HasPrefix(key, "garnish/") {
				checkPath = filepath.Join(garnishRoot, filepath.FromSlash(strings.TrimPrefix(key, "garnish/")))
			}
			if _, err := os.Stat(checkPath); err != nil {
				problems = append(problems, fmt.Sprintf(
					"baseline entry for rule %q file %q is gone — remove the entry", rule, key))
			}
		}
	}

	// Expand each risen group into its excess findings: the findings past
	// the baseline count, sorted by line, printed as key:line rule message.
	// With an empty (unseeding) baseline every finding is excess, which is
	// exactly the transcription material the seeding run needs.
	for _, rule := range sortedKeys(found) {
		wantByKey := advisoryBaseline[rule]
		for _, key := range sortedKeys(found[rule]) {
			have := found[rule][key]
			want := wantByKey[key]
			if have <= want {
				continue
			}
			fs := append([]Finding(nil), grouped[rule][key]...)
			sort.Slice(fs, func(i, j int) bool {
				if fs[i].File != fs[j].File {
					return fs[i].File < fs[j].File
				}
				if fs[i].Line != fs[j].Line {
					return fs[i].Line < fs[j].Line
				}
				return fs[i].Message < fs[j].Message
			})
			for _, f := range fs[want:] {
				problems = append(problems, fmt.Sprintf("%s:%d %s %s", key, f.Line, f.Rule, f.Message))
			}
		}
	}
	sort.Strings(problems)
	return problems, notes
}

// sortedKeys returns a map's keys in sorted order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
