package cards

import (
	"fmt"
	"strconv"
	"strings"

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

	src  *inputs.PropertySliceSource
	grid *inputs.PropertyGrid

	onSave func(map[string]any)

	// Chrome refs: declared once in Build (pluginconfig.glimmer.go),
	// toggled per schema. The form never owns row composition.
	empty   *inputs.Label
	offline *inputs.Label
	status  *inputs.Label
	actions *inputs.Container
	saveBtn *inputs.Button
}

// NewPluginConfig builds an empty config form. Call SetSchema before it
// shows anything; SetOnSave before the save button can commit.
//
// The chrome (empty hint, offline banner, grid, status, save) is
// declared in pluginconfig.glimmer.go Build(); rebuild only reloads the
// grid source and toggles chrome visibility.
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
	c.grid, _ = core.FindByID(c, c.ID()+"-grid").(*inputs.PropertyGrid)
	c.status, _ = core.FindByID(c, c.ID()+"-status").(*inputs.Label)
	c.actions, _ = core.FindByID(c, c.ID()+"-actions").(*inputs.Container)
	c.saveBtn, _ = core.FindByID(c, c.ID()+"-save").(*inputs.Button)
	c.src = inputs.NewPropertySliceSource()
	if c.grid != nil {
		c.grid.SetSource(c.src)
	}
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
	if c.src != nil {
		c.src.SetRows(c.propertyRows())
	}
	if c.empty != nil {
		c.empty.SetVisible(len(c.fields) == 0)
	}
	if c.offline != nil {
		c.offline.SetVisible(len(c.fields) > 0 && !c.live)
	}
	if c.grid != nil {
		c.grid.SetVisible(len(c.fields) > 0)
	}
	// No dead controls: an offline (or otherwise read-only) form hides
	// its save instead of offering one that cannot commit. The whole
	// actions row hides, not just the button: a visible but empty row
	// would still take the vertical layout's inter-child gap.
	if c.actions != nil {
		c.actions.SetVisible(c.editable)
	}
	if c.saveBtn != nil {
		c.saveBtn.SetVisible(c.editable)
	}
}

func (c *PluginConfig) propertyRows() []inputs.PropertyRow {
	rows := make([]inputs.PropertyRow, 0, len(c.fields))
	for _, f := range c.fields {
		rows = append(rows, c.propertyRow(f))
	}
	return rows
}

func (c *PluginConfig) propertyRow(f pluginadmin.PluginConfigField) inputs.PropertyRow {
	row := inputs.PropertyRow{
		Key:      data.Key(f.Name),
		Label:    c.fieldTitleText(f),
		Field:    c.fieldSpec(f),
		ReadOnly: !c.editable,
	}
	kind, ok := pluginScalarKind(f.Type)
	if !ok {
		row.Kind = inputs.PropertyNote
		row.Note = fmt.Sprintf("%v", c.current(f.Name))
		return row
	}
	if kind == ScalarSecret {
		row.Secret = true
		row.Value = ""
		if c.editable {
			row.Note = "(unset)"
			if c.secretSet(f.Name) {
				row.Note = "configured — blank keeps current"
			}
		} else {
			row.Kind = inputs.PropertyNote
			row.Note = c.readOnlyText(f)
		}
		return row
	}
	row.Value = c.fieldValue(f, kind)
	return row
}

func (c *PluginConfig) fieldSpec(f pluginadmin.PluginConfigField) catalog.FieldSpec {
	spec := catalog.FieldSpec{
		Name:  f.Name,
		Label: f.Label,
		Doc:   helperText(f),
	}
	kind, ok := pluginScalarKind(f.Type)
	if !ok {
		spec.Type = catalog.FieldString
		return spec
	}
	switch kind {
	case ScalarBool:
		spec.Type = catalog.FieldBool
	case ScalarInt:
		spec.Type = catalog.FieldInt
	case ScalarFloat:
		spec.Type = catalog.FieldFloat
	case ScalarEnum:
		spec.Type = catalog.FieldEnum
		for _, s := range f.Options {
			spec.Options = append(spec.Options, catalog.FieldOption{Value: s, Label: s})
		}
	default:
		spec.Type = catalog.FieldString
		if f.Format == "csv" {
			spec.Default = []string{}
		} else {
			spec.Default = f.Default
		}
	}
	return spec
}

func (c *PluginConfig) fieldValue(f pluginadmin.PluginConfigField, kind ScalarKind) any {
	cur := c.current(f.Name)
	if v, touched := c.pending[f.Name]; touched {
		cur = v
	}
	if f.Format == "csv" {
		text, _ := cur.(string)
		if cur != nil && text == "" {
			text = fmt.Sprintf("%v", cur)
		}
		return splitList(text)
	}
	switch kind {
	case ScalarBool:
		v, _ := cur.(bool)
		return v
	case ScalarInt:
		switch v := cur.(type) {
		case int:
			return v
		case int64:
			return int(v)
		case float64:
			return int(v)
		default:
			i, _ := strconv.Atoi(strings.TrimSpace(numberText(cur)))
			return i
		}
	case ScalarFloat:
		switch v := cur.(type) {
		case float64:
			return v
		case float32:
			return float64(v)
		case int:
			return float64(v)
		case int64:
			return float64(v)
		default:
			fv, _ := strconv.ParseFloat(strings.TrimSpace(numberText(cur)), 64)
			return fv
		}
	case ScalarEnum:
		if cur == nil {
			return ""
		}
		s, _ := cur.(string)
		if cur != nil && s == "" {
			s = fmt.Sprintf("%v", cur)
		}
		return s
	default:
		if cur == nil {
			return ""
		}
		s, _ := cur.(string)
		if cur != nil && s == "" {
			s = fmt.Sprintf("%v", cur)
		}
		return s
	}
}

func (c *PluginConfig) secretSet(name string) bool {
	if c.secretsSet[name] {
		return true
	}
	if v, touched := c.pending[name]; touched {
		s, _ := v.(string)
		return s != ""
	}
	return false
}

func (c *PluginConfig) fieldTitleText(f pluginadmin.PluginConfigField) string {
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
	return title
}

// onFieldEdited records an edit in pending; the grid never reloads on an
// edit, so the editor under the caret keeps focus.
func (c *PluginConfig) onFieldEdited(e inputs.PropertyEdited) {
	if list, ok := e.Value.([]string); ok {
		c.pending[e.Field] = strings.Join(list, ",")
		return
	}
	c.pending[e.Field] = e.Value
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
