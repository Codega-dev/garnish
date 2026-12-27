package pagecheck

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

// garnishRoot returns the absolute path of the garnish checkout (the
// directory holding go.mod) enclosing this package.
func garnishRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// designedPageFiles returns every *.glimmer.go under the garnish cards/,
// docpage/, pages/, widgets/, wikipage/ and chatpanel/ directories, recursively, skipping directories
// named testdata. Roots default to those five directories; passing explicit roots
// scans them instead (used by the unit test over a temp tree). The result is
// absolute and sorted.
func designedPageFiles(t *testing.T, roots ...string) []string {
	t.Helper()
	if len(roots) == 0 {
		root := garnishRoot(t)
		roots = []string{
			filepath.Join(root, "cards"),
			filepath.Join(root, "docpage"),
			filepath.Join(root, "pages"),
			filepath.Join(root, "widgets"),
			filepath.Join(root, "wikipage"),
			filepath.Join(root, "chatpanel"),
		}
	}
	var out []string
	for _, dir := range roots {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(p, ".glimmer.go") {
				out = append(out, p)
			}
			return nil
		})
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatal(err)
		}
	}
	sort.Strings(out)
	return out
}

// garnishRel names path from the garnish root with forward slashes
// ("cards/foo.glimmer.go"), whether path is absolute or package-relative
// ("../../cards/foo.glimmer.go").
func garnishRel(t *testing.T, path string) string {
	t.Helper()
	if !filepath.IsAbs(path) {
		path = filepath.Join(garnishRoot(t), strings.TrimPrefix(filepath.ToSlash(path), "../../"))
	}
	rel, err := filepath.Rel(garnishRoot(t), path)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(rel)
}

// TestEveryDesignedPageIsPageChecked is the central gate for the page checks
// (clipping, text-truncation, unbound-view, empty-container, widget-overlap,
// off-grid-spacing and the six button rules, among others): it runs
// CheckGlimmerFile at the default page size over every designed page — every
// *.glimmer.go under cards/, docpage/, pages/, widgets/, wikipage/ and chatpanel/, recursively — and compares
// the per-file per-rule finding counts against the shrink-only sweepBacklog
// (sweep_backlog.go):
//
//   - a count above its entry, or a finding with no entry, fails, printing
//     the findings;
//   - a fallen count is logged ("lower the entry");
//   - an entry for a file that no longer exists fails (delete it).
//
// A file that does not parse must be listed in sweepUnparsed with a reason;
// an unlisted parse failure fails, and a listed file that now parses fails
// ("remove it"). Never add or raise an entry: a file leaves the map by
// fixing the page. See docs/kb/conformance/page-check-gate.md.
//
// Under -short only the .glimmer.go files git reports as modified or
// untracked are checked (changedGlimmerFiles); a new file has no entry, so
// any finding fails it. On a clean checkout the set is empty and the test
// passes at once.
func TestEveryDesignedPageIsPageChecked(t *testing.T) {
	files := designedPageFiles(t)
	short := testing.Short()
	if short {
		files = changedGlimmerFiles(t)
		if len(files) == 0 {
			t.Logf("no changed .glimmer.go files — nothing to check")
			return
		}
	}
	if len(files) == 0 {
		t.Fatal("no .glimmer.go files found — the gate would pass vacuously")
	}

	found := map[string]map[string]int{}
	msgs := map[string]map[string][]string{}
	var unparsedProblems []string
	scanned := 0
	for _, f := range files {
		rel := garnishRel(t, f)
		res, err := CheckGlimmerFile(f, DefaultPageW, DefaultPageH)
		if err != nil {
			if reason, listed := sweepUnparsed[rel]; listed {
				t.Logf("unparsed %s (listed): %s: %v", rel, reason, err)
			} else {
				unparsedProblems = append(unparsedProblems, fmt.Sprintf("%s: does not parse and is not in sweepUnparsed: %v", rel, err))
			}
			continue
		}
		if reason, listed := sweepUnparsed[rel]; listed {
			unparsedProblems = append(unparsedProblems, fmt.Sprintf("%s: parses now (was listed in sweepUnparsed: %q) — remove it", rel, reason))
		}
		scanned++
		for _, fd := range res {
			if found[rel] == nil {
				found[rel] = map[string]int{}
			}
			found[rel][fd.Rule]++
			if msgs[rel] == nil {
				msgs[rel] = map[string][]string{}
			}
			msgs[rel][fd.Rule] = append(msgs[rel][fd.Rule], fd.Message)
		}
	}
	t.Logf("pagecheck sweep: scanned %d/%d .glimmer.go files", scanned, len(files))
	for _, p := range unparsedProblems {
		t.Errorf("%s", p)
	}
	if scanned == 0 && len(unparsedProblems) == 0 {
		t.Fatalf("pagecheck sweep: every file was skipped (%d candidates) — never a pass by silence", len(files))
	}

	// Under -short only the changed files are compared, against the backlog
	// entries for those files; the full tier compares the whole set.
	backlog := sweepBacklog
	existing := map[string]bool{}
	if short {
		sub := map[string]map[string]int{}
		for _, f := range files {
			rel := garnishRel(t, f)
			existing[rel] = true
			if rules, ok := sweepBacklog[rel]; ok {
				sub[rel] = rules
			}
		}
		backlog = sub
	} else {
		for _, f := range files {
			existing[garnishRel(t, f)] = true
		}
	}

	problems, notes := CompareToBacklog(found, backlog, existing)
	for _, n := range notes {
		t.Logf("note: %s", n)
	}
	for _, p := range AnnotateProblems(problems, msgs) {
		t.Errorf("%s", p)
	}
}

// TestRegisteredCardsPassLivePageChecks is the live half of the page-check
// gate: for each cards .glimmer.go whose Build receiver is a registered
// project widget, it builds the widget with its own constructor (real data,
// real rows) and judges the compiled tree with CheckWidget at the default
// page size, comparing the per-file per-rule counts against the shrink-only
// liveBacklog (sweep_backlog.go) with the same contract as the document
// sweep (over or unlisted fails, fallen is logged, a vanished entry fails).
// A constructor that panics headless is skipped with a log line, never a
// pass by silence. Pages receivers are not covered: they register through
// the pages package, which pagecheck does not import.
// See docs/kb/conformance/page-check-gate.md.
//
// Under -short only the changed cards are built (changedGlimmerFiles); a new
// card has no entry, so any finding fails it. On a clean checkout the set is
// empty and the test passes at once.
func TestRegisteredCardsPassLivePageChecks(t *testing.T) {
	files := designedPageFiles(t)
	short := testing.Short()
	if short {
		files = changedGlimmerFiles(t)
	}
	var cards []string
	for _, f := range files {
		if rel := garnishRel(t, f); strings.HasPrefix(rel, "cards/") {
			cards = append(cards, f)
		}
	}
	if len(cards) == 0 {
		if short {
			t.Logf("no changed cards — nothing to check")
			return
		}
		t.Fatal("no cards .glimmer.go files found — the gate would pass vacuously")
	}

	found := map[string]map[string]int{}
	msgs := map[string]map[string][]string{}
	built, skipped := 0, 0
	for _, f := range cards {
		rel := garnishRel(t, f)
		recv, build, ok := liveBuilderForFile(f)
		if !ok {
			t.Logf("live sweep skips %s: no registered builder", rel)
			continue
		}
		var w core.Widget
		if !guard(func() { w = build() }) || w == nil {
			t.Logf("live sweep skips %s: constructor %s panics headless", rel, recv)
			skipped++
			continue
		}
		func() {
			defer unmount(w)
			for _, fd := range CheckWidget(w, f, DefaultPageW, DefaultPageH) {
				if found[rel] == nil {
					found[rel] = map[string]int{}
				}
				found[rel][fd.Rule]++
				if msgs[rel] == nil {
					msgs[rel] = map[string][]string{}
				}
				msgs[rel][fd.Rule] = append(msgs[rel][fd.Rule], fd.Message)
			}
		}()
		built++
	}
	t.Logf("live sweep: built %d cards, skipped %d", built, skipped)
	if built == 0 {
		t.Fatalf("live sweep: every card was skipped (%d candidates) — never a pass by silence", len(cards))
	}

	backlog := liveBacklog
	existing := map[string]bool{}
	if short {
		sub := map[string]map[string]int{}
		for _, f := range cards {
			rel := garnishRel(t, f)
			existing[rel] = true
			if rules, ok := liveBacklog[rel]; ok {
				sub[rel] = rules
			}
		}
		backlog = sub
	} else {
		for _, f := range cards {
			existing[garnishRel(t, f)] = true
		}
	}

	problems, notes := CompareToBacklog(found, backlog, existing)
	for _, n := range notes {
		t.Logf("note: %s", n)
	}
	for _, p := range AnnotateProblems(problems, msgs) {
		t.Errorf("%s", p)
	}
}
