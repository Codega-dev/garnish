package cards

import (
	"fmt"

	"example.com/garnish/app/server/pluginadmin"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// formEditorW is the fixed width of plugin config value editors. A form
// has no table column sizing its cells, so editors pin to a width that
// fits paths and URLs without dominating the page.
const formEditorW = 320

// PluginConfig is the schema-driven config form a plugin's accordion on
// the plugins page shows: one labelled editor per field of the schema
// the plugin declares, built through the shared scalarEditor dispatch
// the designer inspector uses. Secrets are never seeded into an editor;
// the set flag only decides the placeholder.
//
// The plugin owns its schema and values — this widget renders whatever
// describe (live) or the cached registration row (offline) hands it, and
// reports edits back through OnSave. It never validates beyond the
// editor kind: the plugin validates on set.
//
// **invariant:** pending only holds keys present in fields; values holds
// the last redacted describe (or cached) snapshot with secrets blanked.
// **invariant:** a secret value never appears in an editor — secret cells
// are always seeded empty, with SecretsSet deciding the placeholder.
type PluginConfig struct {
	*inputs.Container

	fields     []pluginadmin.PluginConfigField
	values     map[string]any
	secretsSet map[string]bool
	pending    map[string]any

	editable bool
	live     bool

	// rows is the stamped rows-host source: one item per schema field,
	// in schema order. Structural edits never happen mid-schema — every
	// SetSchema/SetEditable/MarkSaved reseeds it wholesale (a Reload, so
	// editors rebuild around the new snapshot, exactly like the old
	// ClearChildren rebuild).
	rows   *data.Strings
	rowSeq int

	onSave func(map[string]any)

	// Chrome refs: declared once in Build (pluginconfig.glimmer.go),
	// toggled per schema. The form never owns row composition.
	empty   *inputs.Label
	offline *inputs.Label
	host    *inputs.Container
	status  *inputs.Label
	actions *inputs.Container
	saveBtn *inputs.Button
}

// NewPluginConfig builds an empty config form. Call SetSchema before it
// shows anything; SetOnSave before the save button can commit.
//
// The chrome (empty hint, offline banner, rows host, status, save) is
// declared in pluginconfig.glimmer.go Build(); rebuild only binds the
// rows host through SetSource and toggles chrome visibility.
func NewPluginConfig(id string) *PluginConfig {
	c := &PluginConfig{
		Container: inputs.NewContainer(id),
		values:    map[string]any{},
		pending:   map[string]any{},
		editable:  true,
		live:      true,
	}
	// Chrome-free: the form stacks fifteen labeled fields, so the default
	// container chrome (padding/border) would triple-stack with the host
	// and tab below and read as dead air between rows.
	c.Build()
	// Build declares the shell for the designer (applied to the card);
	// re-apply to the embedded container so the runtime keeps the plain
	// chrome it relied on.
	catalog.ApplyVariant(c.Container, "Container", "Plain")
	c.empty, _ = core.FindByID(c, c.ID()+"-empty").(*inputs.Label)
	c.offline, _ = core.FindByID(c, c.ID()+"-offline").(*inputs.Label)
	c.host, _ = core.FindByID(c, c.ID()+"-rows").(*inputs.Container)
	c.status, _ = core.FindByID(c, c.ID()+"-status").(*inputs.Label)
	c.actions, _ = core.FindByID(c, c.ID()+"-actions").(*inputs.Container)
	c.saveBtn, _ = core.FindByID(c, c.ID()+"-save").(*inputs.Button)
	if c.saveBtn != nil {
		c.saveBtn.SubscribeClicked(func() {
			if c.onSave == nil {
				return
			}
			cp := make(map[string]any, len(c.pending))
			for k, v := range c.pending {
				cp[k] = v
			}
			c.onSave(cp)
		})
	}
	return c
}

// Measure floors the form at its content height, so a shrinking parent
// cannot crush the rows past the form's edge, and at a width that holds the
// footer's spacer and Save button.
func (c *PluginConfig) Measure(con render.Constraints) render.Size {
	minW := theme.Active().Tokens.Space(40)
	loose := render.Constraints{MaxW: con.MaxW}
	if loose.MaxW > 0 && loose.MaxW < minW {
		loose.MaxW = minW
	}
	natural := c.Container.Measure(loose)
	c.Hints.Min = render.Size{W: minW, H: natural.H}
	return core.ClampSize(natural, c.Hints, con)
}

// SetSchema replaces the form's fields and current values, clearing any
// unsaved edits. live reports whether values came from the live plugin
// (else the cached registration row, shown read-only).
func (c *PluginConfig) SetSchema(fields []pluginadmin.PluginConfigField, values map[string]any, secretsSet map[string]bool, live bool) {
	c.fields = append([]pluginadmin.PluginConfigField(nil), fields...)
	c.values = map[string]any{}
	for k, v := range values {
		c.values[k] = v
	}
	c.secretsSet = map[string]bool{}
	for k, v := range secretsSet {
		c.secretsSet[k] = v
	}
	c.pending = map[string]any{}
	c.live = live
	if !live {
		c.editable = false
	}
	c.rebuild()
}

// SetEditable switches the form between editors and read-only values.
// Offline (cached) forms are forced read-only by SetSchema.
func (c *PluginConfig) SetEditable(editable bool) {
	c.editable = editable
	c.rebuild()
}

// SetOnSave registers the commit hook, called with the pending edits
// (changed values only; an absent secret means "keep").
func (c *PluginConfig) SetOnSave(fn func(map[string]any)) { c.onSave = fn }

// SetStatus replaces the footer status line (validation note, save
// result, restart hint).
func (c *PluginConfig) SetStatus(text string) {
	if c.status != nil {
		c.status.SetText(text)
	}
}

// SetSaving disables the save button while a set call is in flight.
func (c *PluginConfig) SetSaving(busy bool) {
	if c.saveBtn != nil {
		c.saveBtn.SetEnabled(!busy)
	}
}

// MarkSaved applies a set response: the redacted values become current,
// pending clears, and the form rebuilds around them.
func (c *PluginConfig) MarkSaved(res pluginadmin.PluginConfigResult) {
	c.values = map[string]any{}
	for k, v := range res.Values {
		c.values[k] = v
	}
	c.secretsSet = map[string]bool{}
	for k, v := range res.SecretsSet {
		c.secretsSet[k] = v
	}
	c.pending = map[string]any{}
	c.rebuild()
}

func (c *PluginConfig) rebuild() {
	names := make([]string, 0, len(c.fields))
	for _, f := range c.fields {
		names = append(names, f.Name)
	}
	c.rows = data.NewStrings(names...)
	c.host.SetSource(data.NewStringsRows(c.rows), c.rowItem)
	c.empty.SetVisible(len(c.fields) == 0)
	c.offline.SetVisible(len(c.fields) > 0 && !c.live)
	c.host.SetVisible(len(c.fields) > 0)
	// No dead controls: an offline (or otherwise read-only) form hides
	// its save instead of offering one that cannot commit. The whole
	// actions row hides, not just the button: a visible but empty row
	// would still take the vertical layout's inter-child gap.
	if c.actions != nil {
		c.actions.SetVisible(c.editable)
	}
	c.saveBtn.SetVisible(c.editable)
}

// rowItem is the rows-host item template: one stamped row shell per
// schema field, bound on arrival (schemas reseed wholesale, so the
// updater runs once per instance around the current snapshot).
func (c *PluginConfig) rowItem() (core.Widget, func(data.Row)) {
	c.rowSeq++
	box := NewPluginFieldRow(fmt.Sprintf("%s-field-%d", c.Container.ID(), c.rowSeq))
	done := false
	update := func(r data.Row) {
		if done {
			return
		}
		done = true
		f, ok := c.fieldByName(r.Label)
		if !ok {
			return
		}
		title, cell, doc := c.rowWidgets(f)
		BindPluginFieldRow(box, title, cell, doc)
	}
	return box, update
}

// fieldByName resolves the schema field behind a stamped row (rows are
// keyed by field name, in schema order).
func (c *PluginConfig) fieldByName(name string) (pluginadmin.PluginConfigField, bool) {
	for _, f := range c.fields {
		if f.Name == name {
			return f, true
		}
	}
	return pluginadmin.PluginConfigField{}, false
}

// rowWidgets builds one field's widgets: the title caption, the value
// cell, and the doc caption — each nil when the field needs none.
// Native inputs (string/int/float/secret/enum) carry their own label,
// helper, and asterisk, so editable rows need no caption rows.
// Everything else keeps them: read-only labels have no such slots; csv
// lists are composite blocks that need naming; bool boxes name
// themselves but have no helper slot, so they keep the doc row only;
// unknown kinds fall back to bare values.
func (c *PluginConfig) rowWidgets(f pluginadmin.PluginConfigField) (title, cell, doc core.Widget) {
	// Native inputs (string/int/float/secret/enum) carry their own
	// label, helper, and asterisk, so editable rows need no caption
	// rows. Everything else keeps them: read-only labels have no
	// such slots; csv lists are composite blocks that need naming;
	// bool boxes name themselves but have no helper slot, so they
	// keep the doc row only; unknown kinds fall back to bare values.
	kind, ok := pluginScalarKind(f.Type)
	if !c.editable || !ok || f.Format == "csv" {
		title = c.fieldTitle(f)
	}
	cell = c.fieldCell(f)
	if f.Doc != "" && (!c.editable || !ok || kind == ScalarBool || f.Format == "csv") {
		blurb := inputs.NewLabel(c.Container.ID()+"-doc-"+f.Name, f.Doc)
		blurb.Typography = theme.UITextStyleCaption
		doc = blurb
	}
	return title, cell, doc
}

func (c *PluginConfig) fieldTitle(f pluginadmin.PluginConfigField) core.Widget {
	title := f.Label
	if title == "" {
		title = f.Name
	}
	if f.Required {
		title += " *"
	}
	if f.RestartRequired {
		title += " (restart to apply)"
	}
	l := inputs.NewLabel(c.Container.ID()+"-title-"+f.Name, title)
	l.Typography = theme.UITextStyleCaption
	return l
}

// fieldCell builds one field's value widget: an editor when editable,
// else a read-only rendering. Secrets never seed an editor. A csv-format
// string renders as an inline item list committing the joined string.
func (c *PluginConfig) fieldCell(f pluginadmin.PluginConfigField) core.Widget {
	id := c.Container.ID() + "-val-" + f.Name
	if !c.editable {
		return valueLabel(id, c.readOnlyText(f))
	}
	if f.Format == "csv" {
		return c.listCell(f)
	}
	kind, ok := pluginScalarKind(f.Type)
	if !ok {
		return valueLabel(id, fmt.Sprintf("%v", c.current(f.Name)))
	}
	if kind == ScalarSecret {
		set := c.secretsSet[f.Name]
		if v, touched := c.pending[f.Name]; touched {
			if s, _ := v.(string); s != "" {
				set = true
			}
		}
		return scalarEditor(id, ScalarField{
			Name: f.Name, Label: f.Label, Kind: ScalarSecret,
			Placeholder: "secret", Hint: helperText(f), Required: f.Required, SecretSet: set,
		}, "", 0, func(v any) { c.pending[f.Name] = v })
	}
	cur := c.current(f.Name)
	if v, touched := c.pending[f.Name]; touched {
		cur = v
	}
	// The input carries its own label, helper, asterisk, and ghost text:
	// the schema default where one exists, else the field doc. The
	// restart marker rides the helper (editable inputs render no title
	// row); read-only rows keep the title/value/hint captions instead.
	sf := ScalarField{Name: f.Name, Label: f.Label, Kind: kind, Options: f.Options,
		Placeholder: defaultText(f), Hint: helperText(f), Required: f.Required}
	return scalarEditor(id, sf, cur, 0, func(v any) { c.pending[f.Name] = v })
}

// helperText composes the persistent hint: the field doc, with the
// restart marker the title row used to carry.
func helperText(f pluginadmin.PluginConfigField) string {
	if f.Doc == "" {
		if f.RestartRequired {
			return "(restart to apply)"
		}
		return ""
	}
	if f.RestartRequired {
		return f.Doc + " (restart to apply)"
	}
	return f.Doc
}

// defaultText renders a schema default as input ghost text: "" when the
// field declares none, so the hint (doc) applies instead.
func defaultText(f pluginadmin.PluginConfigField) string {
	if f.Default == nil {
		return ""
	}
	return fmt.Sprintf("%v", f.Default)
}

// listCell builds the inline item editor for a csv-format string,
// seeding rows from the current value and reporting the joined string.
// Unknown or binary current values seed no rows (an empty list), never
// an error — the form must render whatever the plugin announces.
func (c *PluginConfig) listCell(f pluginadmin.PluginConfigField) core.Widget {
	id := c.Container.ID() + "-val-" + f.Name
	cur := c.current(f.Name)
	if v, touched := c.pending[f.Name]; touched {
		cur = v
	}
	text, _ := cur.(string)
	if cur != nil && text == "" {
		text = fmt.Sprintf("%v", cur)
	}
	return listEditor(id, splitList(text), func(joined string) { c.pending[f.Name] = joined })
}

// current returns the live-or-cached value for name, falling back to the
// field's default when neither carries it.
func (c *PluginConfig) current(name string) any {
	if v, ok := c.values[name]; ok && v != nil {
		return v
	}
	for _, f := range c.fields {
		if f.Name == name {
			return f.Default
		}
	}
	return nil
}

func (c *PluginConfig) readOnlyText(f pluginadmin.PluginConfigField) string {
	if f.Type == "secret" {
		if c.secretsSet[f.Name] {
			return "configured"
		}
		return "unset"
	}
	return fmt.Sprintf("%v", c.current(f.Name))
}

// pluginScalarKind maps the plugin wire type to the shared editor kind.
// Unknown types have no editor and render read-only.
func pluginScalarKind(t string) (ScalarKind, bool) {
	switch t {
	case "string":
		return ScalarString, true
	case "bool":
		return ScalarBool, true
	case "int":
		return ScalarInt, true
	case "float":
		return ScalarFloat, true
	case "enum":
		return ScalarEnum, true
	case "secret":
		return ScalarSecret, true
	}
	return ScalarString, false
}
