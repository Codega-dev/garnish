package pagecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
)

// TestRegisteredCardsMatchTheirPreview sweeps every cards/*.glimmer.go whose
// Build receiver is a projectwidgets.Builders key or a bind panel in
// panelBuilders (built with a zero cards.BindEnv), using the same resolution
// as the live sweep (liveBuilderForFile): it constructs the
// card headless with its own constructor and runs CheckGlimmerFileParity,
// comparing the per-file finding counts with parityBacklog
// (parity_backlog.go):
//
//   - a count above its entry, or a finding with no entry, fails, naming the
//     file and the widget ids, and pointing at
//     docs/kb/conformance/preview-parity.md;
//   - a count below its entry fails, telling the reader to prune it;
//   - an entry whose file no longer exists fails, telling the reader to
//     delete the entry.
//
// A file whose constructor panics headless (a card built for a live game
// loop is not checkable here) is skipped and counted, as is a file whose
// receiver is neither a registered builder nor a bind panel — other
// unregistered fragments, not runnable cards. The
// skipped files are listed with t.Logf. The test fails if it scanned no
// file at all: a sweep that checks nothing must never pass by silence.
//
// pages/ receivers are left out of this sweep on purpose: they register
// through the pages package, which pagecheck does not import (cgo/ebiten
// weight), so their constructors are unreachable here. Pages get the same
// two comparisons from a test inside package pages; see "The pages sweep"
// in docs/kb/conformance/preview-parity.md.
//
// It is skipped under -short: materializing and constructing every
// registered card takes about a minute, past the 20-second budget for
// -short.
//
//	go test ./conformance/pagecheck -run TestRegisteredCardsMatchTheirPreview -v
func TestRegisteredCardsMatchTheirPreview(t *testing.T) {
	if testing.Short() {
		t.Skip("preview-parity sweep constructs and materializes every registered card (about a minute); run without -short")
	}
	files, _ := filepath.Glob("../../cards/*.glimmer.go")
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatal("no cards/*.glimmer.go files found relative to package dir")
	}

	actual := map[string]int{}
	msgs := map[string][]string{}
	undeclaredFound := map[string]map[string]int{}
	undeclaredMsgs := map[string][]string{}
	var skipped []string
	scanned := 0
	for _, f := range files {
		rel := sweepRel(f)
		recv, build, ok := liveBuilderForFile(f)
		if !ok {
			skipped = append(skipped, fmt.Sprintf("%s: Build receiver %s is neither a registered projectwidgets builder nor a bind panel", rel, recv))
			continue
		}
		var compiled core.Widget
		if !guard(func() { compiled = build() }) || compiled == nil {
			skipped = append(skipped, fmt.Sprintf("%s: constructor %s panics headless (or builds nil)", rel, recv))
			continue
		}
		findings, err := CheckGlimmerFileParity(f, compiled)
		if err != nil {
			skipped = append(skipped, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		scanned++
		if len(findings) > 0 {
			actual[rel] = len(findings)
			for _, fd := range findings {
				msgs[rel] = append(msgs[rel], fd.Message)
			}
		}
		// The same file, the same constructor-built tree, the same skip
		// rules: run the undeclared-running check beside preview-parity
		// and count its findings per file for undeclaredBacklog.
		undeclared, err := CheckGlimmerFileUndeclaredRunning(f, compiled)
		if err != nil {
			skipped = append(skipped, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		if len(undeclared) > 0 {
			undeclaredFound[rel] = map[string]int{conformance.RuleUndeclaredRunning: len(undeclared)}
			for _, fd := range undeclared {
				undeclaredMsgs[rel] = append(undeclaredMsgs[rel], fd.Message)
			}
		}
	}
	for _, s := range skipped {
		t.Logf("skipped %s", s)
	}
	t.Logf("preview-parity: scanned %d files, skipped %d", scanned, len(skipped))
	if scanned == 0 {
		t.Fatalf("preview-parity: every file was skipped (%d candidates) — never a pass by silence", len(files))
	}

	for rel, n := range actual {
		want, ok := parityBacklog[rel]
		ids := strings.Join(msgs[rel], " | ")
		if !ok {
			t.Errorf("%s: %d finding(s) with no backlog entry — fix the reader or the materializer and seed the count (or fix nothing: the preview is wrong and the file is not what runs); widgets: %s; see docs/kb/conformance/preview-parity.md", rel, n, ids)
			continue
		}
		if n > want {
			t.Errorf("%s: count rose %d -> %d — fix the reader or the materializer; widgets: %s; see docs/kb/conformance/preview-parity.md", rel, want, n, ids)
		} else if n < want {
			t.Errorf("%s: count fell %d -> %d — lower the backlog entry to %d (burn down)", rel, want, n, n)
		}
	}
	for rel, want := range parityBacklog {
		if _, ok := actual[rel]; ok {
			continue
		}
		if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s: file no longer exists (was %d) — delete the entry (burn down)", rel, want)
			continue
		}
		t.Errorf("%s: no finding remains (was %d) — delete the entry (burn down)", rel, want)
	}

	// The undeclared-running half of the sweep: per-file counts against
	// undeclaredBacklog, under the compareToBacklog contract (a rise, an
	// unlisted file, a fallen count and an entry for a gone file all fail).
	existing := map[string]bool{}
	for _, f := range files {
		existing[sweepRel(f)] = true
	}
	problems, _ := CompareToBacklog(undeclaredFound, undeclaredBacklog, existing)
	undeclaredDetail := map[string]map[string][]string{}
	for file, list := range undeclaredMsgs {
		undeclaredDetail[file] = map[string][]string{conformance.RuleUndeclaredRunning: list}
	}
	for _, p := range AnnotateProblems(problems, undeclaredDetail) {
		t.Errorf("%s — see docs/kb/conformance/preview-parity.md", p)
	}
}

// TestPreviewParitySweepCoversTheBindPanels checks that every bind panel in
// panelBuilders is covered by the preview-parity sweep: for every key some
// cards/*.glimmer.go resolves to it through liveBuilderForFile, and
// CheckGlimmerFileParity on that file with the built panel returns no error
// and no finding. It names any panel that is unresolved or has findings.
func TestPreviewParitySweepCoversTheBindPanels(t *testing.T) {
	files, _ := filepath.Glob("../../cards/*.glimmer.go")
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatal("no cards/*.glimmer.go files found relative to package dir")
	}
	resolved := map[string]string{}
	for _, f := range files {
		recv, _, ok := liveBuilderForFile(f)
		if !ok {
			continue
		}
		if _, dup := resolved[recv]; !dup {
			resolved[recv] = f
		}
	}
	names := make([]string, 0, len(panelBuilders))
	for name := range panelBuilders {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		f, ok := resolved[name]
		if !ok {
			t.Errorf("bind panel %s: no cards/*.glimmer.go resolves to it through liveBuilderForFile", name)
			continue
		}
		rel := sweepRel(f)
		var compiled core.Widget
		build := panelBuilders[name]
		if !guard(func() { compiled = build() }) || compiled == nil {
			t.Errorf("bind panel %s (%s): constructor panics headless (or builds nil)", name, rel)
			continue
		}
		findings, err := CheckGlimmerFileParity(f, compiled)
		if err != nil {
			t.Errorf("bind panel %s (%s): CheckGlimmerFileParity error: %v", name, rel, err)
			continue
		}
		if len(findings) > 0 {
			msgs := make([]string, 0, len(findings))
			for _, fd := range findings {
				msgs = append(msgs, fd.Message)
			}
			t.Errorf("bind panel %s (%s): %d finding(s): %s", name, rel, len(findings), strings.Join(msgs, " | "))
		}
	}
}
