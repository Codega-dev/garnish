package pagecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"example.com/garnish/conformance"
)

// buttonSweepRules are the six button emphasis and icon-use rules
// (buttonrules.go) the sweep reports on, in report order.
var buttonSweepRules = []string{
	conformance.RuleSinglePrimary,
	conformance.RuleActionRun,
	conformance.RuleIconFirstAction,
	conformance.RuleIconNeedsLabel,
	conformance.RuleIconButtonTooltip,
	conformance.RuleButtonAreaBudget,
}

// TestButtonRulesOverPages is the report the button sweep plans read: it runs
// CheckGlimmerFile over garnish's pages/*.glimmer.go and cards/*.glimmer.go at
// the default page size and logs, for the six button rules only, one line per
// finding, then a count table per rule and per file, in stable sorted order.
// The first line is "button-rules: scanned N files". It asserts no count and
// fails only when it scanned no file. It is skipped under -short: the sweep
// materializes and lays out every page and card, which took about 52 seconds
// when it was written (2026-11-23), past the 20-second budget for -short.
//
//	go test ./conformance/pagecheck -run TestButtonRulesOverPages -v
func TestButtonRulesOverPages(t *testing.T) {
	if testing.Short() {
		t.Skip("button-rules sweep takes about a minute; run without -short")
	}
	files := designedPageFiles(t)
	sort.Strings(files)

	want := map[string]bool{}
	for _, r := range buttonSweepRules {
		want[r] = true
	}

	start := time.Now()
	type hit struct{ file, rule, msg string }
	var hits []hit
	var skipped []string
	scanned := 0
	for _, f := range files {
		res, err := CheckGlimmerFile(f, DefaultPageW, DefaultPageH)
		if err != nil {
			skipped = append(skipped, fmt.Sprintf("%s: %v", sweepRel(f), err))
			continue
		}
		scanned++
		for _, fd := range res {
			if want[fd.Rule] {
				hits = append(hits, hit{sweepRel(f), fd.Rule, fd.Message})
			}
		}
	}
	if scanned == 0 {
		t.Fatalf("button-rules: scanned 0 files (%d candidates)", len(files))
	}
	t.Logf("button-rules: scanned %d files", scanned)
	for _, s := range skipped {
		t.Logf("skipped %s", s)
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].file != hits[j].file {
			return hits[i].file < hits[j].file
		}
		if hits[i].rule != hits[j].rule {
			return hits[i].rule < hits[j].rule
		}
		return hits[i].msg < hits[j].msg
	})
	for _, h := range hits {
		t.Logf("%s [%s] %s", h.file, h.rule, h.msg)
	}

	perRule := map[string]int{}
	perFile := map[string]map[string]int{}
	for _, h := range hits {
		perRule[h.rule]++
		if perFile[h.file] == nil {
			perFile[h.file] = map[string]int{}
		}
		perFile[h.file][h.rule]++
	}

	var b strings.Builder
	fmt.Fprintf(&b, "per rule:\n")
	total := 0
	for _, r := range buttonSweepRules {
		fmt.Fprintf(&b, "  %-20s %4d\n", r, perRule[r])
		total += perRule[r]
	}
	fmt.Fprintf(&b, "  %-20s %4d\n", "total", total)

	fileNames := make([]string, 0, len(perFile))
	for f := range perFile {
		fileNames = append(fileNames, f)
	}
	sort.Strings(fileNames)
	fmt.Fprintf(&b, "per file (%s):\n", strings.Join(buttonSweepRules, " | "))
	for _, f := range fileNames {
		cols := make([]string, len(buttonSweepRules))
		for i, r := range buttonSweepRules {
			cols[i] = fmt.Sprint(perFile[f][r])
		}
		fmt.Fprintf(&b, "  %-48s %s\n", f, strings.Join(cols, " | "))
	}
	t.Logf("%s", b.String())
	t.Logf("button-rules: sweep took %s", time.Since(start).Round(time.Millisecond))
}

// sweepRel trims the ../../ prefix so the report names files from the garnish root.
func sweepRel(path string) string {
	return filepath.ToSlash(strings.TrimPrefix(filepath.ToSlash(path), "../../"))
}

// buttonGateRules are the two Blocking button rules the gate holds the line
// on. The other four stay advisory and never enter the backlog.
var buttonGateRules = map[string]bool{
	conformance.RuleSinglePrimary:     true,
	conformance.RuleIconButtonTooltip: true,
}

// diffButtonBacklog compares actual finding counts (keyed by
// buttonBacklogKey) against the shrink-only backlog. It returns the keys that
// fail as over-count/unlisted and the keys that fail as stale, each sorted.
// A count above its entry, or a finding with no entry, is over; an entry
// whose count is now lower, or whose key has no finding, is stale (a missing
// file is stale too: it simply has no finding). The caller maps keys back to
// messages and file existence for the human-readable report.
func diffButtonBacklog(actual, backlog map[string]int) (over, stale []string) {
	for key, n := range actual {
		want, ok := backlog[key]
		if !ok {
			over = append(over, key)
			continue
		}
		if n > want {
			over = append(over, key)
		} else if n < want {
			stale = append(stale, key)
		}
	}
	for key := range backlog {
		if _, ok := actual[key]; !ok {
			stale = append(stale, key)
		}
	}
	sort.Strings(over)
	sort.Strings(stale)
	return over, stale
}

// TestDiffButtonBacklog proves the three failure modes of the shrink-only
// comparison with synthetic inputs: an unlisted finding fails as over, a
// count above its entry fails as over, and a stale entry (lower count, no
// finding, or missing file, which is also no finding) fails as stale.
func TestDiffButtonBacklog(t *testing.T) {
	backlog := map[string]int{
		buttonBacklogKey("single-primary", "pages/a.glimmer.go"):         2,
		buttonBacklogKey("icon-button-tooltip", "pages/b.glimmer.go"):    1,
		buttonBacklogKey("icon-button-tooltip", "pages/gone.glimmer.go"): 1,
	}
	actual := map[string]int{
		buttonBacklogKey("single-primary", "pages/a.glimmer.go"):        3, // rose: over
		buttonBacklogKey("icon-button-tooltip", "pages/b.glimmer.go"):   0, // fell: stale (kept as explicit zero)
		buttonBacklogKey("icon-button-tooltip", "pages/new.glimmer.go"): 1, // unlisted: over
		// pages/gone.glimmer.go absent: stale (missing file is also no finding)
	}
	// A zero count still present in the map counts as a finding set of size
	// zero; drop it to model "no finding" the way the gate builds the map.
	delete(actual, buttonBacklogKey("icon-button-tooltip", "pages/b.glimmer.go"))
	over, stale := diffButtonBacklog(actual, backlog)
	has := func(ss []string, key string) bool {
		for _, s := range ss {
			if s == key {
				return true
			}
		}
		return false
	}
	if !has(over, buttonBacklogKey("single-primary", "pages/a.glimmer.go")) {
		t.Errorf("count above entry must fail as over, got over=%v stale=%v", over, stale)
	}
	if !has(over, buttonBacklogKey("icon-button-tooltip", "pages/new.glimmer.go")) {
		t.Errorf("unlisted finding must fail as over, got over=%v stale=%v", over, stale)
	}
	if !has(stale, buttonBacklogKey("icon-button-tooltip", "pages/b.glimmer.go")) {
		t.Errorf("lower count (now no finding) must fail as stale, got over=%v stale=%v", over, stale)
	}
	if !has(stale, buttonBacklogKey("icon-button-tooltip", "pages/gone.glimmer.go")) {
		t.Errorf("missing file (no finding) must fail as stale, got over=%v stale=%v", over, stale)
	}
	if len(over) != 2 || len(stale) != 2 {
		t.Errorf("want 2 over + 2 stale, got over=%v stale=%v", over, stale)
	}
}

// TestButtonRulesGate is the CI gate for the two Blocking button rules
// (single-primary, icon-button-tooltip): it runs CheckGlimmerFile over
// garnish's pages/*.glimmer.go and cards/*.glimmer.go at the default page
// size, collects the findings of those two rules keyed by rule and
// repo-relative file, and compares the counts with buttonRuleBacklog
// (buttonrules_backlog.go):
//
//   - a count above its entry, or a finding with no entry, fails, naming the
//     file, the rule and the widget ids, and pointing at
//     docs/kb/conformance/buttons.md;
//   - an entry whose count is now lower, or whose file has no finding or no
//     longer exists, fails as stale, telling the reader to lower or delete
//     the entry.
//
// A file that cannot be parsed or materialized headless is skipped with a log
// line, as TestCheckGlimmerFile_ScanPages does, and is never a pass by
// silence: the gate logs the number skipped and fails if every file was
// skipped. Never add an entry: fix the button instead. Burn down.
//
// It is skipped under -short: materializing and laying out every page and
// card takes about 50 seconds (like TestButtonRulesOverPages), past the
// 20-second budget for -short. The comparison itself is covered under -short
// by TestDiffButtonBacklog.
//
//	go test ./conformance/pagecheck -run TestButtonRulesGate -v
func TestButtonRulesGate(t *testing.T) {
	if testing.Short() {
		t.Skip("button-rules gate materializes every page and card (about 50s); run without -short (comparison covered by TestDiffButtonBacklog)")
	}
	var files []string
	for _, glob := range []string{"../../pages/*.glimmer.go", "../../cards/*.glimmer.go"} {
		m, _ := filepath.Glob(glob)
		files = append(files, m...)
	}
	sort.Strings(files)

	actual := map[string]int{}
	msgs := map[string][]string{}
	var skipped []string
	scanned := 0
	for _, f := range files {
		res, err := CheckGlimmerFile(f, DefaultPageW, DefaultPageH)
		if err != nil {
			skipped = append(skipped, fmt.Sprintf("%s: %v", sweepRel(f), err))
			continue
		}
		scanned++
		rel := sweepRel(f)
		for _, fd := range res {
			if !buttonGateRules[fd.Rule] {
				continue
			}
			key := buttonBacklogKey(fd.Rule, rel)
			actual[key]++
			msgs[key] = append(msgs[key], fd.Message)
		}
	}
	for _, s := range skipped {
		t.Logf("skipped %s", s)
	}
	t.Logf("button-gate: scanned %d files, skipped %d", scanned, len(skipped))
	if scanned == 0 {
		t.Fatalf("button-gate: every file was skipped (%d candidates) — never a pass by silence", len(files))
	}

	over, stale := diffButtonBacklog(actual, buttonRuleBacklog)
	for _, key := range over {
		want, ok := buttonRuleBacklog[key]
		ids := strings.Join(msgs[key], " | ")
		if !ok {
			t.Errorf("%s: %d finding(s) with no backlog entry — fix the button or (never) add an entry; widgets: %s; see docs/kb/conformance/buttons.md", key, actual[key], ids)
			continue
		}
		t.Errorf("%s: count rose %d -> %d — fix the button; widgets: %s; see docs/kb/conformance/buttons.md", key, want, actual[key], ids)
	}
	for _, key := range stale {
		got := actual[key]
		want := buttonRuleBacklog[key]
		parts := strings.SplitN(key, " ", 2)
		file := ""
		if len(parts) == 2 {
			file = parts[1]
		}
		if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(file))); err != nil && file != "" {
			t.Errorf("%s: file no longer exists (was %d) — delete the entry (burn down)", key, want)
			continue
		}
		if _, ok := actual[key]; !ok {
			t.Errorf("%s: no finding remains (was %d) — delete the entry (burn down)", key, want)
			continue
		}
		t.Errorf("%s: count fell %d -> %d — lower the entry (burn down)", key, want, got)
	}
}
