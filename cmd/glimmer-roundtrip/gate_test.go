package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
)

// gateExpectedFailures is the set of .glimmer.go files that do not yet pass
// the designer-save gate (fixed point plus lossless). It is checked in both
// directions: a file that starts passing must come off, and a listed file
// that no longer fails must come off too. Keys are repo-relative for garnish
// ("pages/x.glimmer.go") and "glimmer/<path>" for the glimmer module.
func gateExpectedFailures() map[string]bool {
	return map[string]bool{}
}

// gateExpectedRefusals is the set of .glimmer.go files goread is known to
// refuse, keyed like gateExpectedFailures, each with the reason. Any other
// refused file fails its subtest, so a file the designer stops being able to
// read cannot drop out of the gate silently. It is checked in both
// directions: a listed file the designer reads again must come off, and a
// listed key that no longer exists must come off too.
func gateExpectedRefusals() map[string]string {
	return map[string]string{}
}

// TestDesignerSaveLosesNothing walks every .glimmer.go in garnish and in the
// glimmer module and checks what a designer save does to each one, in a
// subtest named by the file's key:
//
//   - Fixed point: goread(gowrite(goread(f))) == goread(f).
//   - Lossless: every statement of the original Build(), and every top-level
//     declaration the emitter owns (the data section), is present in the
//     re-emitted file once receiver and locals are mapped to widget ids.
//   - Readable: a file goread refuses fails, unless gateExpectedRefusals
//     lists it.
//
// Every lost statement is its own error line, uncapped, so a gate transcript
// shows the whole loss, and the per-file subtest names let a base-compared
// gate excuse one file's known failure without excusing every other file.
func TestDesignerSaveLosesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("TestDesignerSaveLosesNothing walks every .glimmer.go in garnish and " +
			"in the glimmer module and is full-tier only; under -short " +
			"TestRoundTripFixedSetCoversEmitterFeatures checks one file per emitter feature " +
			"for the same lossless fixed point")
	}
	garnishRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	glimmerRoot := glimmerModuleDir(t)
	glimmerDir = glimmerRoot
	t.Logf("glimmer module: %s", glimmerRoot)

	reg := newRegistry()
	expected := gateExpectedFailures()
	refusals := gateExpectedRefusals()
	seen := map[string]bool{}
	reports := map[string][]string{}

	type root struct{ dir, prefix string }
	for _, r := range []root{{garnishRoot, ""}, {glimmerRoot, "glimmer/"}} {
		files := walkGlimmerFiles(t, r.dir)
		if len(files) == 0 {
			t.Fatalf("no %s files under %s — the gate would pass vacuously", glimmerSuffix, r.dir)
		}
		for _, path := range files {
			rel, _ := filepath.Rel(r.dir, path)
			key := r.prefix + filepath.ToSlash(rel)
			seen[key] = true
			t.Run(key, func(t *testing.T) {
				lines := fileReport(key, path, reg, refusals)
				reports[key] = lines
				if len(lines) == 0 {
					if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
						t.Skipf("skip %s: %s", key, vanishedDuringWalk)
					}
					return
				}
				if expected[key] && strings.HasSuffix(lines[0], lossHeader) {
					// A known failure: the parent checks it still fails.
					for _, l := range lines {
						t.Log(l)
					}
					return
				}
				for _, l := range lines {
					t.Error(l)
				}
			})
		}
	}
	for k := range expected {
		switch {
		case !seen[k]:
			t.Errorf("gateExpectedFailures names %s, which no longer exists", k)
		case len(reports[k]) == 0:
			t.Errorf("%s passes the gate but is still in gateExpectedFailures — remove it", k)
		case strings.Contains(reports[k][0], refusedHeader):
			t.Errorf("%s is in the expected-failure set but goread refuses it", k)
		}
	}
	for k := range refusals {
		if !seen[k] {
			t.Errorf("gateExpectedRefusals names %s, which no longer exists", k)
		}
	}
}

// The first line of a failing file's report names what kind of failure it is.
const (
	lossHeader    = ": a designer save loses content"
	refusedHeader = ": the designer refuses this file: "
	readAgainNote = " is read by the designer again but is still in gateExpectedRefusals — remove it"
)

// fileReport is the per-file body of TestDesignerSaveLosesNothing: the lines
// the file's subtest reports, empty when the file passes (or vanished during
// the walk). A loss is a "<key>: a designer save loses content" header then
// one line per lost statement, uncapped. A refusal is one
// "<key>: the designer refuses this file: <err>" line, unless refusals lists
// key; a listed key the designer now reads is reported so it comes off.
func fileReport(key, path string, reg *catalog.Registry, refusals map[string]string) (lines []string) {
	problems, skipped := gateCheck(path, reg)
	_, listed := refusals[key]
	switch {
	case skipped == vanishedDuringWalk:
		return nil
	case skipped != "":
		if listed {
			return nil
		}
		return []string{key + refusedHeader + skipped}
	}
	if listed {
		lines = append(lines, key+readAgainNote)
	}
	if len(problems) > 0 {
		lines = append(lines, key+lossHeader)
		lines = append(lines, problems...)
	}
	return lines
}

// glimmerModuleDir returns the glimmer checkout the gate walks. It must be
// the glimmer this test binary was compiled against, or the gate checks one
// tree's files against another tree's registry. In order:
//
//  1. The build info's glimmer replace, when it is an absolute directory that
//     exists: a gate's -modfile (mci's consumer gate) or an author's absolute
//     replace. A child `go list` would not see a -modfile passed to
//     `go test`, so only the build info knows (see glimmerFromBuildInfo).
//  2. The sibling rule: a garnish worktree "garnish-<tag>" pairs with the
//     glimmer worktree "glimmer-<tag>", while go.mod's ../glimmer replace
//     points at the main checkout.
//  3. The build info's relative replace (the checked-in ../glimmer),
//     resolved against the garnish module root.
//  4. `go list -m`, for a build with no replace at all.
func glimmerModuleDir(t *testing.T) string {
	t.Helper()
	biDir, biAbs, biOK := glimmerFromBuildInfo()
	if biOK && biAbs {
		return biDir
	}
	wd, wdErr := filepath.Abs(filepath.Join("..", ".."))
	if wdErr == nil {
		if tag, ok := strings.CutPrefix(filepath.Base(wd), "garnish-"); ok {
			sib := filepath.Join(filepath.Dir(wd), "glimmer-"+tag)
			if fi, err := os.Stat(sib); err == nil && fi.IsDir() {
				return sib
			}
		}
	}
	if biOK && !biAbs && wdErr == nil {
		dir := filepath.Join(wd, biDir)
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}
	}
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", glimmerModulePath).Output()
	if err != nil {
		t.Fatalf("go list glimmer module: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func walkGlimmerFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(p, glimmerSuffix) {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// vanishedDuringWalk is gateCheck's skip reason for a file that was listed by
// the walk but is gone when read: a skip, not a refusal.
const vanishedDuringWalk = "vanished during the walk"

// gateCheck returns the problems a designer save of path would cause, or a
// non-empty skip reason when goread refuses the file.
func gateCheck(path string, reg *catalog.Registry) (problems []string, skipped string) {
	src, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		// A sibling package's test fixture that vanished mid-walk.
		return nil, vanishedDuringWalk
	}
	if err != nil {
		return []string{err.Error()}, ""
	}
	doc, err := goread.ParseSource(path, src, reg)
	if err != nil {
		return nil, err.Error()
	}
	out, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
	if err != nil {
		return []string{"re-emit: " + err.Error()}, ""
	}

	doc2, err := goread.ParseSource(path, out, reg)
	if err != nil {
		return []string{"re-read of the re-emit: " + err.Error()}, ""
	}
	a, _ := json.Marshal(doc)
	b, _ := json.Marshal(doc2)
	if !bytes.Equal(a, b) {
		problems = append(problems, "fixed point: goread(gowrite(goread(f))) != goread(f): "+firstDiff(string(a), string(b)))
	}

	lost, err := losses(path, src, out)
	if err != nil {
		return []string{err.Error()}, ""
	}
	return append(problems, lost...), ""
}

func firstDiff(a, b string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	lo := i - 40
	if lo < 0 {
		lo = 0
	}
	clip := func(s string) string {
		hi := i + 80
		if hi > len(s) {
			hi = len(s)
		}
		if lo > len(s) {
			return ""
		}
		return s[lo:hi]
	}
	return fmt.Sprintf("…%s… vs …%s…", clip(a), clip(b))
}

// commentedPage is a minimal Build carrying one authored comment. The gate
// must pass it (comments survive a save) and must notice when the comment is
// gone — otherwise the comment comparison above could rot to a no-op.
const commentedPage = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (c *C) Build() {
	c.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	// keep me
	lbl := inputs.NewLabel("lbl", "y")
	c.AddChild(lbl)
}
`

// TestGateNoticesAMissingComment pins the comment half of the gate both ways:
// a commented file passes gateCheck (a save keeps its words), and the
// comparison itself reports a comment the re-emit dropped.
func TestGateNoticesAMissingComment(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()

	with := writeFixture(t, dir, "c.glimmer.go", commentedPage)
	if problems, skipped := gateCheck(with, reg); skipped != "" {
		t.Fatalf("goread refuses the commented fixture: %s", skipped)
	} else {
		for _, p := range problems {
			t.Fatalf("a designer save must keep the comment, got: %s", p)
		}
	}

	without := writeFixture(t, dir, "c2.glimmer.go", strings.Replace(commentedPage, "\t// keep me\n", "", 1))
	want := readComments(t, with)
	got := readComments(t, without)
	problems := missingComments(want, got)
	if len(problems) != 1 || !strings.Contains(problems[0], "// keep me") {
		t.Fatalf("the gate must report the removed comment, got: %v", problems)
	}
	if len(missingComments(got, got)) != 0 {
		t.Fatalf("an unchanged comment set must report nothing, got: %v", missingComments(got, got))
	}
}

// readComments returns the gate's Build comment texts for the file at path.
func readComments(t *testing.T, path string) []string {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n, err := normalizeSource(path, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	return n.comments
}

// nineLossPage repeats a Label setter the designer models as one value, so a
// save keeps the last call and loses the nine before it: a file the designer
// reads whose re-emit loses nine statements.
var nineLossPage = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (c *C) Build() {
	c.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	lbl := inputs.NewLabel("lbl", "y")
` + func() string {
	var b strings.Builder
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&b, "\tlbl.SetEditValue(\"v%d\")\n", i)
	}
	return b.String()
}() + `	c.AddChild(lbl)
}
`

// TestGateReportsEveryLostStatement pins that a file's report carries every
// lost statement on its own line: one header plus nine losses, nothing capped.
func TestGateReportsEveryLostStatement(t *testing.T) {
	path := writeFixture(t, pagesDir(t), "lossy.glimmer.go", nineLossPage)
	const key = "pages/lossy.glimmer.go"
	lines := fileReport(key, path, newRegistry(), nil)
	if len(lines) != 10 {
		t.Fatalf("want a header and nine lost statements, got %d line(s):\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if lines[0] != key+lossHeader {
		t.Fatalf("first line = %q, want %q", lines[0], key+lossHeader)
	}
	for _, l := range lines[1:] {
		if !strings.HasPrefix(l, "Build statement lost: ") || !strings.Contains(l, "SetEditValue") {
			t.Errorf("want a lost SetEditValue statement, got %q", l)
		}
		if strings.Contains(l, "more") {
			t.Errorf("the report must not cap its lines, got %q", l)
		}
	}
}

// refusedPage calls a qualified constructor no catalog entry registers, which
// goread refuses (see goread's TestParseLenient_QualifiedStillErrors).
const refusedPage = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (c *C) Build() {
	w := inputs.NewNoSuchWidgetForTheGate("w")
	c.AddChild(w)
}
`

// TestGateFailsOnARefusedFile pins that a file the designer cannot read fails
// the gate instead of dropping out of it, unless gateExpectedRefusals lists
// it — and that a listed file the designer reads is reported so it comes off.
func TestGateFailsOnARefusedFile(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()
	path := writeFixture(t, dir, "refused.glimmer.go", refusedPage)
	const key = "pages/refused.glimmer.go"

	lines := fileReport(key, path, reg, nil)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], key+": the designer refuses this file: ") {
		t.Fatalf("want one refusal line, got: %q", lines)
	}
	if lines := fileReport(key, path, reg, map[string]string{key: "known"}); len(lines) != 0 {
		t.Fatalf("a listed refusal must report nothing, got: %q", lines)
	}

	readable := writeFixture(t, dir, "c.glimmer.go", commentedPage)
	const readableKey = "pages/c.glimmer.go"
	lines = fileReport(readableKey, readable, reg, map[string]string{readableKey: "stale"})
	if len(lines) != 1 || !strings.Contains(lines[0], "still in gateExpectedRefusals") {
		t.Fatalf("a listed file the designer reads must be reported, got: %q", lines)
	}
}
