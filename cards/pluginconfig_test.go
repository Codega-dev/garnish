package cards

import (
	"testing"

	"example.com/garnish/app/server/pluginadmin"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestPluginScalarKind_MapsWireTypes pins the vocabulary the form shares
// with the inspector dispatch: every plugin wire type has an editor, and
// unknown types render read-only instead of failing.
func TestPluginScalarKind_MapsWireTypes(t *testing.T) {
	for _, wire := range []string{"string", "bool", "int", "float", "enum", "secret"} {
		if _, ok := pluginScalarKind(wire); !ok {
			t.Errorf("wire type %q has no editor", wire)
		}
	}
	if _, ok := pluginScalarKind("color"); ok {
		t.Error("widget-only type color claimed an editor")
	}
}

func configTestFields() []pluginadmin.PluginConfigField {
	return []pluginadmin.PluginConfigField{
		{Name: "MODEL_DIR", Label: "Model directory", Type: "string", Required: true, RestartRequired: true, Doc: "Where the weights live."},
		{Name: "CONCURRENCY", Label: "Concurrency", Type: "int", Default: 1},
		{Name: "THRESHOLD", Label: "Threshold", Type: "float", Default: 0.5},
		{Name: "VERBOSE", Label: "Verbose", Type: "bool", Doc: "Chatty logging."},
		{Name: "BACKEND", Label: "Backend", Type: "enum", Options: []string{"server", "git"}, Default: "server"},
		{Name: "API_KEY", Label: "API key", Type: "secret", Doc: "Never leaves the plugin process."},
		{Name: "DRIVERS", Label: "Drivers", Type: "string", Format: "csv", RestartRequired: true, Doc: "Comma-separated drivers to enable."},
		{Name: "TINT", Label: "Tint", Type: "color"},
	}
}

// TestPluginConfig_EditsStayPending is the form's core contract: editors
// seed from the describe snapshot, edits accumulate in pending (never
// straight into values), secrets are never seeded, and Save ships only
// the pending edits.
func layoutConfig(c *PluginConfig) {
	c.Measure(render.Constraints{MaxW: 800, MaxH: 4000})
	c.Layout(render.Rect{W: 800, H: 1200})
}

func TestPluginConfig_EditsStayPending(t *testing.T) {
	c := NewPluginConfig("cfg-test")
	c.SetSchema(configTestFields(),
		map[string]any{"MODEL_DIR": "/models", "CONCURRENCY": float64(2), "BACKEND": "git"},
		map[string]bool{"API_KEY": true}, true)
	layoutConfig(c)

	// String editor seeds from values.
	str, _ := core.FindByID(c, "cfg-test-grid-MODEL_DIR-val").(*inputs.TextInput)
	if str == nil {
		t.Fatal("string editor missing")
	}
	if str.Text() != "/models" {
		t.Errorf("string seeds %q, want /models", str.Text())
	}
	// Secret editor is never seeded, even though a value is set.
	sec, _ := core.FindByID(c, "cfg-test-grid-API_KEY-val").(*inputs.TextInput)
	if sec == nil {
		t.Fatal("secret editor missing")
	}
	if sec.Text() != "" {
		t.Errorf("secret seeded %q — values must never echo", sec.Text())
	}
	// Enum editor exists; unknown type falls back to a read-only label.
	if _, ok := core.FindByID(c, "cfg-test-grid-BACKEND-val").(*inputs.ComboBox); !ok {
		t.Error("enum editor missing")
	}
	if _, ok := core.FindByID(c, "cfg-test-grid-TINT-val").(*inputs.Label); !ok {
		t.Error("unknown type should render read-only")
	}

	// Typing accumulates pending without touching values.
	str.SetText("/new")
	if c.pending["MODEL_DIR"] != "/new" {
		t.Errorf("pending = %v, want the edit", c.pending)
	}
	if c.values["MODEL_DIR"] != "/models" {
		t.Errorf("values mutated to %v before save", c.values["MODEL_DIR"])
	}

	var shipped map[string]any
	c.SetOnSave(func(p map[string]any) { shipped = p })
	save, _ := core.FindByID(c, "cfg-test-save").(*inputs.Button)
	if save == nil {
		t.Fatal("save button missing")
	}
	save.TriggerClick()
	if len(shipped) != 1 || shipped["MODEL_DIR"] != "/new" {
		t.Errorf("shipped = %v, want only the pending edit", shipped)
	}
}

// TestPluginConfig_RowsCarryDocAndTitle pins the on-input mapping:
// the grid names rows from the field title text and carries the doc as
// the name cell tooltip; secret rows keep their set/unset phrasing; the
// number editors are seeded and right-aligned.
func TestPluginConfig_RowsCarryDocAndTitle(t *testing.T) {
	c := NewPluginConfig("cfg-hint")
	c.SetSchema(configTestFields(),
		map[string]any{"MODEL_DIR": "/models", "BACKEND": "git"},
		map[string]bool{"API_KEY": true}, true)
	layoutConfig(c)

	name, _ := core.FindByID(c, "cfg-hint-grid-MODEL_DIR-name").(*inputs.Label)
	if name == nil {
		t.Fatal("name cell missing")
	}
	wantName := "Model directory * (restart to apply)"
	if name.Text != wantName {
		t.Errorf("name = %q, want %q", name.Text, wantName)
	}
	// Doc rides the name cell tooltip (declared by the grid). Verify the row spec carries it.
	var modelRow inputs.PropertyRow
	c.grid.Source().Page("", 0, 0, func(page data.Page[inputs.PropertyRow], err error) {
		if err != nil {
			return
		}
		for _, r := range page.Items {
			if string(r.Key) == "MODEL_DIR" {
				modelRow = r
				break
			}
		}
	})
	if modelRow.Field.Doc != "Where the weights live. (restart to apply)" {
		t.Errorf("doc = %q, want helper text", modelRow.Field.Doc)
	}

	str, _ := core.FindByID(c, "cfg-hint-grid-MODEL_DIR-val").(*inputs.TextInput)
	if str == nil || str.Text() != "/models" {
		t.Fatalf("string editor missing or not seeded: %v", str)
	}
	num, _ := core.FindByID(c, "cfg-hint-grid-CONCURRENCY-val").(*inputs.TextInput)
	if num == nil || num.Text() != "1" {
		t.Fatalf("int editor missing or not seeded: %v %q", num, func() string {
			if num == nil {
				return ""
			}
			return num.Text()
		}())
	}
	if num.Align != inputs.TextAlignRight {
		t.Errorf("int align = %v, want right", num.Align)
	}
	flt, _ := core.FindByID(c, "cfg-hint-grid-THRESHOLD-val").(*inputs.TextInput)
	if flt == nil || flt.Text() != "0.5" {
		t.Fatalf("float editor missing or not seeded: %v", flt)
	}
	if flt.Align != inputs.TextAlignRight {
		t.Errorf("float align = %v, want right", flt.Align)
	}

	cb, _ := core.FindByID(c, "cfg-hint-grid-BACKEND-val").(*inputs.ComboBox)
	if cb == nil {
		t.Fatal("enum editor missing")
	}
	if cb.Selected != 1 {
		t.Errorf("enum selected index = %d, want 1 (git)", cb.Selected)
	}

	box, _ := core.FindByID(c, "cfg-hint-grid-VERBOSE-val").(*inputs.Checkbox)
	if box == nil {
		t.Fatal("bool editor missing")
	}
	_ = box

	sec, _ := core.FindByID(c, "cfg-hint-grid-API_KEY-val").(*inputs.TextInput)
	if sec == nil {
		t.Fatal("secret editor missing")
	}
	if sec.Text() != "" {
		t.Errorf("secret seeded %q", sec.Text())
	}
	if sec.Placeholder() != "configured — blank keeps current" {
		t.Errorf("secret placeholder = %q", sec.Placeholder())
	}
}

// TestScalarEditor_InspectorBoolsStayUnlabeled: the shared dispatch names
// a bool box only when the caller supplies a label — the inspector passes
// none (its label column names the row) and must not gain box captions.
func TestScalarEditor_InspectorBoolsStayUnlabeled(t *testing.T) {
	w := scalarEditor("ip-bool", ScalarField{Name: "Flag", Kind: ScalarBool}, true, 0, func(any) {})
	box, ok := w.(*inputs.Checkbox)
	if !ok {
		t.Fatal("bool branch did not build a checkbox")
	}
	if len(box.Options) != 1 || box.Options[0] != "" {
		t.Errorf("unlabeled bool options = %v, want the inspector's blank box", box.Options)
	}
}

// TestPluginConfig_MarkSavedAppliesResponse pins the post-save state: the
// redacted response becomes current, pending clears, and the editors
// re-seed around the new values.
func TestPluginConfig_MarkSavedAppliesResponse(t *testing.T) {
	c := NewPluginConfig("cfg-saved")
	c.SetSchema(configTestFields(), map[string]any{"MODEL_DIR": "/old"}, nil, true)
	layoutConfig(c)
	if str, _ := core.FindByID(c, "cfg-saved-grid-MODEL_DIR-val").(*inputs.TextInput); str != nil {
		str.SetText("/new")
	}
	c.MarkSaved(pluginadmin.PluginConfigResult{
		Values: map[string]any{"MODEL_DIR": "/new"}, SecretsSet: map[string]bool{},
	})
	layoutConfig(c)
	if len(c.pending) != 0 {
		t.Errorf("pending not cleared: %v", c.pending)
	}
	str, _ := core.FindByID(c, "cfg-saved-grid-MODEL_DIR-val").(*inputs.TextInput)
	if str == nil || str.Text() != "/new" {
		t.Errorf("editor not re-seeded around saved values")
	}
}

// TestPluginConfig_OfflineIsReadOnly: a cached (offline) form shows values
// as labels with no save button — no dead controls.
func TestPluginConfig_OfflineIsReadOnly(t *testing.T) {
	c := NewPluginConfig("cfg-off")
	c.SetSchema(configTestFields(), map[string]any{"MODEL_DIR": "/models"}, map[string]bool{"API_KEY": true}, false)
	layoutConfig(c)
	if _, ok := core.FindByID(c, "cfg-off-grid-MODEL_DIR-val").(*inputs.TextInput); ok {
		t.Error("offline form offers an editor")
	}
	// The save button is declared once and hidden when the form cannot
	// commit — no dead controls. FindByID resolves hidden widgets, so
	// the assertion is on visibility, not absence.
	save, _ := core.FindByID(c, "cfg-off-save").(*inputs.Button)
	if save == nil {
		t.Fatal("save button missing from the declared chrome")
	}
	if save.Base().IsVisible() {
		t.Error("offline form offers save")
	}
	lbl, _ := core.FindByID(c, "cfg-off-grid-MODEL_DIR-val").(*inputs.Label)
	if lbl == nil {
		t.Fatal("offline value has no label")
	}
	sec, _ := core.FindByID(c, "cfg-off-grid-API_KEY-val").(*inputs.Label)
	if sec == nil {
		t.Fatal("offline secret has no label")
	}
	// Read-only secret row shows its status as a note label.
	if sec.Text != "configured" {
		t.Errorf("secret read-only = %q, want configured", sec.Text)
	}
}

// TestPluginConfig_CsvListEditsItems pins the inline list editor: one
// comma-separated text field seeds joined items and publishes the joined
// string on every edit.
func TestPluginConfig_CsvListEditsItems(t *testing.T) {
	c := NewPluginConfig("cfg-list")
	c.SetSchema(configTestFields(), map[string]any{"DRIVERS": "oidc,email"}, nil, true)
	layoutConfig(c)

	ti, _ := core.FindByID(c, "cfg-list-grid-DRIVERS-val").(*inputs.TextInput)
	if ti == nil {
		t.Fatal("csv editor missing")
	}
	if ti.Text() != "oidc, email" {
		t.Errorf("seeded = %q, want %q", ti.Text(), "oidc, email")
	}
	ti.SetText("a, b")
	if c.pending["DRIVERS"] != "a,b" {
		t.Errorf("pending = %v, want a,b", c.pending["DRIVERS"])
	}
	ti.SetText("a")
	if c.pending["DRIVERS"] != "a" {
		t.Errorf("pending = %v, want a", c.pending["DRIVERS"])
	}
	ti.SetText("a, b, c")
	if c.pending["DRIVERS"] != "a,b,c" {
		t.Errorf("pending = %v, want a,b,c", c.pending["DRIVERS"])
	}
}

// TestPluginConfig_BoolKeepsDocCaption: the bool row's name tooltip
// carries the doc.
func TestPluginConfig_BoolKeepsDocCaption(t *testing.T) {
	c := NewPluginConfig("cfg-bool")
	c.SetSchema(configTestFields(), map[string]any{}, nil, true)
	layoutConfig(c)
	name, _ := core.FindByID(c, "cfg-bool-grid-VERBOSE-name").(*inputs.Label)
	if name == nil {
		t.Fatal("bool name cell missing")
	}
	_ = name
	var verboseRow inputs.PropertyRow
	c.grid.Source().Page("", 0, 0, func(page data.Page[inputs.PropertyRow], err error) {
		if err != nil {
			return
		}
		for _, r := range page.Items {
			if string(r.Key) == "VERBOSE" {
				verboseRow = r
				break
			}
		}
	})
	if verboseRow.Field.Doc != "Chatty logging." {
		t.Errorf("doc = %q, want doc", verboseRow.Field.Doc)
	}
}

// TestBuildPluginFormChrome_DeclaresAll pins the form chrome: hint,
// banner, grid, status and save in form order under the outer.
func TestBuildPluginFormChrome_DeclaresAll(t *testing.T) {
	c := NewPluginConfig("cfg-chrome")
	var saved bool
	c.SetOnSave(func(map[string]any) { saved = true })
	if len(c.Children()) != 5 {
		t.Fatalf("chrome children = %d, want hint/banner/host/status/save", len(c.Children()))
	}
	for _, id := range []string{"cfg-chrome-empty", "cfg-chrome-offline", "cfg-chrome-grid", "cfg-chrome-status", "cfg-chrome-save"} {
		if core.FindByID(c, id) == nil {
			t.Errorf("chrome missing %q", id)
		}
	}
	if c.grid == nil || c.saveBtn == nil || c.status == nil {
		t.Fatal("chrome refs must resolve")
	}
	save, _ := core.FindByID(c, "cfg-chrome-save").(*inputs.Button)
	if save == nil {
		t.Fatal("save button missing from the declared chrome")
	}
	save.TriggerClick()
	if !saved {
		t.Error("save must fire the commit hook")
	}
}

// TestPluginConfig_RowsStampPerField pins the grid rows: one per schema
// field in schema order, a reseed restamps around the new fields, and the
// empty schema shows the hint with no rows.
func TestPluginConfig_RowsStampPerField(t *testing.T) {
	c := NewPluginConfig("cfg-stamp")
	c.SetSchema(configTestFields(), map[string]any{}, nil, true)

	grid, _ := core.FindByID(c, "cfg-stamp-grid").(*inputs.PropertyGrid)
	if grid == nil {
		t.Fatal("grid missing")
	}
	keys := propertyKeys(grid)
	if len(keys) != len(configTestFields()) {
		t.Fatalf("rows = %d, want one per schema field (%d): %v", len(keys), len(configTestFields()), keys)
	}
	if len(keys) == 0 || keys[0] != "MODEL_DIR" {
		t.Fatalf("first row = %v, want MODEL_DIR", keys)
	}
	// A reseed restamps around the new fields.
	c.SetSchema(configTestFields()[:2], map[string]any{}, nil, true)
	layoutConfig(c)
	keys = propertyKeys(grid)
	if len(keys) != 2 {
		t.Fatalf("rows after reseed = %d, want 2: %v", len(keys), keys)
	}
	if core.FindByID(c, "cfg-stamp-grid-MODEL_DIR-val") == nil {
		t.Error("reseeded grid lost MODEL_DIR")
	}
	if core.FindByID(c, "cfg-stamp-grid-VERBOSE-val") != nil {
		t.Error("reseeded grid kept a dropped field")
	}
	// The empty schema shows the hint with no rows.
	c.SetSchema(nil, nil, nil, true)
	layoutConfig(c)
	if n := len(propertyKeys(grid)); n != 0 {
		t.Errorf("rows for empty schema = %d, want none", n)
	}
	empty, _ := core.FindByID(c, "cfg-stamp-empty").(*inputs.Label)
	if empty == nil || !empty.Base().IsVisible() {
		t.Error("empty schema must show its hint")
	}
	if grid.Base().IsVisible() {
		t.Error("empty schema must hide the grid")
	}
}

// TestPluginConfig_GridRowsFollowTheSchema pins row ordering/count: rows
// page from the grid's source in schema order, and an empty schema hides
// the grid and shows the empty hint.
func TestPluginConfig_GridRowsFollowTheSchema(t *testing.T) {
	c := NewPluginConfig("cfg-ids")
	c.SetSchema(configTestFields()[:3], map[string]any{}, nil, true)
	keys := propertyKeysByID(c, "cfg-ids-grid")
	if len(keys) != 3 {
		t.Fatalf("rows = %v, want 3 in schema order", keys)
	}
	want := []string{"MODEL_DIR", "CONCURRENCY", "THRESHOLD"}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("rows = %v, want %v", keys, want)
		}
	}
	c.SetSchema(configTestFields()[:1], map[string]any{}, nil, true)
	keys = propertyKeysByID(c, "cfg-ids-grid")
	if len(keys) != 1 || keys[0] != "MODEL_DIR" {
		t.Fatalf("rows after reseed = %v, want [MODEL_DIR]", keys)
	}
	c.SetSchema(nil, nil, nil, true)
	layoutConfig(c)
	keys = propertyKeysByID(c, "cfg-ids-grid")
	if len(keys) != 0 {
		t.Fatalf("rows for empty schema = %v, want none", keys)
	}
	grid, _ := core.FindByID(c, "cfg-ids-grid").(*inputs.PropertyGrid)
	if grid == nil || grid.Base().IsVisible() {
		t.Fatalf("grid visibility = %v, want hidden", grid != nil && grid.Base().IsVisible())
	}
	empty, _ := core.FindByID(c, "cfg-ids-empty").(*inputs.Label)
	if empty == nil || !empty.Base().IsVisible() {
		t.Fatal("empty hint not visible")
	}
}

func propertyKeys(grid *inputs.PropertyGrid) []string {
	var page data.Page[inputs.PropertyRow]
	grid.Source().Page("", 0, 0, func(p data.Page[inputs.PropertyRow], err error) {
		if err == nil {
			page = p
		}
	})
	out := make([]string, 0, len(page.Items))
	for _, r := range page.Items {
		out = append(out, string(r.Key))
	}
	return out
}

func propertyKeysByID(root core.Widget, gridID string) []string {
	grid, _ := core.FindByID(root, gridID).(*inputs.PropertyGrid)
	if grid == nil {
		return nil
	}
	return propertyKeys(grid)
}

// TestPluginConfig_SaveIsNotFullWidth pins the footer row: the Save button
// sits in a Plain actions row after a spacer, so it hugs the trailing edge at
// under half the config width instead of stretching full width. A read-only
// form hides the whole actions row, so it measures with no footer height or
// gap.
func TestPluginConfig_SaveIsNotFullWidth(t *testing.T) {
	newCfg := func(id string, editable bool) *PluginConfig {
		c := NewPluginConfig(id)
		c.SetSchema(configTestFields(), map[string]any{"MODEL_DIR": "/models"}, nil, true)
		c.SetEditable(editable)
		return c
	}
	ed := newCfg("cfg-wide", true)
	cs := render.Constraints{MaxW: 600, MaxH: 4000}
	edH := ed.Measure(cs).H
	ed.Layout(render.Rect{W: 600, H: edH})
	save, ok := core.FindByID(ed, "cfg-wide-save").(*inputs.Button)
	if !ok {
		t.Fatal("save button absent from the config")
	}
	sb, cb := save.Bounds(), ed.Bounds()
	if sb.W >= cb.W/2 {
		t.Errorf("save width = %d, want under half the config width %d", sb.W, cb.W)
	}
	if sb.X+sb.W != cb.X+cb.W {
		t.Errorf("save right edge = %d, want the config right edge %d", sb.X+sb.W, cb.X+cb.W)
	}

	ro := newCfg("cfg-narrow", false)
	actions, ok := core.FindByID(ro, "cfg-narrow-actions").(*inputs.Container)
	if !ok {
		t.Fatal("actions row absent from the config")
	}
	if actions.Base().IsVisible() {
		t.Error("read-only config shows its actions row")
	}
	// The hidden row adds no height or gap. The empty schema renders no
	// rows in either mode, so the row heights cannot differ and the delta
	// is exactly the footer: the Save button's height plus one layout gap.
	newEmpty := func(id string, editable bool) *PluginConfig {
		c := NewPluginConfig(id)
		c.SetSchema(nil, nil, nil, true)
		c.SetEditable(editable)
		return c
	}
	edE, roE := newEmpty("cfg-ee", true), newEmpty("cfg-er", false)
	gap := theme.Active().Tokens.Space(1)
	if got, want := edE.Measure(cs).H-roE.Measure(cs).H, sb.H+gap; got < want {
		t.Errorf("editable − read-only height = %d, want at least save %d + gap %d", got, sb.H, gap)
	}
}
