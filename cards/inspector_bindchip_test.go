package cards

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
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

// titleRow finds the Accordion's Title field row.
func titleRow(t *testing.T, in *Inspector) inputs.PropertyRow {
	t.Helper()
	r, ok := propRowByKey(in.fieldsRows(), "f:Title")
	if !ok {
		t.Fatal("Fields grid has no Title row for the Accordion")
	}
	return r
}

// titleCombo opens the Title row's bind editor through its bind action and
// returns the editor's combo.
func titleCombo(t *testing.T, in *Inspector) *inputs.ComboBox {
	t.Helper()
	in.OnPropertyAction(inputs.PropertyActionEvent{Key: "f:Title", Action: inspectorBindAction, Anchor: laidOutAnchor()})
	if in.bindPopover == nil {
		t.Fatal("the bind action opened no bind editor")
	}
	cb := findComboIn(in.bindPopover)
	if cb == nil {
		t.Fatal("the bind editor holds no combo")
	}
	return cb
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
// property is a command row reading the column — never an editable value, so
// a child never reads as holding a literal it doesn't. (The owner decided the
// bound row is a command row whose Note is the bound label; the italic r
// marker is gone.)
func TestInspector_BoundPropertyRendersMarkerRow(t *testing.T) {
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, map[string]string{"Title": "name"}, &commits)

	row := titleRow(t, in)
	if row.Kind != inputs.PropertyCommand {
		t.Fatalf("bound Title kind = %v, want a command row", row.Kind)
	}
	if row.Note != "name" {
		t.Errorf("bound value = %q, want the bare column", row.Note)
	}
	if slices.Contains(row.Actions, inspectorBindAction) {
		t.Error("a bound row opens its editor by click, not a bind action")
	}
	if row.Field.Doc == "" {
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

	if got := titleRow(t, in).Note; got != "ƒ shout(name)" {
		t.Errorf("bound value = %q, want the ƒ label unchanged", got)
	}
}

// TestInspector_BoundRowRenders exercises the full grid through layout and
// CPU-surface draw — the bound command row must not panic, collapse, or
// paint outside its bounds. The PNG lands in the temp dir for eyeballing.
func TestInspector_BoundRowRenders(t *testing.T) {
	useLightTheme()
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, map[string]string{"Title": "name"}, &commits)
	in.SetOnFieldScope(func(nodeID string) (string, string) { return "card", "persons" })
	in.reloadSources()

	const W, H = 360, 800
	in.Measure(render.Constraints{MaxW: W, MaxH: H})
	in.Layout(render.Rect{W: W, H: H})
	btn, ok := core.FindByID(in, "ip-fields-f:Title-val").(*inputs.Button)
	if !ok {
		t.Fatalf("bound Title value cell = %T, want the command button", core.FindByID(in, "ip-fields-f:Title-val"))
	}
	if btn.Text != "name" {
		t.Errorf("bound value = %q, want name", btn.Text)
	}
	if b := btn.Bounds(); b.W <= 0 || b.H <= 0 {
		t.Errorf("bound Title button bounds %v, want non-empty", b)
	}
	grid := core.FindByID(in, "ip-fields")
	gb := grid.Base().Bounds()
	surf := canvas.NewCPUSurface(W, max(gb.Y+gb.H, 1))
	grid.Draw(surf)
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

// TestInspector_BoundRowClickOpensEditor: clicking the bound command row
// opens the bind editor seeded with the binding — the only way to change the
// selection once made, and clearing the field there unbinds.
func TestInspector_BoundRowClickOpensEditor(t *testing.T) {
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, map[string]string{"Title": "name"}, &commits)

	in.OnPropertyActivated(inputs.PropertyActivated{Key: "f:Title", Anchor: laidOutAnchor()})
	if in.bindPopover == nil {
		t.Fatal("activating the bound row opened no editor")
	}
	cb := findComboIn(in.bindPopover)
	if cb == nil {
		t.Fatal("the bind editor holds no combo")
	}
	if cb.ComboVariant() != inputs.ComboFreeSolo {
		t.Errorf("editor combo variant = %v, want ComboFreeSolo", cb.ComboVariant())
	}
	if got := cb.Value(); got != "name" {
		t.Errorf("editor seeds %q, want the current binding", got)
	}
}

// TestInspector_BindOptionsGroupedByProvenance: the picking list files
// columns under Record and functions under Function — machine values stay
// bare so commits parse unchanged, while labels carry the symbols.
func TestInspector_BindOptionsGroupedByProvenance(t *testing.T) {
	card := NewInspectorBindPopover()
	card.ShowText("", "", false,
		[]string{"name", "ƒ shout(name)", "title", "ƒ flagLabel(active, name)"})
	cb, _ := core.FindByID(card, "ip-bind-text").(*inputs.ComboBox)
	if cb == nil {
		t.Fatal("the bind editor holds no ip-bind-text combo")
	}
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

	tip := titleRow(t, in).Field.Doc
	for _, want := range []string{"card", "persons", "name"} {
		if !strings.Contains(tip, want) {
			t.Errorf("tooltip %q must name %q", tip, want)
		}
	}
}

// TestInspector_UnboundPropertyRendersBindCombo: an unbound string property
// with host options carries the bind action, and its editor is the bind
// combo — picking a column binds from inside the Fields grid.
func TestInspector_UnboundPropertyRendersBindCombo(t *testing.T) {
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, nil, &commits)

	if row := titleRow(t, in); !slices.Contains(row.Actions, inspectorBindAction) {
		t.Errorf("unbound bindable Title actions = %v, want bind", row.Actions)
	}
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
	row := titleRow(t, in)
	if row.Kind != inputs.PropertyValue {
		t.Errorf("unhosted Title kind = %v, want a value row", row.Kind)
	}
	if slices.Contains(row.Actions, inspectorBindAction) {
		t.Error("unhosted Title must not offer the bind action")
	}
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

func badgeIconRow(t *testing.T, in *Inspector) inputs.PropertyRow {
	t.Helper()
	r, ok := propRowByKey(in.fieldsRows(), "f:Icon")
	if !ok {
		t.Fatal("Fields grid has no Icon row for the Badge")
	}
	return r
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
	if !slices.Contains(row.Actions, inspectorBindAction) {
		t.Errorf("Icon actions = %v, want bind", row.Actions)
	}
	if !slices.Contains(row.Actions, condActionAdd) {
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
	if row.Kind != inputs.PropertyCommand {
		t.Errorf("bound Icon kind = %v, want a command row", row.Kind)
	}
	if got := row.Note; got != "status" {
		t.Errorf("bound Icon value = %q, want the column", got)
	}
	if slices.Contains(row.Actions, condActionAdd) {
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

func checkboxCheckedRow(t *testing.T, in *Inspector) inputs.PropertyRow {
	t.Helper()
	r, ok := propRowByKey(in.fieldsRows(), "f:Checked")
	if !ok {
		t.Fatal("Fields grid has no Checked row for the Checkbox")
	}
	return r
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
	if row.Kind != inputs.PropertyValue || row.Field.Type != catalog.FieldBool {
		t.Fatalf("Checked row = %v %v, want a bool value row", row.Kind, row.Field.Type)
	}
	if !slices.Contains(row.Actions, inspectorBindAction) {
		t.Fatalf("Checked actions = %v, want bind", row.Actions)
	}
	in.OnPropertyAction(inputs.PropertyActionEvent{Key: row.Key, Action: inspectorBindAction, Anchor: laidOutAnchor()})
	if in.bindPopover == nil {
		t.Fatal("the bind action opened no editor")
	}
	var sawBox, sawPick bool
	walkWidgets(in.bindPopover, func(w core.Widget) {
		switch w.(type) {
		case *inputs.Checkbox:
			sawBox = true
		case *inputs.ComboBox:
			sawPick = true
		}
	})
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
	if row.Kind != inputs.PropertyCommand {
		t.Errorf("bound Checked kind = %v, want a command row", row.Kind)
	}
	if got := row.Note; got != "enabled" {
		t.Errorf("bound Checked value = %q, want the column", got)
	}
	if slices.Contains(row.Actions, condActionAdd) {
		t.Error("bound Checked must not offer the conditions ⊕")
	}
	if row.HasKids {
		t.Error("a bound Checked shows no condition rows")
	}
}
