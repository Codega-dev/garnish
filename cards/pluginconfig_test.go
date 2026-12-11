package cards

import (
	"fmt"
	"testing"

	"example.com/garnish/app/server/pluginadmin"
	"github.com/ricochet2200/glimmer/core"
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
func TestPluginConfig_EditsStayPending(t *testing.T) {
	c := NewPluginConfig("cfg-test")
	c.SetSchema(configTestFields(),
		map[string]any{"MODEL_DIR": "/models", "CONCURRENCY": float64(2), "BACKEND": "git"},
		map[string]bool{"API_KEY": true}, true)

	// String editor seeds from values.
	str, _ := core.FindByID(c, "cfg-test-val-MODEL_DIR").(*inputs.TextInput)
	if str == nil {
		t.Fatal("string editor missing")
	}
	if str.Text() != "/models" {
		t.Errorf("string seeds %q, want /models", str.Text())
	}
	// Secret editor is never seeded, even though a value is set.
	sec, _ := core.FindByID(c, "cfg-test-val-API_KEY").(*inputs.TextInput)
	if sec == nil {
		t.Fatal("secret editor missing")
	}
	if sec.Text() != "" {
		t.Errorf("secret seeded %q — values must never echo", sec.Text())
	}
	// Enum editor exists; unknown type falls back to a read-only label.
	if _, ok := core.FindByID(c, "cfg-test-val-BACKEND").(*inputs.ComboBox); !ok {
		t.Error("enum editor missing")
	}
	if _, ok := core.FindByID(c, "cfg-test-val-TINT").(*inputs.Label); !ok {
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

// TestPluginConfig_InputsCarryHintAndDefault pins the on-input mapping:
// every editor seeds the key's value, ghost text is the schema default
// where one exists else the field doc, secrets keep their set/unset
// phrasing, and the bool box names itself.
func TestPluginConfig_InputsCarryHintAndDefault(t *testing.T) {
	c := NewPluginConfig("cfg-hint")
	c.SetSchema(configTestFields(),
		map[string]any{"MODEL_DIR": "/models", "BACKEND": "git"},
		map[string]bool{"API_KEY": true}, true)

	// No default: the doc (plus restart marker) is the ghost text.
	str, _ := core.FindByID(c, "cfg-hint-val-MODEL_DIR").(*inputs.TextInput)
	if str == nil {
		t.Fatal("string editor missing")
	}
	if str.Placeholder() != "Where the weights live. (restart to apply)" {
		t.Errorf("string placeholder = %q, want doc plus restart marker", str.Placeholder())
	}
	// The input names itself and marks required; the restart marker rides
	// the helper. No separate caption rows exist in editable mode.
	if str.Label() != "Model directory" {
		t.Errorf("string label = %q, want the field label on the input", str.Label())
	}
	if str.HelperText() != "Where the weights live. (restart to apply)" {
		t.Errorf("string helper = %q, want doc plus restart marker", str.HelperText())
	}
	if !str.Required {
		t.Error("required field carries no asterisk")
	}
	if _, ok := core.FindByID(c, "cfg-hint-title-MODEL_DIR").(*inputs.Label); ok {
		t.Error("editable form renders a title caption")
	}
	if _, ok := core.FindByID(c, "cfg-hint-doc-MODEL_DIR").(*inputs.Label); ok {
		t.Error("editable form renders a doc caption")
	}
	// Defaults ghost as text, including numbers.
	num, _ := core.FindByID(c, "cfg-hint-val-CONCURRENCY").(*inputs.TextInput)
	if num == nil {
		t.Fatal("int editor missing")
	}
	if num.Placeholder() != "1" {
		t.Errorf("int placeholder = %q, want the default", num.Placeholder())
	}
	flt, _ := core.FindByID(c, "cfg-hint-val-THRESHOLD").(*inputs.TextInput)
	if flt == nil {
		t.Fatal("float editor missing")
	}
	if flt.Placeholder() != "0.5" {
		t.Errorf("float placeholder = %q, want the default", flt.Placeholder())
	}
	// Enum trigger ghosts the default; the seeded value still selects.
	cb, _ := core.FindByID(c, "cfg-hint-val-BACKEND").(*inputs.ComboBox)
	if cb == nil {
		t.Fatal("enum editor missing")
	}
	if cb.Placeholder() != "server" {
		t.Errorf("enum placeholder = %q, want the default", cb.Placeholder())
	}
	if cb.Label() != "Backend" {
		t.Errorf("enum label = %q, want the field label on the trigger", cb.Label())
	}
	// Bool box names itself.
	box, _ := core.FindByID(c, "cfg-hint-val-VERBOSE").(*inputs.Checkbox)
	if box == nil {
		t.Fatal("bool editor missing")
	}
	if len(box.Options) != 1 || box.Options[0] != "Verbose" {
		t.Errorf("bool options = %v, want the field label on the box", box.Options)
	}
	// Secret keeps its set phrasing on top of the "secret" marker, and
	// names itself with its doc as helper.
	sec, _ := core.FindByID(c, "cfg-hint-val-API_KEY").(*inputs.TextInput)
	if sec == nil {
		t.Fatal("secret editor missing")
	}
	if sec.Type != theme.TextInputTypePassword || !sec.RevealToggle {
		t.Errorf("secret editor must carry the Password variant; Type=%v RevealToggle=%v", sec.Type, sec.RevealToggle)
	}
	if sec.Placeholder() != "secret (configured — blank keeps current)" {
		t.Errorf("secret placeholder = %q", sec.Placeholder())
	}
	if sec.Label() != "API key" {
		t.Errorf("secret label = %q, want the field label on the input", sec.Label())
	}
	if sec.HelperText() != "Never leaves the plugin process." {
		t.Errorf("secret helper = %q, want the doc", sec.HelperText())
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
	if str, _ := core.FindByID(c, "cfg-saved-val-MODEL_DIR").(*inputs.TextInput); str != nil {
		str.SetText("/new")
	}
	c.MarkSaved(pluginadmin.PluginConfigResult{
		Values: map[string]any{"MODEL_DIR": "/new"}, SecretsSet: map[string]bool{},
	})
	if len(c.pending) != 0 {
		t.Errorf("pending not cleared: %v", c.pending)
	}
	str, _ := core.FindByID(c, "cfg-saved-val-MODEL_DIR").(*inputs.TextInput)
	if str == nil || str.Text() != "/new" {
		t.Errorf("editor not re-seeded around saved values")
	}
}

// TestPluginConfig_OfflineIsReadOnly: a cached (offline) form shows values
// as labels with no save button — no dead controls.
func TestPluginConfig_OfflineIsReadOnly(t *testing.T) {
	c := NewPluginConfig("cfg-off")
	c.SetSchema(configTestFields(), map[string]any{"MODEL_DIR": "/models"}, map[string]bool{"API_KEY": true}, false)
	if _, ok := core.FindByID(c, "cfg-off-val-MODEL_DIR").(*inputs.TextInput); ok {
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
	lbl, _ := core.FindByID(c, "cfg-off-val-MODEL_DIR").(*inputs.Label)
	if lbl == nil {
		t.Fatal("offline value has no label")
	}
	sec, _ := core.FindByID(c, "cfg-off-val-API_KEY").(*inputs.Label)
	if sec == nil {
		t.Fatal("offline secret has no label")
	}
	// Read-only rows keep the title/value/hint captions (labels have no
	// native slots).
	if title, _ := core.FindByID(c, "cfg-off-title-MODEL_DIR").(*inputs.Label); title == nil {
		t.Error("offline row lost its title caption")
	}
	if doc, _ := core.FindByID(c, "cfg-off-doc-MODEL_DIR").(*inputs.Label); doc == nil {
		t.Error("offline row lost its doc caption")
	}
}

// TestPluginConfig_CsvListEditsItems pins the inline list editor: rows
// split from the joined value, typing joins back without rebuilds,
// delete drops the row, and empties never persist.
func TestPluginConfig_CsvListEditsItems(t *testing.T) {
	c := NewPluginConfig("cfg-list")
	c.SetSchema(configTestFields(), map[string]any{"DRIVERS": "oidc,email"}, nil, true)

	// Title + list + doc: the composite block names itself.
	if _, ok := core.FindByID(c, "cfg-list-title-DRIVERS").(*inputs.Label); !ok {
		t.Error("list row lost its title caption")
	}
	if _, ok := core.FindByID(c, "cfg-list-doc-DRIVERS").(*inputs.Label); !ok {
		t.Error("list row lost its doc caption")
	}
	// Two rows seeded from the joined value (key-stable ids s1, s2).
	for i, want := range []string{"oidc", "email"} {
		ti, _ := core.FindByID(c, fmt.Sprintf("cfg-list-val-DRIVERS-item-s%d", i+1)).(*inputs.TextInput)
		if ti == nil {
			t.Fatalf("list row %d missing", i)
		}
		if ti.Text() != want {
			t.Errorf("row %d = %q, want %q", i, ti.Text(), want)
		}
	}
	// Typing joins without a rebuild (focus never drops).
	first, _ := core.FindByID(c, "cfg-list-val-DRIVERS-item-s1").(*inputs.TextInput)
	first.SetText("oidc2")
	if c.pending["DRIVERS"] != "oidc2, email" {
		t.Errorf("pending = %v, want the joined edit", c.pending["DRIVERS"])
	}
	// Delete drops the row and rejoins.
	del, _ := core.FindByID(c, "cfg-list-val-DRIVERS-del-s2").(*inputs.Button)
	if del == nil {
		t.Fatal("delete button missing")
	}
	del.TriggerClick()
	if c.pending["DRIVERS"] != "oidc2" {
		t.Errorf("pending after delete = %v, want oidc2", c.pending["DRIVERS"])
	}
	if _, ok := core.FindByID(c, "cfg-list-val-DRIVERS-item-s2").(*inputs.TextInput); ok {
		t.Error("deleted row still present")
	}
	// Add appends a blank row that never persists until typed.
	add, _ := core.FindByID(c, "cfg-list-val-DRIVERS-add").(*inputs.Button)
	if add == nil {
		t.Fatal("add button missing")
	}
	add.TriggerClick()
	if c.pending["DRIVERS"] != "oidc2" {
		t.Errorf("pending after add = %v, want unchanged (blank drops)", c.pending["DRIVERS"])
	}
	blank, _ := core.FindByID(c, "cfg-list-val-DRIVERS-item-s3").(*inputs.TextInput)
	if blank == nil || blank.Text() != "" {
		t.Error("added row missing or prefilled")
	}
	blank.SetText("sms")
	if c.pending["DRIVERS"] != "oidc2, sms" {
		t.Errorf("pending = %v, want oidc2, sms", c.pending["DRIVERS"])
	}
}

// TestPluginConfig_BoolKeepsDocCaption: the bool box names itself but has
// no helper slot, so its row keeps the doc caption (and no title).
func TestPluginConfig_BoolKeepsDocCaption(t *testing.T) {
	c := NewPluginConfig("cfg-bool")
	c.SetSchema(configTestFields(), map[string]any{}, nil, true)
	if _, ok := core.FindByID(c, "cfg-bool-title-VERBOSE").(*inputs.Label); ok {
		t.Error("bool row renders a title caption over its named box")
	}
	if _, ok := core.FindByID(c, "cfg-bool-doc-VERBOSE").(*inputs.Label); !ok {
		t.Error("bool row lost its doc caption (the box has no helper slot)")
	}
}

// TestPluginConfig_RowsStampPerField pins the stamped form: the rows
// host holds exactly one row per schema field in schema order, a reseed
// restamps the host around the new fields, and the empty schema shows
// the hint with no rows.
func TestPluginConfig_RowsStampPerField(t *testing.T) {
	c := NewPluginConfig("cfg-stamp")
	c.SetSchema(configTestFields(), map[string]any{}, nil, true)

	host, _ := core.FindByID(c, "cfg-stamp-rows").(*inputs.Container)
	if host == nil {
		t.Fatal("stamped rows host missing")
	}
	if n := len(host.Children()); n != len(configTestFields()) {
		t.Fatalf("stamped rows = %d, want one per schema field (%d)", n, len(configTestFields()))
	}
	// Rows stamp in schema order: the first row carries MODEL_DIR's cell.
	first := host.Children()[0]
	if core.FindByID(first, "cfg-stamp-val-MODEL_DIR") == nil {
		t.Error("first stamped row is not MODEL_DIR")
	}
	// A reseed restamps the host around the new fields.
	c.SetSchema(configTestFields()[:2], map[string]any{}, nil, true)
	if n := len(host.Children()); n != 2 {
		t.Fatalf("stamped rows after reseed = %d, want 2", n)
	}
	if core.FindByID(host, "cfg-stamp-val-MODEL_DIR") == nil {
		t.Error("reseeded host lost MODEL_DIR")
	}
	if core.FindByID(host, "cfg-stamp-val-VERBOSE") != nil {
		t.Error("reseeded host kept a dropped field")
	}
	// The empty schema shows the hint with no rows.
	c.SetSchema(nil, nil, nil, true)
	if n := len(host.Children()); n != 0 {
		t.Errorf("stamped rows for empty schema = %d, want none", n)
	}
	empty, _ := core.FindByID(c, "cfg-stamp-empty").(*inputs.Label)
	if empty == nil || !empty.Base().IsVisible() {
		t.Error("empty schema must show its hint")
	}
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
