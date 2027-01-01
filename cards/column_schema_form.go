package cards

import (
	"fmt"
	"strings"

	"example.com/garnish/app/server/schemapatch"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// ColumnSchemaMode selects what the form authors: a new column's full
// definition (name + type + required + default), a rename (name only), or a
// new table (table name only — the scaffold is fixed). One card serves all
// three, seeded per mode, so the rename and new-table actions preview
// through the same normaliser as the add-column action.
type ColumnSchemaMode int

const (
	// SchemaModeColumn authors a new column: every control shows.
	SchemaModeColumn ColumnSchemaMode = iota
	// SchemaModeRename renames a column: name only, seeded with the current
	// DSL column name.
	SchemaModeRename
	// SchemaModeTable names a new server table: name only, seeded empty. The
	// scaffold (id, group_id, @scoped, @timestamps) is fixed — see
	// schemapatch.TableScaffold.
	SchemaModeTable
)

// columnSchemaTypes is the Type combo's option list, in the order it shows
// them: the DSL base types plus enum (a values list) and reference (a table
// picker).
var columnSchemaTypes = []string{"text", "int", "decimal", "bool", "timestamptz", "uuid", "enum", "reference"}

// ColumnSchemaValues seeds a ColumnSchemaForm. Name is free text — the
// identifier beside it previews through the one normaliser. Type is one of
// columnSchemaTypes (empty reads as "text"). EnumValues seeds the values
// list; ReferenceTable/ReferenceTables seed the table picker.
type ColumnSchemaValues struct {
	Mode            ColumnSchemaMode
	Name            string
	Type            string
	EnumValues      []string
	ReferenceTable  string
	ReferenceTables []string
	Required        bool
	Default         string
}

// ColumnSchemaChange is one form edit the host reads. Field is the semantic
// name ("Name" / "Type" / "EnumValues" / "ReferenceTable" / "Required" /
// "Default"); Value is a string, a bool (Required), or the full values list
// ([]string for EnumValues). The host derives the DSL line itself via
// FieldLine, so the change only signals what moved.
type ColumnSchemaChange struct {
	Field string
	Value any
}

// ColumnSchemaForm is the small card that authors one schema column for a
// server-bound Table: its name, type, and (for the required/enum/reference
// cases) the rest of the DSL field line. Its layout lives in the
// hand-editable glimmer file column_schema_form.glimmer.go; this sibling
// resolves the controls by their authored IDs and turns each edit into a
// ColumnSchemaChange.
//
// **invariant:** SetValues never emits a ColumnSchemaChange (the loading
// guard suppresses the controls' change events), so seeding the form can't
// be mistaken for a user edit.
type ColumnSchemaForm struct {
	*core.BaseWidget

	mode ColumnSchemaMode

	nameInput      *inputs.TextInput
	identLabel     *inputs.Label
	typeCombo      *inputs.ComboBox
	typeRow        hideableWidget // the Type combo's own visibility follows the mode
	enumCard       hideableWidget
	enumValueInput *inputs.TextInput
	enumAdd        *inputs.Button
	enumBox        *inputs.Container
	enumSrc        *data.Strings
	enumRows       *data.StringsRows
	enumValues     []string
	referenceCard  hideableWidget
	referenceCombo *inputs.ComboBox
	requiredRow    hideableWidget
	requiredSwitch *inputs.ButtonGroup
	defaultInput   *inputs.TextInput
	statusLabel    *inputs.Label

	typ            string
	referenceTable string
	referenceOpts  []string
	required       bool

	loading bool
	changed core.Publisher[ColumnSchemaChange]
}

// NewColumnSchemaForm builds the form and resolves its controls.
func NewColumnSchemaForm() *ColumnSchemaForm {
	f := &ColumnSchemaForm{BaseWidget: core.NewBaseWidget("column-schema-form")}
	f.Build()
	f.wire()
	return f
}

// SubscribeChanged registers fn for every field edit; returns an unsubscribe.
func (f *ColumnSchemaForm) SubscribeChanged(fn func(ColumnSchemaChange)) func() {
	return f.changed.Subscribe(fn)
}

func (f *ColumnSchemaForm) emit(field string, val any) {
	if f.loading {
		return
	}
	f.changed.Publish(ColumnSchemaChange{Field: field, Value: val})
}

// wire resolves the controls Build() created and subscribes each to publish
// a ColumnSchemaChange. The enum values list and the reference picker hide
// unless their type is chosen — a control that can't mean anything yet stays
// out of the way.
func (f *ColumnSchemaForm) wire() {
	f.nameInput, _ = core.FindByID(f, "NameInput").(*inputs.TextInput)
	f.identLabel, _ = core.FindByID(f, "IdentLabel").(*inputs.Label)
	f.typeCombo, _ = core.FindByID(f, "TypeCombo").(*inputs.ComboBox)
	if f.typeCombo != nil {
		f.typeRow = hideableOf(f.typeCombo)
		f.typeCombo.Trigger().SetSize(theme.TextInputSizeSmall)
		f.typeCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) { f.applyType(ev.Value) })
	}
	f.enumCard, _ = core.FindByID(f, "EnumCard").(hideableWidget)
	f.enumValueInput, _ = core.FindByID(f, "EnumValueInput").(*inputs.TextInput)
	f.enumAdd, _ = core.FindByID(f, "EnumAdd").(*inputs.Button)
	f.enumBox, _ = core.FindByID(f, "EnumBox").(*inputs.Container)
	if f.enumValueInput != nil {
		f.enumValueInput.SubscribeSubmitted(func() { f.addEnumValue() })
	}
	if f.enumAdd != nil {
		f.enumAdd.SubscribeClicked(func() { f.addEnumValue() })
	}
	f.referenceCard, _ = core.FindByID(f, "ReferenceCard").(hideableWidget)
	f.referenceCombo, _ = core.FindByID(f, "ReferenceCombo").(*inputs.ComboBox)
	if f.referenceCombo != nil {
		f.referenceCombo.Trigger().SetSize(theme.TextInputSizeSmall)
		f.referenceCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			f.referenceTable = ev.Value
			f.emit("ReferenceTable", ev.Value)
			f.refreshIdentLine()
		})
	}
	f.requiredRow, _ = core.FindByID(f, "RequiredRow").(hideableWidget)
	f.requiredSwitch, _ = core.FindByID(f, "RequiredSwitch").(*inputs.ButtonGroup)
	if f.requiredSwitch != nil {
		f.requiredSwitch.SubscribeChanged(func(idx int) {
			f.required = idx == 1
			f.emit("Required", f.required)
			f.refreshIdentLine()
		})
	}
	f.defaultInput, _ = core.FindByID(f, "DefaultInput").(*inputs.TextInput)
	if f.defaultInput != nil {
		f.defaultInput.SubscribeChanged(func(s string) {
			f.emit("Default", s)
			f.refreshIdentLine()
		})
	}
	f.statusLabel, _ = core.FindByID(f, "StatusLabel").(*inputs.Label)
	if f.nameInput != nil {
		f.nameInput.SubscribeChanged(func(string) {
			f.emit("Name", f.nameInput.Text())
			f.refreshIdentLine()
		})
	}
}

// hideableOf wraps a widget as a hideableWidget (every glimmer widget
// carries SetVisible on its BaseWidget).
func hideableOf(w core.Widget) hideableWidget {
	if h, ok := w.(hideableWidget); ok {
		return h
	}
	return nil
}

// SetValues loads the seed into the controls without emitting changes, and
// reshapes the card for the seeded mode: rename and new-table show the name
// only, since the rest of the line is fixed by what they do.
func (f *ColumnSchemaForm) SetValues(v ColumnSchemaValues) {
	f.loading = true
	defer func() { f.loading = false }()

	f.mode = v.Mode
	f.typ = v.Type
	if f.typ == "" {
		f.typ = "text"
	}
	f.enumValues = append([]string(nil), v.EnumValues...)
	f.referenceTable = v.ReferenceTable
	f.referenceOpts = append([]string(nil), v.ReferenceTables...)
	f.required = v.Required

	if f.nameInput != nil {
		if f.mode == SchemaModeTable {
			f.nameInput.SetLabel("Table name")
		} else {
			f.nameInput.SetLabel("Column name")
		}
		f.nameInput.SetText(v.Name)
	}
	if f.typeCombo != nil {
		f.typeCombo.SetOptions(columnSchemaTypes)
		f.typeCombo.Selected = indexOfString(columnSchemaTypes, f.typ)
	}
	if f.referenceCombo != nil {
		f.referenceCombo.Selected = -1 // else losing the last column's table reads as a pick of none
		f.referenceCombo.SetOptions(f.referenceOpts)
		f.referenceCombo.Selected = indexOfString(f.referenceOpts, f.referenceTable)
	}
	if f.requiredSwitch != nil {
		f.requiredSwitch.SetSwitchOn(f.required)
	}
	if f.defaultInput != nil {
		f.defaultInput.SetText(v.Default)
	}
	f.rebuildEnumRows()
	f.applyModeVisibility()
	f.applyTypeVisibility()
	f.refreshIdentLine()
}

// applyModeVisibility shows the full definition for a new column and the
// name only for rename and new-table: their lines are fixed apart from the
// name, so the other controls would be dead weight.
func (f *ColumnSchemaForm) applyModeVisibility() {
	nameOnly := f.mode != SchemaModeColumn
	setHideableVisible(f.typeRow, !nameOnly)
	setHideableVisible(f.requiredRow, !nameOnly)
	if f.defaultInput != nil {
		f.defaultInput.SetVisible(!nameOnly)
	}
	if nameOnly {
		setHideableVisible(f.enumCard, false)
		setHideableVisible(f.referenceCard, false)
	}
}

// applyType shows the picked type's own controls: the values list for enum,
// the table picker for reference, neither for a scalar.
func (f *ColumnSchemaForm) applyType(value string) {
	if indexOfString(columnSchemaTypes, value) < 0 {
		value = "text"
	}
	f.typ = value
	f.emit("Type", value)
	if f.mode == SchemaModeColumn {
		f.applyTypeVisibility()
	}
	f.refreshIdentLine()
}

// applyTypeVisibility hides the enum values list and the reference picker
// unless their type is chosen.
func (f *ColumnSchemaForm) applyTypeVisibility() {
	setHideableVisible(f.enumCard, f.typ == "enum")
	setHideableVisible(f.referenceCard, f.typ == "reference")
}

// setHideableVisible toggles a form section, tolerating a missing control.
func setHideableVisible(h hideableWidget, visible bool) {
	if h != nil {
		h.SetVisible(visible)
	}
}

// ColumnName is the DSL column identifier the form authors: the name text
// through the one normaliser. "" when the text holds nothing usable.
func (f *ColumnSchemaForm) ColumnName() string {
	if f.nameInput == nil {
		return ""
	}
	return schemapatch.ColumnIdent(f.nameInput.Text())
}

// TableName is the DSL table identifier the form authors in new-table mode:
// the name text through the table normaliser.
func (f *ColumnSchemaForm) TableName() string {
	if f.nameInput == nil {
		return ""
	}
	return schemapatch.TableIdent(f.nameInput.Text())
}

// GraphQLField is the camelCase GraphQL field the column will become, for
// the live preview beside the identifier.
func (f *ColumnSchemaForm) GraphQLField() string {
	return gqlField(f.ColumnName())
}

// gqlField converts a snake_case DSL column name to the lowerCamelCase
// GraphQL field the server exposes (created_at → createdAt), mirroring the
// engine's fieldGQLName.
func gqlField(snake string) string {
	parts := strings.Split(snake, "_")
	if len(parts) == 0 {
		return ""
	}
	out := parts[0]
	for _, p := range parts[1:] {
		if p == "" {
			continue
		}
		out += strings.ToUpper(p[:1]) + p[1:]
	}
	return out
}

// FieldLine renders the one DSL field line the form authors, e.g.
// `  priority  int  default(3)`. A required column carries no `?`; a
// nullable one does. It is the preview text and the patch payload in one —
// the host applies exactly the line the author saw.
func (f *ColumnSchemaForm) FieldLine() (string, error) {
	if err := f.Valid(); err != nil {
		return "", err
	}
	name := f.ColumnName()
	var dtype string
	var ref string
	switch f.typ {
	case "enum":
		vals := normalizedEnumValues(f.enumValues)
		dtype = "enum(" + strings.Join(vals, ",") + ")"
	case "reference":
		dtype = "uuid"
		ref = "  ->" + f.referenceTable + ".id"
	default:
		dtype = f.typ
	}
	line := "  " + name + "  " + dtype
	if !f.required {
		line += "  ?"
	}
	if ref != "" {
		line += ref
	}
	if def := strings.TrimSpace(f.defaultText()); def != "" {
		line += "  default(" + def + ")"
	}
	return line, nil
}

// Valid reports whether the form authors a line the server could take:
// a usable name, a known type, values for an enum, a table for a reference,
// and a default for a required column.
func (f *ColumnSchemaForm) Valid() error {
	if f.mode == SchemaModeRename || f.mode == SchemaModeTable {
		if f.ColumnName() == "" && f.mode == SchemaModeRename {
			return fmt.Errorf("name the column")
		}
		if f.TableName() == "" && f.mode == SchemaModeTable {
			return fmt.Errorf("name the table")
		}
		return nil
	}
	if f.ColumnName() == "" {
		return fmt.Errorf("name the column")
	}
	switch f.typ {
	case "enum":
		if len(normalizedEnumValues(f.enumValues)) == 0 {
			return fmt.Errorf("an enum needs at least one value")
		}
	case "reference":
		if strings.TrimSpace(f.referenceTable) == "" {
			return fmt.Errorf("a reference needs a table")
		}
		if indexOfString(f.referenceOpts, f.referenceTable) < 0 && len(f.referenceOpts) > 0 {
			return fmt.Errorf("a reference needs a table from the list")
		}
	case "text", "int", "decimal", "bool", "timestamptz", "uuid":
	default:
		return fmt.Errorf("unknown type %q", f.typ)
	}
	if f.required && strings.TrimSpace(f.defaultText()) == "" {
		return fmt.Errorf("a required column needs a default for the existing rows")
	}
	return nil
}

func (f *ColumnSchemaForm) defaultText() string {
	if f.defaultInput == nil {
		return ""
	}
	return f.defaultInput.Text()
}

// refreshIdentLine updates the identifier line and the validation note: the
// identifier the normaliser derives, the GraphQL field it will become, and
// — in column mode — the full DSL line.
func (f *ColumnSchemaForm) refreshIdentLine() {
	if f.identLabel == nil {
		return
	}
	if f.mode == SchemaModeTable {
		name := f.TableName()
		if name == "" {
			f.identLabel.SetText("Table names itself from what you type.")
		} else {
			f.identLabel.SetText("Table " + name + " — id, group_id, @scoped, @timestamps included.")
		}
		f.setStatus(nil)
		return
	}
	ident := f.ColumnName()
	if ident == "" {
		f.identLabel.SetText("The identifier appears here as you type.")
	} else if line, err := f.FieldLine(); err == nil && f.mode == SchemaModeColumn {
		f.identLabel.SetText(ident + " → " + f.GraphQLField() + "  ·  " + strings.TrimSpace(line))
	} else {
		f.identLabel.SetText(ident + " → " + f.GraphQLField())
	}
	f.setStatus(f.Valid())
}

// setStatus shows the validation note, or clears it when the form is valid.
func (f *ColumnSchemaForm) setStatus(err error) {
	if f.statusLabel == nil {
		return
	}
	msg := "" // the declared initial text; cleared again when the form is valid
	if err != nil {
		msg = err.Error()
	}
	f.statusLabel.SetText(msg)
}

// addEnumValue appends the value input's text (normalised) to the values
// list. Blank or duplicate values are ignored rather than stamped as empty
// rows.
func (f *ColumnSchemaForm) addEnumValue() {
	if f.enumValueInput == nil {
		return
	}
	v := schemapatch.ColumnIdent(f.enumValueInput.Text())
	if v == "" || indexOfString(normalizedEnumValues(f.enumValues), v) >= 0 {
		return
	}
	f.enumValues = append(f.enumValues, v)
	f.enumValueInput.SetText("")
	f.rebuildEnumRows()
	f.emit("EnumValues", append([]string(nil), f.enumValues...))
	f.refreshIdentLine()
}

// removeEnumValue drops one value from the list.
func (f *ColumnSchemaForm) removeEnumValue(v string) {
	kept := f.enumValues[:0]
	for _, e := range f.enumValues {
		if e != v {
			kept = append(kept, e)
		}
	}
	f.enumValues = kept
	f.rebuildEnumRows()
	f.emit("EnumValues", append([]string(nil), f.enumValues...))
	f.refreshIdentLine()
}

// normalizedEnumValues returns the list's usable values in order, deduped.
func normalizedEnumValues(vals []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range vals {
		n := schemapatch.ColumnIdent(v)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// rebuildEnumRows reloads the values list from the working copy, one row
// per value in order: the value plus a remove button.
//
// The rows are stamped from the template declared in
// column_schema_form.glimmer.go (the enumValues dataset); this only reloads
// the source, so it owns no composition.
func (f *ColumnSchemaForm) rebuildEnumRows() {
	f.EnumSource()
	f.enumSrc.SetAll(normalizedEnumValues(f.enumValues))
}

// EnumSource serves the enum values list's rows: one per normalised value. The
// source is created on first use (Build's bindData asks for it before wire runs)
// and then only reloaded, so the rows follow the values.
func (f *ColumnSchemaForm) EnumSource() data.PagedSource[data.Row] {
	if f.enumRows == nil {
		f.enumSrc = data.NewStrings()
		f.enumRows = data.NewStringsRows(f.enumSrc)
	}
	return f.enumRows
}

// removeEnumRow is the remove button's wire: the row's value column arrives as an any.
func (f *ColumnSchemaForm) removeEnumRow(value any) {
	if v, ok := value.(string); ok {
		f.removeEnumValue(v)
	}
}
