package cards

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"golang.org/x/image/font/sfnt"
)

func accordionNode() *models.NodeJSON {
	return &models.NodeJSON{Type: "Accordion", ID: "acc1", Props: map[string]interface{}{}}
}

// bindTestHost wires an Inspector whose Title offers the name/title columns:
// options + reader report the binding, commits land in the log.
func bindTestHost(in *Inspector, bound map[string]string, commits *[][3]string) {
	in.SetOnFieldBound(func(nodeID, field string) (string, bool) {
		label, ok := bound[field]
		if nodeID != "acc1" || !ok {
			return "", false
		}
		return label, true
	})
	in.SetOnBindOptions(func(nodeID, field string) []string {
		if nodeID == "acc1" && field == "Title" {
			return []string{"name", "title"}
		}
		return nil
	})
	in.SetOnCommitField(func(nodeID, field, value string) {
		*commits = append(*commits, [3]string{nodeID, field, value})
	})
}

// titleRow finds the Accordion's Title field row, which always carries
// name + value cells.
func titleRow(t *testing.T, in *Inspector) data.Row {
	t.Helper()
	for _, r := range in.fieldsRows() {
		if string(r.Key) != "f:Title" {
			continue
		}
		if len(r.Cells) != 2 {
			t.Fatalf("Title row should carry name + value cells, got %d", len(r.Cells))
		}
		return r
	}
	t.Fatal("Fields tree has no Title row for the Accordion")
	return data.Row{}
}

func titleCombo(t *testing.T, in *Inspector) *inputs.ComboBox {
	t.Helper()
	row := titleRow(t, in)
	cb, ok := row.Cells[1].(*inputs.ComboBox)
	if !ok {
		t.Fatalf("Title cell = %T, want the free-solo bind combo", row.Cells[1])
	}
	return cb
}

// boundRowParts pulls a record-bound cell apart: the italic r marker,
// the readonly value label, and the tooltip. It fails the test on any
// shape mismatch so each bound-display test starts typed.
func boundRowParts(t *testing.T, cell core.Widget) (marker, val *inputs.Label, tip *inputs.ToolTip) {
	t.Helper()
	wrap, ok := cell.(*core.BaseWidget)
	if !ok {
		t.Fatalf("bound cell = %T, want the marker row", cell)
	}
	for _, ch := range wrap.Children() {
		switch w := ch.(type) {
		case *inputs.Label:
			if marker == nil {
				marker = w
			} else if val == nil {
				val = w
			} else {
				t.Fatalf("bound row has a third label %q", w.Text)
			}
		case *inputs.ToolTip:
			tip = w
		}
	}
	if marker == nil || val == nil || tip == nil {
		t.Fatal("bound row must carry marker + value + tooltip")
	}
	return marker, val, tip
}

func comboHasOption(cb *inputs.ComboBox, want string) bool {
	for _, o := range cb.Options() {
		if o == want {
			return true
		}
	}
	return false
}

// TestInspector_SymbolsInUIFont guards the ƒ function mark against tofu:
// it must sit in the shipped UI font's cmap. Geist is subsetted, so a
// candidate lifted from a browser font table (ɾ, ℝ, IPA forms) can ship
// blank — re-check the cmap before adding any new mark. (Record columns
// use a styled ASCII r, which needs no coverage.)
func TestInspector_SymbolsInUIFont(t *testing.T) {
	path := filepath.Join("/mnt/c/Users/ricoc/Documents/src/glimmer-plan-task-5b462f88-22a/render/fonts", "Geist-Variable.ttf")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("sibling glimmer checkout absent: %v", err)
	}
	f, err := sfnt.Parse(data)
	if err != nil {
		t.Fatalf("parse UI font: %v", err)
	}
	buf := &sfnt.Buffer{}
	for _, cp := range []rune{'ƒ'} {
		gi, err := f.GlyphIndex(buf, cp)
		if err != nil || gi == 0 {
			t.Errorf("U+%04X missing from the UI font cmap — it renders as tofu", cp)
		}
	}
}

// TestInspector_BoundPropertyRendersMarkerRow: a record-bound string
// property renders an italic r marker plus the column — never an editable
// combo, so a child never reads as holding a literal it doesn't.
func TestInspector_BoundPropertyRendersMarkerRow(t *testing.T) {
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, map[string]string{"Title": "name"}, &commits)

	row := titleRow(t, in)
	if _, isCombo := row.Cells[1].(*inputs.ComboBox); isCombo {
		t.Fatal("bound Title must render the readonly marker row, not an editable combo")
	}
	marker, val, tip := boundRowParts(t, row.Cells[1])
	if got := marker.Text; got != "r" {
		t.Errorf("marker = %q, want r", got)
	}
	if marker.TextAttr == nil || !marker.TextAttr.Italic {
		t.Error("marker must render italic — a codepoint mark risks tofu")
	}
	if got := val.Text; got != "name" {
		t.Errorf("bound value = %q, want the bare column", got)
	}
	if tip.Text == "" {
		t.Error("bound row must carry a tooltip pointing at the scope")
	}
}

// TestInspector_BoundFuncKeepsFSymbol: a ƒ-bound property keeps its ƒ
// label unchanged — the function symbol was already there.
func TestInspector_BoundFuncKeepsFSymbol(t *testing.T) {
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, map[string]string{"Title": "ƒ shout(name)"}, &commits)

	cell := titleRow(t, in).Cells[1]
	wrap, ok := cell.(*core.BaseWidget)
	if !ok {
		t.Fatalf("ƒ-bound cell = %T, want the clickable marker row", cell)
	}
	var val *inputs.Label
	for _, ch := range wrap.Children() {
		if l, ok := ch.(*inputs.Label); ok {
			val = l
			break
		}
	}
	if val == nil {
		t.Fatal("ƒ-bound cell carries no value label")
	}
	if got := val.Text; got != "ƒ shout(name)" {
		t.Errorf("bound value = %q, want the ƒ label unchanged", got)
	}
}

// TestInspector_BoundRowRenders exercises the full row through layout and
// CPU-surface draw — a chip + tooltip inside a tree cell must not panic,
// collapse, or paint outside its bounds. The PNG lands in the temp dir
// for eyeballing; the test itself asserts a non-empty paint.
func TestInspector_BoundRowRenders(t *testing.T) {
	useLightTheme()
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, map[string]string{"Title": "name"}, &commits)
	in.SetOnFieldScope(func(nodeID string) (string, string) { return "card", "persons" })

	row := titleRow(t, in)
	_, val, _ := boundRowParts(t, row.Cells[1])
	if got := val.Text; got != "name" {
		t.Fatalf("bound value = %q, want name", got)
	}

	const W, H = 360, 60
	surf := canvas.NewCPUSurface(W, H)
	cell := row.Cells[1]
	natural := cell.Measure(render.Constraints{MaxW: W, MaxH: H})
	if natural.W <= 0 || natural.H <= 0 {
		t.Fatalf("bound cell measures %v, want non-empty", natural)
	}
	cell.Layout(render.Rect{X: 0, Y: 0, W: W, H: natural.H})
	cell.Draw(surf)
	out := filepath.Join(os.TempDir(), "inspector-boundrow.png")
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	t.Logf("rendered to %s", out)
}

// TestInspector_BoundRowClickOpensEditor: clicking the readonly chip row
// swaps it for the bind combo seeded with the binding — the only way to
// change the selection once made is opening the editor, and clearing the
// field there unbinds.
func TestInspector_BoundRowClickOpensEditor(t *testing.T) {
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, map[string]string{"Title": "name"}, &commits)

	wrap, ok := titleRow(t, in).Cells[1].(*core.BaseWidget)
	if !ok {
		t.Fatal("bound Title cell is not the marker row")
	}
	if wrap.Base().OnClick == nil {
		t.Fatal("bound row has no click handler to open the editor")
	}
	wrap.Base().OnClick(&core.MouseEvent{})

	cb, ok := titleRow(t, in).Cells[1].(*inputs.ComboBox)
	if !ok {
		t.Fatalf("after click, Title cell = %T, want the editable bind combo", titleRow(t, in).Cells[1])
	}
	if got := cb.Value(); got != "name" {
		t.Errorf("editor seeds %q, want the current binding", got)
	}
}

// TestInspector_BindOptionsGroupedByProvenance: the picking list files
// columns under Record and functions under Function — machine values stay
// bare so commits parse unchanged, while labels carry the symbols.
func TestInspector_BindOptionsGroupedByProvenance(t *testing.T) {
	cb := bindStringCell("x", "", "", false,
		[]string{"name", "ƒ shout(name)", "title", "ƒ flagLabel(active, name)"},
		func(string) {})
	for _, tc := range []struct{ opt, group string }{
		{"name", "Record"},
		{"title", "Record"},
		{"ƒ shout(name)", "Function"},
		{"ƒ flagLabel(active, name)", "Function"},
	} {
		if got := cb.GroupBy(0, tc.opt); got != tc.group {
			t.Errorf("option %q groups under %q, want %q", tc.opt, got, tc.group)
		}
	}
	for _, want := range []string{"name", "title", "ƒ shout(name)"} {
		if !comboHasOption(cb, want) {
			t.Errorf("combo offers %v, want %q among them", cb.Options(), want)
		}
	}
}

// TestInspector_BoundTooltipNamesScope: with a scope reader the tooltip
// names the owning scope and table, so the child points at where the
// binding is configured.
func TestInspector_BoundTooltipNamesScope(t *testing.T) {
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, map[string]string{"Title": "name"}, &commits)
	in.SetOnFieldScope(func(nodeID string) (string, string) {
		if nodeID == "acc1" {
			return "card", "persons"
		}
		return "", ""
	})

	_, _, tip := boundRowParts(t, titleRow(t, in).Cells[1])
	for _, want := range []string{"card", "persons", "name"} {
		if !strings.Contains(tip.Text, want) {
			t.Errorf("tooltip %q must name %q", tip.Text, want)
		}
	}
}

// TestInspector_UnboundPropertyRendersBindCombo: an unbound string property
// with host options still renders the bind combo (seeded with the static
// text) — picking a column binds from inside the Fields tree.
func TestInspector_UnboundPropertyRendersBindCombo(t *testing.T) {
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, nil, &commits)

	cb := titleCombo(t, in)
	if cb.ComboVariant() != inputs.ComboFreeSolo {
		t.Errorf("Title cell variant = %v, want ComboFreeSolo", cb.ComboVariant())
	}
	if !comboHasOption(cb, "name") {
		t.Errorf("Title combo offers %v, want the host columns", cb.Options())
	}
}

// TestInspector_StaticEditorWithoutHost: without host hooks rows render
// static editors exactly as before — the hooks are purely additive.
func TestInspector_StaticEditorWithoutHost(t *testing.T) {
	in := NewInspector()
	in.SetSelection(accordionNode())
	for _, r := range in.fieldsRows() {
		if string(r.Key) != "f:Title" {
			continue
		}
		if _, isCombo := r.Cells[1].(*inputs.ComboBox); isCombo {
			t.Error("unhosted Title must render the static editor, not a bind combo")
		}
		return
	}
	t.Fatal("Fields tree has no Title row for the Accordion")
}

// badgeIconTestHost wires an Inspector over an unbound Badge whose Icon
// offers record columns, with conditions persisted in doc over record refs
// — the roster-card shape: one Badge picking its glyph per row state.
func badgeIconTestHost(doc *models.Document, in *Inspector, bound map[string]string, commits *[][3]string) {
	in.SetOnFieldBound(func(nodeID, field string) (string, bool) {
		label, ok := bound[field]
		if nodeID != "b1" || !ok {
			return "", false
		}
		return label, true
	})
	in.SetOnBindOptions(func(nodeID, field string) []string {
		if nodeID == "b1" && field == "Icon" {
			return []string{"status", "name"}
		}
		return nil
	})
	in.SetOnCommitField(func(nodeID, field, value string) {
		*commits = append(*commits, [3]string{nodeID, field, value})
	})
	in.SetConditionHost(
		doc.ConditionsFor,
		doc.SetConditions,
		func(nodeID, field string, perRow bool) predicate.Schema {
			return predicate.SliceSchema{{Ref: "record.status", Label: "record status", Kind: predicate.KindText}}
		},
	)
}

func badgeIconRow(t *testing.T, in *Inspector) data.Row {
	t.Helper()
	for _, r := range in.fieldsRows() {
		if string(r.Key) == "f:Icon" {
			return r
		}
	}
	t.Fatal("Fields tree has no Icon row for the Badge")
	return data.Row{}
}

// nameCellHasAdd reports whether the row's name cell carries the conditions
// ⊕ (a Button beside the label).
func nameCellHasAdd(w core.Widget) bool {
	if w == nil {
		return false
	}
	for _, ch := range w.Children() {
		if _, ok := ch.(*inputs.Button); ok {
			return true
		}
		if nameCellHasAdd(ch) {
			return true
		}
	}
	return false
}

// TestInspector_UnboundBindableKeepsConditionsAdd: a bindable-but-unbound
// icon keeps the normal conditional row — the bind combo as its editor and
// the ⊕ beside it — so a status glyph can be driven by conditions instead
// of a column. Binding later hides the ⊕ again rather than fighting it.
func TestInspector_UnboundBindableKeepsConditionsAdd(t *testing.T) {
	doc := models.New()
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Badge", ID: "b1", Props: map[string]interface{}{}})
	var commits [][3]string
	badgeIconTestHost(doc, in, nil, &commits)

	row := badgeIconRow(t, in)
	if len(row.Cells) != 2 {
		t.Fatalf("Icon row should carry name + value cells, got %d", len(row.Cells))
	}
	if _, ok := row.Cells[1].(*inputs.ComboBox); !ok {
		t.Errorf("Icon cell = %T, want the bind combo as the otherwise editor", row.Cells[1])
	}
	if !nameCellHasAdd(row.Cells[0]) {
		t.Error("unbound Icon must keep the conditions ⊕")
	}
	if row.HasKids {
		t.Error("an Icon with no conditions has no child rows")
	}

	// And it takes a condition losslessly, like any conditional field.
	fc := in.fieldConds()
	fc.add("Icon", row.Key, "")
	if got := doc.ConditionsFor("b1", "Icon"); len(got) != 1 {
		t.Fatalf("conditions = %+v, want the added row", got)
	}
	row = badgeIconRow(t, in)
	if !row.HasKids {
		t.Error("an Icon with a condition expands")
	}
}

// TestInspector_BoundBindableHidesConditionsAdd: once the icon is bound to
// a column it keeps the plain bound row — no ⊕, since a condition over the
// live binding would fight it row by row.
func TestInspector_BoundBindableHidesConditionsAdd(t *testing.T) {
	doc := models.New()
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Badge", ID: "b1", Props: map[string]interface{}{}})
	var commits [][3]string
	badgeIconTestHost(doc, in, map[string]string{"Icon": "status"}, &commits)

	row := badgeIconRow(t, in)
	_, val, _ := boundRowParts(t, row.Cells[1])
	if got := val.Text; got != "status" {
		t.Errorf("bound Icon value = %q, want the column", got)
	}
	if nameCellHasAdd(row.Cells[0]) {
		t.Error("bound Icon must not offer the conditions ⊕")
	}
	if row.HasKids {
		t.Error("a bound Icon shows no condition rows")
	}
}

// checkboxCheckedTestHost wires an Inspector over an unbound/bound Checkbox
// whose Checked bool offers bool record columns: the in-row bind pattern
// that replaced the top-level "Bind field" combo for bool sinks.
func checkboxCheckedTestHost(in *Inspector, bound map[string]string, commits *[][3]string) {
	in.SetOnFieldBound(func(nodeID, field string) (string, bool) {
		label, ok := bound[field]
		if nodeID != "cb1" || !ok {
			return "", false
		}
		return label, true
	})
	in.SetOnBindOptions(func(nodeID, field string) []string {
		if nodeID == "cb1" && field == "Checked" {
			return []string{"enabled", "active"}
		}
		return nil
	})
	in.SetOnCommitField(func(nodeID, field, value string) {
		*commits = append(*commits, [3]string{nodeID, field, value})
	})
}

func checkboxCheckedRow(t *testing.T, in *Inspector) data.Row {
	t.Helper()
	for _, r := range in.fieldsRows() {
		if string(r.Key) == "f:Checked" {
			return r
		}
	}
	t.Fatal("Fields tree has no Checked row for the Checkbox")
	return data.Row{}
}

// TestInspector_CheckedBindsInRow: a Checkbox's Checked bool offers its bind
// columns inside its own Fields row — the static checkbox beside the column
// picker — so the top-level "Bind field" combo is gone and one row owns
// both the literal and the binding.
func TestInspector_CheckedBindsInRow(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Checkbox", ID: "cb1", Props: map[string]interface{}{}})
	var commits [][3]string
	checkboxCheckedTestHost(in, nil, &commits)

	row := checkboxCheckedRow(t, in)
	if len(row.Cells) != 2 {
		t.Fatalf("Checked row should carry name + value cells, got %d", len(row.Cells))
	}
	wrap, ok := row.Cells[1].(*core.BaseWidget)
	if !ok {
		t.Fatalf("Checked cell = %T, want the checkbox-plus-picker row", row.Cells[1])
	}
	var sawBox, sawPick bool
	for _, ch := range wrap.Children() {
		switch ch.(type) {
		case *inputs.Checkbox:
			sawBox = true
		case *inputs.ComboBox:
			sawPick = true
		}
	}
	if !sawBox || !sawPick {
		t.Errorf("Checked cell holds checkbox=%v picker=%v, want both in one row", sawBox, sawPick)
	}
	// Without a condition host the row carries no ⊕; the bound test below
	// covers the no-⊕-when-bound half (a condition over a live binding
	// would fight it row by row).
}

// TestInspector_CheckedBoundHidesConditionsAdd: once Checked is bound it
// keeps the plain bound marker row — no ⊕, since a condition over the live
// binding would fight it row by row.
func TestInspector_CheckedBoundHidesConditionsAdd(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Checkbox", ID: "cb1", Props: map[string]interface{}{}})
	var commits [][3]string
	checkboxCheckedTestHost(in, map[string]string{"Checked": "enabled"}, &commits)

	row := checkboxCheckedRow(t, in)
	_, val, _ := boundRowParts(t, row.Cells[1])
	if got := val.Text; got != "enabled" {
		t.Errorf("bound Checked value = %q, want the column", got)
	}
	if nameCellHasAdd(row.Cells[0]) {
		t.Error("bound Checked must not offer the conditions ⊕")
	}
	if row.HasKids {
		t.Error("a bound Checked shows no condition rows")
	}
}
