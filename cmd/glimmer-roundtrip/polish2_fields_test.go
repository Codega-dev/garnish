package main

import (
	"os"
	"strings"
	"testing"

	"example.com/garnish/app/sourcetrip"
)

// menuOnClickPage carries a func-valued OnClick in a Button Menu: the reader
// cannot model it, so a designer save must carry it verbatim instead of
// deleting the behaviour.
const menuOnClickPage = `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

type Menu struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (menu *Menu) Build() {
	b4 := inputs.NewButton("b4", "Menu2")
	b4.Menu = []menus.MenuItem{{Label: "A", OnClick: func() {}}}
	menu.AddChild(b4)
}
`

// TestMenuOnClickSurvivesARewrite is the file-level half of the
// lossless-or-opaque rule: rewriting with -w semantics leaves the OnClick in
// the file, --explain lists exactly one unparsable-value drop for it, and a
// second rewrite is a fixed point.
func TestMenuOnClickSurvivesARewrite(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()
	path := writeFixture(t, dir, "menu.glimmer.go", menuOnClickPage)

	if err := check(path, reg, true, true); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	rewritten, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rewritten), "OnClick: func() {}") {
		t.Errorf("rewrite deleted the OnClick behaviour:\n%s", rewritten)
	}
	if string(rewritten) != menuOnClickPage {
		t.Errorf("rewrite changed more than nothing:\n--- got ---\n%s\n--- want ---\n%s",
			rewritten, menuOnClickPage)
	}

	drops, err := explainDrops(path, reg)
	if err != nil {
		t.Fatalf("explainDrops: %v", err)
	}
	if len(drops) != 1 {
		t.Fatalf("drops = %+v, want exactly the Menu assign", drops)
	}
	if drops[0].Reason != sourcetrip.DropBadValue {
		t.Errorf("drop reason = %q, want %q (unparsable-value)", drops[0].Reason, sourcetrip.DropBadValue)
	}

	if err := check(path, reg, false, true); err != nil {
		t.Errorf("a rewritten file must round-trip cleanly, got %v", err)
	}
}

// endIconPage spells the retired Button.SetEndIcon setter, which the reader
// renames onto the live EndIconName field.
const endIconPage = `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type EndIcon struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (endIcon *EndIcon) Build() {
	b := inputs.NewButton("b", "Menu")
	b.SetEndIcon("expand_more")
	endIcon.AddChild(b)
}
`

// TestSetEndIconIsModelled pins the SetEndIcon rename: --explain lists
// nothing for it, the canonical rewrite is the b.EndIconName = "x" field
// form, and a second rewrite is a fixed point.
func TestSetEndIconIsModelled(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()
	path := writeFixture(t, dir, "end_icon.glimmer.go", endIconPage)

	drops, err := explainDrops(path, reg)
	if err != nil {
		t.Fatalf("explainDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("a renamed setter must report no drops, got %+v", drops)
	}

	if err := check(path, reg, true, true); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	rewritten, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rewritten), `b.EndIconName = "expand_more"`) {
		t.Errorf("rewrite did not canonicalise to the field form:\n%s", rewritten)
	}
	if strings.Contains(string(rewritten), "SetEndIcon") {
		t.Errorf("rewrite left the retired setter in place:\n%s", rewritten)
	}

	if err := check(path, reg, false, true); err != nil {
		t.Errorf("a rewritten file must round-trip cleanly, got %v", err)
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

// fieldChromePage exercises the accessor pairs the two glimmer plans added:
// a ComboBox with SetErrorText and SetError, a DateField with SetLabel and
// SetRequired, an IconDropdown with SetTooltip, and a TextInput with
// MaxLength and ShowCounter. Every one of them is schema-modelled, so
// --explain lists no drop and the canonical rewrite changes nothing.
const fieldChromePage = `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/datetime"
	"github.com/ricochet2200/glimmer/inputs"
)

type FieldChrome struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (fieldChrome *FieldChrome) Build() {
	cb := inputs.NewComboBox("cb", []string{})
	cb.SetError(true)
	cb.SetErrorText("Pick one")
	fieldChrome.AddChild(cb)
	df := datetime.NewDateField("df")
	df.SetLabel("Due")
	df.SetRequired(true)
	fieldChrome.AddChild(df)
	dd := inputs.NewIconDropdown("dd")
	dd.SetTooltip("Pick an icon")
	fieldChrome.AddChild(dd)
	ti := inputs.NewTextInput("ti")
	ti.MaxLength = 10
	ti.ShowCounter = true
	fieldChrome.AddChild(ti)
}
`

// TestFieldChromeSettersRoundTrip pins the regenerated schema: the new
// accessor pairs parse with no drops and re-emit byte-identically.
func TestFieldChromeSettersRoundTrip(t *testing.T) {
	dir := pagesDir(t)
	reg := newRegistry()
	path := writeFixture(t, dir, "field_chrome.glimmer.go", fieldChromePage)

	drops, err := explainDrops(path, reg)
	if err != nil {
		t.Fatalf("explainDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("field-chrome setters must report no drops, got %+v", drops)
	}

	if err := check(path, reg, true, true); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	rewritten, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(rewritten) != fieldChromePage {
		t.Errorf("a modelled file must re-emit byte-identically:\n--- got ---\n%s\n--- want ---\n%s",
			rewritten, fieldChromePage)
	}
}
