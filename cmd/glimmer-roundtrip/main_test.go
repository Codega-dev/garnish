package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"
)

// pagesDir makes a temp directory whose base name is a legal Go identifier, so
// PackageNameFor derives "pages" from it rather than falling back to "main" —
// otherwise every fixture would report drift on its package clause alone and
// the test would pass for the wrong reason.
func pagesDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pages")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newRegistry() *catalog.Registry {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	return reg
}

func writeFixture(t *testing.T, dir, name, src string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// driftingPage spells its layout gap as a bare 8, which is what an older
// emitter wrote before spacing became a token multiple. It parses, it renders,
// and the designer would write it differently — the definition of drift.
const driftingPage = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (thing *Thing) Build() {
	thing.SetLayout(layout.NewVerticalLayout(8))
	Button1 := inputs.NewButton("Button1", "Go")
	thing.AddChild(Button1)
}
`

// unreadablePage leaves the grammar goread accepts. It is valid Go — the
// compiler is no help here, which is the whole reason this command exists.
const unreadablePage = `package pages

func (broken *Broken) Build() {
	for i := 0; i < 3; i++ {
		_ = i
	}
}
`

// TestCheckClassifiesDriftApartFromUnreadable pins the exit-code split. The two
// failures need different reactions from a caller: drift is rewritable (-w
// settles it), while a file goread cannot read is not — running -w on it would
// write an empty Build over whatever the file actually said.
func TestCheckClassifiesDriftApartFromUnreadable(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()

	drifted := writeFixture(t, dir, "thing.glimmer.go", driftingPage)
	err := check(drifted, reg, false, true)
	if !errors.Is(err, errDrift) {
		t.Fatalf("a drifting file must report errDrift (exit %d), got %v", exitDrift, err)
	}

	broken := writeFixture(t, dir, "broken.glimmer.go", unreadablePage)
	err = check(broken, reg, false, true)
	if err == nil {
		t.Fatal("a file goread cannot read must fail")
	}
	if errors.Is(err, errDrift) {
		t.Errorf("an unreadable file must NOT be classified as drift (exit %d, not %d): %v",
			exitBroken, exitDrift, err)
	}
	if !strings.Contains(err.Error(), "parse") {
		t.Errorf("the error should say the parse failed, got %v", err)
	}
}

// TestCanonicalFormIsAFixedPoint is the property that makes -w safe to run
// twice and makes "drift" a meaningful word: rewriting a file must settle it,
// not move it somewhere else that also drifts.
func TestCanonicalFormIsAFixedPoint(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()
	path := writeFixture(t, dir, "thing.glimmer.go", driftingPage)

	if err := check(path, reg, true, true); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	rewritten, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(rewritten) == driftingPage {
		t.Fatal("-w reported success but did not change the file — the fixture no longer drifts")
	}
	if err := check(path, reg, false, true); err != nil {
		t.Errorf("a rewritten file must round-trip cleanly, got %v", err)
	}
	// Twice, because a rewrite that oscillates between two forms would still
	// pass a single re-check on the first of them.
	if err := check(path, reg, true, true); err != nil {
		t.Errorf("second rewrite: %v", err)
	}
	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(rewritten) {
		t.Errorf("rewriting twice produced two different files:\n--- first ---\n%s\n--- second ---\n%s",
			rewritten, again)
	}
}

// lossyPage carries a setter the parse drops: an unknown field assign on an
// otherwise canonical file. It compiles and renders — and a designer save
// would delete the line.
const lossyPage = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (lossy *Lossy) Build() {
	lossy.SetLayout(layout.NewVerticalLayout(0))
	Button1 := inputs.NewButton("Button1", "Go")
	Button1.Bogus = true
	lossy.AddChild(Button1)
}
`

// TestExplainDropsNamesWhatASaveWouldDelete pins the --explain contract: the
// lossy fixture reports exactly one drop (the unknown field, with its line),
// while the drifting-but-lossless fixture reports none — drift and loss are
// different failures and the tool must not conflate them.
func TestExplainDropsNamesWhatASaveWouldDelete(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()

	lossy := writeFixture(t, dir, "lossy.glimmer.go", lossyPage)
	drops, err := explainDrops(lossy, reg)
	if err != nil {
		t.Fatalf("explainDrops: %v", err)
	}
	if len(drops) != 1 {
		t.Fatalf("drops = %+v, want exactly the Bogus assign", drops)
	}
	if drops[0].Reason != sourcetrip.DropUnknownField {
		t.Errorf("drop reason = %q, want %q", drops[0].Reason, sourcetrip.DropUnknownField)
	}
	if drops[0].Pos.Line != 11 {
		t.Errorf("drop line = %d, want 11 (the Bogus assign)", drops[0].Pos.Line)
	}

	drifted := writeFixture(t, dir, "thing.glimmer.go", driftingPage)
	drops, err = explainDrops(drifted, reg)
	if err != nil {
		t.Fatalf("explainDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Errorf("a merely drifting file must report no drops, got %+v", drops)
	}
}

// TestPackageNameForMatchesTheDeletedCopy is the regression for removing this
// command's hand-copy of gowrite's packageNameFor. The copy existed because the
// original was unexported; it since gained an exported form, and the copy was
// deleted. The two must agree for exactly the inputs the copy handled, or every
// file reports drift on its package clause.
func TestPackageNameForMatchesTheDeletedCopy(t *testing.T) {
	cases := []struct{ path, want string }{
		{filepath.Join("a", "pages", "x.glimmer.go"), "pages"},
		{filepath.Join("a", "widgets", "x.glimmer.go"), "widgets"},
		{filepath.Join("a", "my-pkg", "x.glimmer.go"), "mypkg"},    // hyphens stripped
		{filepath.Join("a", "my.pkg", "x.glimmer.go"), "mypkg"},    // dots stripped
		{filepath.Join("a", "1bad", "x.glimmer.go"), "main"},       // leading digit
		{filepath.Join("a", "with space", "x.glimmer.go"), "main"}, // not an identifier
		{"x.glimmer.go", "main"},                                   // no directory at all
	}
	for _, tc := range cases {
		if got := gowrite.PackageNameFor(tc.path); got != tc.want {
			t.Errorf("PackageNameFor(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

// TestCollectFindsOnlyGlimmerFiles keeps the walk honest: a sibling .go file is
// the widget's hand-written half and re-emitting it would destroy it.
func TestCollectFindsOnlyGlimmerFiles(t *testing.T) {
	dir := pagesDir(t)
	writeFixture(t, dir, "thing.glimmer.go", driftingPage)
	writeFixture(t, dir, "thing.go", "package pages\n\ntype Thing struct{}\n")
	writeFixture(t, dir, "thing_test.go", "package pages\n")

	got, err := collect([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || filepath.Base(got[0]) != "thing.glimmer.go" {
		t.Fatalf("collect walked to %v, want only the .glimmer.go file", got)
	}
}
