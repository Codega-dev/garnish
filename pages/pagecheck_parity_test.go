package pages

import (
	"path/filepath"
	"sort"
	"testing"

	"example.com/garnish/conformance"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestRegisteredPagesMatchTheirPreview is the pages half of the preview-parity
// sweep: for each pages/*.glimmer.go whose Build receiver is a registered
// project widget (the same resolution sweepLivePages uses), it builds the
// page with its constructor and runs both comparisons on it —
// pagecheck.CheckGlimmerFileParity and pagecheck.CheckGlimmerFileUndeclaredRunning
// — comparing the per-file counts against the exact pagesParityBacklog and
// pagesUndeclaredBacklog with the compareToBacklog contract: a count above
// its entry, a finding in an unlisted file, a count below its entry and an
// entry for a file that is gone all fail. A page whose constructor panics
// headless or builds nil is skipped and logged with the reason, as the live
// sweep does. The test fails when it compared no page at all.
//
// It is in the full tier, like the cards sweep: skipped under -short.
//
//	go test ./pages -run TestRegisteredPagesMatchTheirPreview -v
func TestRegisteredPagesMatchTheirPreview(t *testing.T) {
	if testing.Short() {
		t.Skip("preview-parity sweep constructs and materializes every registered page (about a minute); run without -short")
	}
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	files, err := filepath.Glob("*.glimmer.go")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatal("no pages/*.glimmer.go files found relative to package dir")
	}

	existing := map[string]bool{}
	for _, f := range files {
		existing[f] = true
	}

	parityFound := map[string]map[string]int{}
	parityMsgs := map[string]map[string][]string{}
	undeclaredFound := map[string]map[string]int{}
	undeclaredMsgs := map[string]map[string][]string{}
	compared := 0
	for _, file := range files {
		build, ok := registeredPageBuilder(file)
		if !ok {
			t.Logf("parity sweep skips %s: no registered builder", file)
			continue
		}
		var w core.Widget
		okBuild := func() (ok bool) {
			defer func() {
				if recover() != nil {
					ok = false
				}
			}()
			w = build()
			return w != nil
		}()
		if !okBuild {
			t.Logf("parity sweep skips %s: constructor panics headless (or builds nil)", file)
			continue
		}
		findings, err := pagecheck.CheckGlimmerFileParity(file, w)
		if err != nil {
			t.Logf("parity sweep skips %s: %v", file, err)
			continue
		}
		compared++
		if len(findings) > 0 {
			parityFound[file] = map[string]int{conformance.RulePreviewParity: len(findings)}
			parityMsgs[file] = map[string][]string{}
			for _, fd := range findings {
				parityMsgs[file][fd.Rule] = append(parityMsgs[file][fd.Rule], fd.Message)
			}
		}
		undeclared, err := pagecheck.CheckGlimmerFileUndeclaredRunning(file, w)
		if err != nil {
			t.Logf("parity sweep skips %s (undeclared-running): %v", file, err)
			continue
		}
		if len(undeclared) > 0 {
			undeclaredFound[file] = map[string]int{conformance.RuleUndeclaredRunning: len(undeclared)}
			undeclaredMsgs[file] = map[string][]string{}
			for _, fd := range undeclared {
				undeclaredMsgs[file][fd.Rule] = append(undeclaredMsgs[file][fd.Rule], fd.Message)
			}
		}
	}
	t.Logf("parity sweep: compared %d pages of %d candidates", compared, len(files))
	if compared == 0 {
		t.Fatalf("parity sweep: every page was skipped (%d candidates) — never a pass by silence", len(files))
	}

	problems, notes := pagecheck.CompareToBacklog(parityFound, pagesParityBacklog, existing)
	for _, n := range notes {
		t.Logf("note: %s", n)
	}
	for _, p := range pagecheck.AnnotateProblems(problems, parityMsgs) {
		t.Errorf("%s — see docs/kb/conformance/preview-parity.md", p)
	}

	problems, notes = pagecheck.CompareToBacklog(undeclaredFound, pagesUndeclaredBacklog, existing)
	for _, n := range notes {
		t.Logf("note: %s", n)
	}
	for _, p := range pagecheck.AnnotateProblems(problems, undeclaredMsgs) {
		t.Errorf("%s — see docs/kb/conformance/preview-parity.md", p)
	}
}
