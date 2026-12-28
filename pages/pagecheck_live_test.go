package pages

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// registeredPageBuilder resolves a pages/*.glimmer.go file to the
// constructor of its Build receiver when that receiver is a registered
// project widget. It is the resolution shared by the live page sweep and
// the preview-parity sweep.
func registeredPageBuilder(file string) (func() core.Widget, bool) {
	src, err := os.ReadFile(file)
	if err != nil {
		return nil, false
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, false
	}
	recv := models.OwnBuildReceiver(parsed)
	if recv == "" {
		return nil, false
	}
	build, ok := projectwidgets.Builders[recv]
	if !ok {
		return nil, false
	}
	return build, true
}

// sweepLivePages builds every pages/*.glimmer.go whose Build receiver is a
// registered project widget and judges the compiled tree with
// pagecheck.CheckWidget at the default page size. It returns the per-file
// per-rule finding counts with their messages, the existing set (every
// listed file), and the built and skipped counts.
func sweepLivePages(t *testing.T) (found map[string]map[string]int, msgs map[string]map[string][]string, existing map[string]bool, built, skipped int, files []string) {
	t.Helper()

	listed, err := filepath.Glob("*.glimmer.go")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(listed)
	files = listed

	found = map[string]map[string]int{}
	msgs = map[string]map[string][]string{}
	existing = map[string]bool{}
	for _, file := range files {
		existing[file] = true
		build, ok := registeredPageBuilder(file)
		if !ok {
			t.Logf("live sweep skips %s: no registered builder", file)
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
			t.Logf("live sweep skips %s: constructor panics headless", file)
			skipped++
			continue
		}
		for _, fd := range pagecheck.CheckWidget(w, file, pagecheck.DefaultPageW, pagecheck.DefaultPageH) {
			if found[file] == nil {
				found[file] = map[string]int{}
			}
			found[file][fd.Rule]++
			if msgs[file] == nil {
				msgs[file] = map[string][]string{}
			}
			msgs[file][fd.Rule] = append(msgs[file][fd.Rule], fd.Message)
		}
		built++
	}
	t.Logf("live sweep: built %d pages, skipped %d", built, skipped)
	return found, msgs, existing, built, skipped, files
}

// TestRegisteredPagesPassLivePageChecks is the live tier for pages: for each
// pages/*.glimmer.go whose Build receiver is a registered project widget, it
// builds the widget with its own constructor and judges the compiled tree
// with pagecheck.CheckWidget at the default page size, comparing the
// per-file per-rule counts against the exact pagesLiveBacklog with the same
// contract as the other sweeps (over, unlisted, fallen and vanished all
// fail, telling the reader to lower or delete the entry). A constructor that
// panics headless is skipped with a log line, never a pass by silence.
func TestRegisteredPagesPassLivePageChecks(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	found, msgs, existing, built, _, files := sweepLivePages(t)
	if built == 0 {
		t.Fatalf("live sweep: every page was skipped (%d candidates) — never a pass by silence", len(files))
	}

	problems, notes := pagecheck.CompareToBacklog(found, pagesLiveBacklog, existing)
	for _, n := range notes {
		t.Logf("note: %s", n)
	}
	for _, p := range pagecheck.AnnotateProblems(problems, msgs) {
		t.Errorf("%s", p)
	}
}

// TestRegisteredPagesLiveSweepBuildsMostPages pins the coverage of the live
// pages sweep: at least 25 pages build headless.
func TestRegisteredPagesLiveSweepBuildsMostPages(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	_, _, _, built, _, _ := sweepLivePages(t)
	if built < 25 {
		t.Errorf("live sweep built %d pages, want at least 25", built)
	}
}
