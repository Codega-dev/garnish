package sourcetrip_test

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/sourcetrip"
)

// menuProbeDir makes a temp directory whose base name is a legal Go
// identifier, so gowrite derives "pages" as the package name from it rather
// than falling back to "main" — otherwise every fixture would drift on its
// package clause alone.
func menuProbeDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pages")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// roundTripMenu parses src (a full .glimmer.go page building one Button with
// a Menu assign) through the same entry point --explain uses and re-emits
// it, returning the drops and the re-emitted bytes. The caller asserts the
// drop contract and byte-identity.
func roundTripMenu(t *testing.T, src string) ([]sourcetrip.Drop, string) {
	t.Helper()
	dir := menuProbeDir(t)
	path := filepath.Join(dir, "probe.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	doc, drops, err := goread.ParseSourceWithDrops(path, []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	out, err := gowrite.Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	return drops, string(out)
}

const menuProbeHead = `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

type Probe struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
`

// TestMenuLiteralWithFuncValueIsCarriedNotDropped pins the lossless-or-opaque
// rule for slice-of-struct literals: a Menu element carrying a func-valued
// OnClick cannot be read back completely, so the whole statement is carried
// verbatim (reported once as DropBadValue) instead of being rebuilt as a
// narrower literal that deletes the behaviour.
func TestMenuLiteralWithFuncValueIsCarriedNotDropped(t *testing.T) {
	const src = menuProbeHead + `func (probe *Probe) Build() {
	b4 := inputs.NewButton("b4", "Menu2")
	b4.Menu = []menus.MenuItem{{Label: "A", OnClick: func() {}}}
	probe.AddChild(b4)
}
`
	drops, out := roundTripMenu(t, src)
	if len(drops) != 1 {
		t.Fatalf("drops = %+v, want exactly the Menu assign", drops)
	}
	if drops[0].Reason != sourcetrip.DropBadValue {
		t.Errorf("drop reason = %q, want %q", drops[0].Reason, sourcetrip.DropBadValue)
	}
	if out != src {
		t.Errorf("a carried Menu must re-emit byte-identically.\ngot:\n%s\nwant:\n%s", out, src)
	}
}

// TestMenuLiteralOfLabelsStillModelled pins the other half of the rule: a
// Menu of labels, a separator {} and an icon name parses into a
// three-element prop and re-emits identically — fully modellable literals
// keep the field form, not the carried form.
func TestMenuLiteralOfLabelsStillModelled(t *testing.T) {
	const src = menuProbeHead + `func (probe *Probe) Build() {
	b4 := inputs.NewButton("b4", "Menu2")
	b4.Menu = []menus.MenuItem{{Label: "A"}, {}, {Label: "C", IconName: "star"}}
	probe.AddChild(b4)
}
`
	dir := menuProbeDir(t)
	path := filepath.Join(dir, "probe.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	doc, drops, err := goread.ParseSourceWithDrops(path, []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("a modellable Menu must report no drops, got %+v", drops)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	items, _ := doc.Root.Children[0].Props["Menu"].([]interface{})
	if len(items) != 3 {
		t.Fatalf("Menu prop = %#v, want a three-element prop", doc.Root.Children[0].Props["Menu"])
	}
	out, err := gowrite.Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	if string(out) != src {
		t.Errorf("a modelled Menu must re-emit byte-identically.\ngot:\n%s\nwant:\n%s", out, src)
	}
}

// TestMenuLiteralWithUnknownKeyIsCarried pins the unknown-key case: a Menu
// element key the schema does not know fails the whole literal, so the
// statement is carried verbatim (reported once as DropBadValue) rather than
// silently dropping the key.
func TestMenuLiteralWithUnknownKeyIsCarried(t *testing.T) {
	const src = menuProbeHead + `func (probe *Probe) Build() {
	b4 := inputs.NewButton("b4", "Menu2")
	b4.Menu = []menus.MenuItem{{Label: "A", Bogus: 1}}
	probe.AddChild(b4)
}
`
	drops, out := roundTripMenu(t, src)
	if len(drops) != 1 {
		t.Fatalf("drops = %+v, want exactly the Menu assign", drops)
	}
	if drops[0].Reason != sourcetrip.DropBadValue {
		t.Errorf("drop reason = %q, want %q", drops[0].Reason, sourcetrip.DropBadValue)
	}
	if out != src {
		t.Errorf("a carried Menu must re-emit byte-identically.\ngot:\n%s\nwant:\n%s", out, src)
	}
}
