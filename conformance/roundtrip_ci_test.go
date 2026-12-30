package conformance_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"

	// Imported for its init(), which populates projectwidgets.Builders with the
	// page widgets (NewUml, NewThemePage, …). Without it, any .glimmer.go
	// referencing a page widget fails to parse with "no catalog entry
	// registered for constructor".
	_ "example.com/garnish/pages"
)

const glimmerSuffix = ".glimmer.go"

// roundtripDirs are the garnish trees that hold authored .glimmer.go files.
var roundtripDirs = []string{"widgets", "cards", "pages"}

// roundtripDriftBacklog is the shrink-only list of .glimmer.go files that do
// not yet survive a parse/re-emit cycle byte-for-byte, captured when the gate
// was first wired into Go CI (2026-09-02). Shrink-only, and checked in BOTH
// directions: a file that starts round-tripping must come off the list, and a
// listed file that no longer exists must come off it too.
//
// Two different defects hide in here, and they burn down differently:
//
//   - Legacy convergence — the file on disk still spells something the way an
//     older emitter wrote it (`SetLayout(layout.NewVerticalLayout(8))` before
//     spacing became a token multiple, `w.Variant = theme.ButtonFilled` before
//     variants unified onto catalog.ApplyVariant). Nothing is lost; the file is
//     just old, and opening it in the designer and saving would settle it.
//   - Real content loss — a "-" line with no equivalent on the "+" side: a
//     setter, a dataset source, or (in table_card) a whole child widget that
//     goread does not read, so the next designer save would delete it. These
//     are gowrite/goread bugs, and the fix belongs in the reader or the writer,
//     never in the file.
//
// Do not run `glimmer-roundtrip -w` across this list to empty it: on a
// content-loss file that command writes the loss to disk.
//
// Plan 38 burned the list from 15 to 8: expression-valued sizes, the Alert
// ctor body, and Card AddChild-vs-SetActions now round-trip, so the eight
// pages that only needed those (plus the already-clean plugins page and the
// deleted configure_series page) came off. Every remaining entry carries its
// one-line reason below.
func roundtripDriftBacklog() []string {
	// Empty since 2026-11-14: the last seven entries (three hand-diverged
	// bindings in pages/, four legacy-spacing cards) all round-trip cleanly.
	return []string{}
}

// TestGlimmerFilesRoundTrip is cmd/glimmer-roundtrip as a Go test, so the gate
// actually runs. goread parses best-effort — a setter it does not recognise is
// dropped silently — which makes a hand-edited .glimmer.go dangerous in a way
// neither the compiler nor a screenshot catches: it compiles, it renders, and
// then it vanishes the next time the designer saves. Re-emitting and comparing
// bytes is the only thing that surfaces it.
//
// A file that will not parse is always a failure — it cannot be excused by the
// backlog, because "goread cannot read this at all" is a strictly worse state
// than drift and no rewrite repairs it.
func TestGlimmerFilesRoundTrip(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("TestGlimmerFilesRoundTrip walks every .glimmer.go in garnish and is " +
			"full-tier only; under -short TestRoundTripFixedSetCoversEmitterFeatures " +
			"checks one file per emitter feature for the same parse→re-emit promise")
	}
	themeInUse.Lock() // a spacing is read and written by the active theme
	defer themeInUse.Unlock()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish

	// One registry for the whole walk, as the CLI does: a page may reference a
	// project widget declared by another file, and goread needs the catalog
	// entry to exist before it resolves the constructor.
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	backlog := map[string]bool{}
	for _, k := range roundtripDriftBacklog() {
		backlog[k] = true
	}
	seen := map[string]bool{}

	for _, path := range collectGlimmerFiles(t, garnishRoot) {
		key := repoKey(garnishRoot, path)
		seen[key] = true

		onDisk, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v", key, err)
			continue
		}
		doc, err := goread.Parse(path, reg)
		if err != nil {
			t.Errorf("%s: goread cannot read this file: %v\n"+
				"a .glimmer.go that leaves goread's grammar (control flow or a local in Build()) "+
				"is unrecoverable — the designer would rewrite it from an empty document", key, err)
			continue
		}
		canonical, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
		if err != nil {
			t.Errorf("%s: gowrite cannot re-emit the document goread read: %v", key, err)
			continue
		}

		drifted := !bytes.Equal(onDisk, canonical)
		switch {
		case drifted && !backlog[key]:
			t.Errorf("%s: does not survive parse→re-emit; the \"-\" lines are what a designer save would lose%s",
				key, driftSummary(onDisk, canonical))
		case !drifted && backlog[key]:
			t.Errorf("%s: round-trips cleanly but is still in roundtripDriftBacklog — remove it "+
				"(the list is shrink-only, and a stale entry hides the next regression)", key)
		}
	}

	var stale []string
	for k := range backlog {
		if !seen[k] {
			stale = append(stale, k)
		}
	}
	sort.Strings(stale)
	for _, k := range stale {
		t.Errorf("roundtripDriftBacklog names %s, which no longer exists — remove the entry", k)
	}
}

// roundTripFixedSet is the -short stand-in for TestGlimmerFilesRoundTrip:
// one small real file per emitter feature, each checked for the same
// parse→re-emit promise byte-identically and as a lossless fixed point.
// The full walk covers every .glimmer.go in garnish and is full-tier only;
// these six parse in milliseconds.
//
// The features, one per file:
//   - color_pair: card-local helper constructors
//   - create_ticket: the dialogs.NewDialog constructor
//   - condition_name_cell: token spacing, catalog.ApplyVariant, typography token
//   - bind_row: container variant, fixed-id children, Wrap/typography flags
//   - plugin_card: field conditions + bindConditions
//   - tickets: dataset + bindData
var roundTripFixedSet = []string{
	"cards/color_pair.glimmer.go",
	"cards/create_ticket.glimmer.go",
	"cards/condition_name_cell.glimmer.go",
	"cards/bind_row.glimmer.go",
	"cards/plugin_card.glimmer.go",
	"pages/tickets.glimmer.go",
}

func TestRoundTripFixedSetCoversEmitterFeatures(t *testing.T) {
	t.Parallel()
	themeInUse.Lock() // a spacing is read and written by the active theme
	defer themeInUse.Unlock()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish

	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	for _, rel := range roundTripFixedSet {
		path := filepath.Join(garnishRoot, rel)
		onDisk, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		doc, err := goread.Parse(path, reg)
		if err != nil {
			t.Errorf("%s: goread cannot read the fixture: %v", rel, err)
			continue
		}
		canonical, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
		if err != nil {
			t.Errorf("%s: gowrite cannot re-emit the document goread read: %v", rel, err)
			continue
		}
		if !bytes.Equal(onDisk, canonical) {
			t.Errorf("%s: does not survive parse→re-emit; the \"-\" lines are what a designer save would lose%s",
				rel, driftSummary(onDisk, canonical))
		}
		back, err := goread.ParseSource(path, canonical, reg)
		if err != nil {
			t.Errorf("%s: re-read of the re-emit fails: %v", rel, err)
			continue
		}
		a, _ := json.Marshal(doc)
		b, _ := json.Marshal(back)
		if !bytes.Equal(a, b) {
			t.Errorf("%s: not a fixed point: goread(gowrite(goread(f))) != goread(f)", rel)
		}
	}
}

// collectGlimmerFiles walks roundtripDirs for *.glimmer.go, in a stable order.
func collectGlimmerFiles(t *testing.T, garnishRoot string) []string {
	t.Helper()
	var out []string
	for _, dir := range roundtripDirs {
		root := filepath.Join(garnishRoot, dir)
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(p, glimmerSuffix) {
				out = append(out, p)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no %s files found under %v — the gate would pass vacuously", glimmerSuffix, roundtripDirs)
	}
	sort.Strings(out)
	return out
}

// repoKey is the backlog key for a path: repo-relative, forward slashes.
func repoKey(garnishRoot, path string) string {
	rel, err := filepath.Rel(garnishRoot, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

// maxDriftLines caps each side of a drift report. The first few lines are the
// signal; a whole-page dump in a test failure is unreadable.
const maxDriftLines = 6

// driftSummary reports the lines the re-emit dropped ("-") and added ("+"). It
// is a multiset difference rather than a positional diff on purpose: one
// inserted import shifts every following line, and a positional report would
// then blame the import for a setter that moved fifty lines down.
func driftSummary(onDisk, canonical []byte) string {
	counts := map[string]int{}
	for _, l := range bytes.Split(onDisk, []byte("\n")) {
		counts[string(l)]++
	}
	for _, l := range bytes.Split(canonical, []byte("\n")) {
		counts[string(l)]--
	}
	var dropped, added []string
	for _, l := range bytes.Split(onDisk, []byte("\n")) {
		if counts[string(l)] > 0 {
			counts[string(l)]--
			dropped = append(dropped, "  - "+strings.TrimSpace(string(l)))
		}
	}
	for _, l := range bytes.Split(canonical, []byte("\n")) {
		if counts[string(l)] < 0 {
			counts[string(l)]++
			added = append(added, "  + "+strings.TrimSpace(string(l)))
		}
	}
	lines := append(capLines(dropped), capLines(added)...)
	if len(lines) == 0 {
		return " (the two differ only in line order or trailing bytes)"
	}
	return "\n" + strings.Join(lines, "\n")
}

func capLines(lines []string) []string {
	if len(lines) <= maxDriftLines {
		return lines
	}
	return append(lines[:maxDriftLines:maxDriftLines], "  … and more")
}
