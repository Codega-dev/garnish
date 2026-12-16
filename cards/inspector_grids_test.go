package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/windowconfig"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// propRowByKey finds the row keyed key.
func propRowByKey(rows []inputs.PropertyRow, key string) (inputs.PropertyRow, bool) {
	for _, r := range rows {
		if string(r.Key) == key {
			return r, true
		}
	}
	return inputs.PropertyRow{}, false
}

// laidOutAnchor is a widget with real bounds for a popover to anchor on.
func laidOutAnchor() core.Widget {
	a := core.NewBaseWidget("t-anchor")
	a.Layout(render.Rect{X: 10, Y: 10, W: 80, H: 20})
	return a
}

// layOutInspector measures and lays the inspector out at w×h.
func layOutInspector(in *Inspector, w, h int) {
	in.Measure(render.Constraints{MaxW: w, MaxH: h})
	in.Layout(render.Rect{W: w, H: h})
}

// gridRowIDs is every "<grid>-<key>-name" id under the grid gridID.
func gridRowIDs(in *Inspector, gridID string) map[string]bool {
	out := map[string]bool{}
	grid := core.FindByID(in, gridID)
	if grid == nil {
		return out
	}
	walkWidgets(grid, func(w core.Widget) {
		if id := w.Base().ID(); strings.HasPrefix(id, gridID+"-") && strings.HasSuffix(id, "-name") {
			out[id] = true
		}
	})
	return out
}

// wantRowIDs is the name-cell id of every row rows names, under gridID.
func wantRowIDs(gridID string, rows []inputs.PropertyRow) map[string]bool {
	out := map[string]bool{}
	for _, r := range rows {
		out[gridID+"-"+string(r.Key)+"-name"] = true
	}
	return out
}

func sameIDs(t *testing.T, what string, got, want map[string]bool) {
	t.Helper()
	for id := range want {
		if !got[id] {
			t.Errorf("%s: missing %s (have %v)", what, id, got)
		}
	}
	for id := range got {
		if !want[id] {
			t.Errorf("%s: unexpected %s", what, id)
		}
	}
}

// TestInspectorGridsFollowSelection: the Fields grid stamps one row per row
// its source pages, and re-stamps on every selection — several rows, fewer
// rows, then none.
func TestInspectorGridsFollowSelection(t *testing.T) {
	useLightTheme()
	in := NewInspector()

	in.SetSelection(&models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{}})
	layOutInspector(in, 320, 900)
	many := pageProps(in.FieldsSource(), "").Items
	if len(many) < 2 {
		t.Fatalf("Button pages %d Fields rows, want several", len(many))
	}
	sameIDs(t, "Button", gridRowIDs(in, "ip-fields"), wantRowIDs("ip-fields", many))
	if core.FindByID(in, "ip-fields-f:Text-val") == nil {
		t.Error("Button's Text value cell is missing")
	}

	// Spacer pages no Fields row, and Separator's only row is Text; an
	// Accordion pages its Title and IconName rows.
	in.SetSelection(&models.NodeJSON{Type: "Accordion", ID: "c", Props: map[string]interface{}{}})
	layOutInspector(in, 320, 900)
	few := pageProps(in.FieldsSource(), "").Items
	if len(few) == 0 || len(few) >= len(many) {
		t.Fatalf("Accordion pages %d Fields rows, want fewer than Button's %d but at least one", len(few), len(many))
	}
	sameIDs(t, "Accordion", gridRowIDs(in, "ip-fields"), wantRowIDs("ip-fields", few))
	if core.FindByID(in, "ip-fields-f:Text-name") != nil {
		t.Error("Button's Text row outlived the reselection")
	}

	in.SetSelection(nil)
	layOutInspector(in, 320, 900)
	for id := range gridRowIDs(in, "ip-fields") {
		if strings.HasPrefix(id, "ip-fields-f:") {
			t.Errorf("row %s left with no selection", id)
		}
	}
	for _, id := range inspectorGridIDs {
		if w := core.FindByID(in, id); w == nil || w.Base().IsVisible() {
			t.Errorf("%s should be hidden with no selection", id)
		}
	}
}

// TestInspectorFieldEditsWriteProps: a grid edit stores the prop form — a
// string as itself, an enum as its schema option name, a colour as its
// ColorValue string — and a condition's use value writes the condition, not
// the prop.
func TestInspectorFieldEditsWriteProps(t *testing.T) {
	useLightTheme()
	in := NewInspector()
	btn := &models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{}}
	in.SetSelection(btn)

	in.OnPropertyEdited(inputs.PropertyEdited{Key: "f:Text", Field: "Text", Value: "Go"})
	if got := btn.Props["Text"]; got != "Go" {
		t.Errorf("Text = %v, want Go", got)
	}

	var enum inputs.PropertyRow
	for _, r := range in.featuresRows() {
		if r.Kind == inputs.PropertyValue && r.Field.Type == catalog.FieldEnum && len(r.Field.Options) > 1 {
			enum = r
			break
		}
	}
	if enum.Key == "" {
		t.Fatal("Button offers no enum feature row")
	}
	name := strings.TrimPrefix(string(enum.Key), "fe:")
	sf := widgetschemaFieldsFor("Button")[name]
	pick := enum.Field.Options[1].Value
	want, ok := pick.(string)
	if !ok {
		ord, _ := ordinalOf(sf.GoType, pick)
		for _, o := range sf.EnumOptions {
			if int(o.Value) == ord {
				want = o.Name
			}
		}
	}
	in.OnPropertyEdited(inputs.PropertyEdited{Key: enum.Key, Field: name, Value: pick})
	if got := btn.Props[name]; got == nil || got != want {
		t.Errorf("%s = %v, want the option's schema name %q", name, got, want)
	}

	catalog.RegisterVariant(catalog.Variant{Base: "Container", Name: "ShowFillEdit", InspectorFields: []string{"Fill"}})
	t.Cleanup(func() { catalog.UnregisterVariant("Container", "ShowFillEdit") })
	box := &models.NodeJSON{Type: "Container", ID: "c", Props: map[string]interface{}{"VariantName": "ShowFillEdit"}}
	in.SetSelection(box)
	red := theme.TokenColor(theme.ColorError)
	in.OnPropertyEdited(inputs.PropertyEdited{Key: "s:Fill", Field: "Fill", Value: red})
	if got := box.Props["Fill"]; got != red.String() {
		t.Errorf("Fill = %v, want %q", got, red.String())
	}

	cin, doc, _ := condTestInspector(t)
	before, had := doc.FindByID("btn").Props["Enabled"]
	cin.fieldConds().add("Enabled", "fe:Enabled", "true")
	cin.OnPropertyEdited(inputs.PropertyEdited{Key: "fe:Enabled/c0/use", Field: "Enabled", Value: false})
	if rows := doc.ConditionsFor("btn", "Enabled"); len(rows) != 1 || rows[0].Value != "false" {
		t.Errorf("condition = %+v, want its use value false", rows)
	}
	if got, has := doc.FindByID("btn").Props["Enabled"]; has != had || got != before {
		t.Errorf("the condition edit touched the prop: %v -> %v", before, got)
	}
}

// TestInspectorLayoutGridFollowsSelection: the Layout grid stamps the Size
// and Window rows of a MainWidget root, only the horizontal size rows of a
// single-line input, and nothing with no selection.
func TestInspectorLayoutGridFollowsSelection(t *testing.T) {
	useLightTheme()
	dir := t.TempDir()
	if err := windowconfig.Save(dir, windowconfig.WindowConfig{Width: 1600, Height: 900}); err != nil {
		t.Fatal(err)
	}
	in := NewInspector()
	in.WindowDir = dir

	in.SetSelection(&models.NodeJSON{Type: "MainWidget", ID: "root", Props: map[string]interface{}{}})
	in.SetRootSelected(true)
	layOutInspector(in, 320, 900)
	ids := func(keys ...string) map[string]bool {
		out := map[string]bool{}
		for _, k := range keys {
			out["ip-layout-"+k+"-name"] = true
		}
		return out
	}
	sameIDs(t, "MainWidget root", gridRowIDs(in, "ip-layout"), ids("ip-size-hdr", "size:fixedW", "size:fixedH", "size:stretchH",
		"size:stretchV", "ip-window-hdr", "window:width", "window:height", "window:fullscreen"))

	in.SetSelection(&models.NodeJSON{Type: "TextInput", ID: "name", Props: map[string]interface{}{}})
	layOutInspector(in, 320, 900)
	got := gridRowIDs(in, "ip-layout")
	sameIDs(t, "single-line TextInput", got, ids("ip-size-hdr", "size:fixedW", "size:stretchH"))
	for id := range got {
		if strings.HasPrefix(id, "ip-layout-window:") {
			t.Errorf("a TextInput offers window row %s", id)
		}
	}

	in.SetSelection(nil)
	layOutInspector(in, 320, 900)
	if got := gridRowIDs(in, "ip-layout"); len(got) != 0 {
		t.Errorf("layout rows left with no selection: %v", got)
	}
	if w := core.FindByID(in, "ip-layout"); w == nil || w.Base().IsVisible() {
		t.Error("ip-layout should be hidden with no selection")
	}
}

// TestInspectorLayoutEditsRefuseOutOfRange: a column count outside 1..12, a
// non-positive window width and a zero minimum column change nothing and
// fire no change.
func TestInspectorLayoutEditsRefuseOutOfRange(t *testing.T) {
	useLightTheme()
	changes := 0
	in := NewInspector()
	in.SetOnChange(func() { changes++ })

	fixed := &models.NodeJSON{Type: "Container", ID: "g", Props: map[string]interface{}{"layout": "Grid", "cols": 2}}
	in.SetSelection(fixed)
	for _, n := range []int{0, 13} {
		in.OnPropertyEdited(inputs.PropertyEdited{Key: "grid:cols", Value: n})
	}
	if fixed.Props["cols"] != 2 {
		t.Errorf("cols = %v, want 2 kept", fixed.Props["cols"])
	}

	fit := fitGridNode()
	in.SetSelection(fit)
	in.OnPropertyEdited(inputs.PropertyEdited{Key: "grid:minCol", Value: 0.0})
	if fit.Props["minCol"] != "space:55" {
		t.Errorf("minCol = %v, want space:55 kept", fit.Props["minCol"])
	}

	dir := t.TempDir()
	if err := windowconfig.Save(dir, windowconfig.WindowConfig{Width: 1600, Height: 900}); err != nil {
		t.Fatal(err)
	}
	in.WindowDir = dir
	in.SetSelection(&models.NodeJSON{Type: "MainWidget", ID: "root", Props: map[string]interface{}{}})
	in.SetRootSelected(true)
	in.OnPropertyEdited(inputs.PropertyEdited{Key: "window:width", Value: -5})
	if got := windowconfig.Load(dir).Width; got != 1600 {
		t.Errorf("window width = %d, want 1600 kept", got)
	}
	if changes != 0 {
		t.Errorf("refused edits fired %d changes, want none", changes)
	}
}
