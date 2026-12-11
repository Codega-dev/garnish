package pages

import (
	"fmt"
	"reflect"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/widgetschema"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// inspectorDeleteButton is the standard inspector row-delete affordance: a
// circular icon button with the Material "delete" (trash) glyph. It replaces a
// bare "✕"-label Button — the UI font has no ✕ glyph, so that rendered as a
// tofu box on a filled button. onClick fires on press.
func inspectorDeleteButton(id string, onClick func()) *inputs.Button {
	del := inputs.NewButton(id, "")
	del.SetVariant(theme.ButtonIcon)
	del.SetStartIcon(theme.IconDelete)
	del.SubscribeClicked(func() { onClick() })
	return del
}

// renderTreeShape renders a "tree-shape" property: a slice field whose
// element is a named struct (widgetschema marks these with Field.Element).
// The editor is a list of rows — one per element — each row a horizontal
// strip of inline editors for the element's scalar/enum fields plus an [✕]
// delete button. A [+ Add] row appends a new element. When the element type
// has its own tree-shape field, that nests recursively below the row.
//
// Data lives in node.Props under the field's Go name (CamelCase) as a
// []interface{} of map[string]interface{} — the same JSON-shaped form the
// rest of the inspector uses. The first time the field is edited, if the
// prop is absent, it is seeded from the live widget's current value via
// reflection (so a freshly-dropped widget shows its constructor defaults).
//
// onChange fires after any mutation so the canvas rebuilds the live widget.
// Structural mutations (add/delete a row) also rebuild this editor in place
// so the inspector reflects the new row count immediately — without a full
// inspector rebuild, which would interrupt any text input being edited
// elsewhere.
func renderTreeShape(f widgetschema.Field, node *models.NodeJSON, live core.Widget, onChange func(), paletteTypes []string) core.Widget {
	return renderTreeShapeOpts(f, node, live, onChange, false, paletteTypes)
}

func renderTreeShapeOpts(f widgetschema.Field, node *models.NodeJSON, live core.Widget, onChange func(), canvasManaged bool, paletteTypes []string) core.Widget {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	rows := treeShapeRows(node, f.Name, live, f.Get)
	return renderTreeLevel(treeLevelCtx{
		idPrefix:      "ip_ts_" + f.Name,
		label:         f.Name,
		element:       f.Element,
		canvasManaged: canvasManaged,
		paletteTypes:  paletteTypes,
		get:           func() []interface{} { return rows },
		set: func(v []interface{}) {
			node.Props[f.Name] = v
			rows = v
			if onChange != nil {
				onChange()
			}
		},
	})
}

// renderStringList renders a []string field as a vertical list of text
// inputs — one per element — each with an [✕] delete button, plus a
// [+ Add] row that appends a new empty string. It's the degenerate
// tree-shape: a list whose element is a bare string rather than a struct.
//
// Data lives in node.Props under the field's Go name as a []interface{}
// of strings (so it JSON-round-trips); seeded from the live widget's
// current slice via reflection when the prop is absent. onChange fires
// after each mutation; add/delete also rebuild this editor in place.
func renderStringList(f widgetschema.Field, node *models.NodeJSON, live core.Widget, onChange func()) core.Widget {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	get := func() []interface{} {
		if raw, ok := node.Props[f.Name]; ok {
			return nodeops.AsInterfaceSlice(raw)
		}
		seeded := seedStringSliceFromLive(live, f.Get)
		node.Props[f.Name] = seeded
		return seeded
	}
	set := func(v []interface{}) {
		node.Props[f.Name] = v
		if onChange != nil {
			onChange()
		}
	}

	idPrefix := "ip_sl_" + f.Name
	box := plainBox(idPrefix)
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))

	var rebuild func()
	rebuild = func() {
		box.ClearChildren()
		box.AddChild(sectionHeader(idPrefix+"_hdr", f.Name))
		entries := get()
		for i := range entries {
			idx := i
			row := plainBox(fmt.Sprintf("%s_row_%d", idPrefix, idx))
			row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))

			ti := inspectorTextInput(fmt.Sprintf("%s_v_%d", idPrefix, idx))
			ti.SetText(entryStringAt(get(), idx))
			ti.SubscribeChanged(func(v string) {
				cur := get()
				if idx < 0 || idx >= len(cur) {
					return
				}
				cur[idx] = v
				set(cur)
			})
			row.AddChild(ti)

			del := inspectorDeleteButton(fmt.Sprintf("%s_del_%d", idPrefix, idx), func() {
				cur := get()
				if idx < 0 || idx >= len(cur) {
					return
				}
				set(append(append([]interface{}{}, cur[:idx]...), cur[idx+1:]...))
				rebuild()
			})
			row.AddChild(del)
			box.AddChild(row)
		}
		add := inputs.NewButton(idPrefix+"_add", "+ Add "+strings.ToLower(singular(f.Name)))
		add.SetVariant(theme.ButtonText)
		add.SubscribeClicked(func() {
			set(append(append([]interface{}{}, get()...), ""))
			rebuild()
		})
		box.AddChild(add)
		relayoutTreeBox(box)
	}
	rebuild()
	return box
}

// entryStringAt returns entries[idx] as a string, or "" when out of range
// or not a string.
func entryStringAt(entries []interface{}, idx int) string {
	if idx < 0 || idx >= len(entries) {
		return ""
	}
	s, _ := entries[idx].(string)
	return s
}

// seedStringSliceFromLive reflects over get(live) — expected to be a
// []string — and returns its elements as a []interface{} of strings.
// Returns an empty slice when live is nil or the value isn't a string
// slice.
func seedStringSliceFromLive(live core.Widget, get func(core.Widget) any) []interface{} {
	if live == nil || get == nil {
		return []interface{}{}
	}
	v := reflect.ValueOf(get(live))
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice || v.Type().Elem().Kind() != reflect.String {
		return []interface{}{}
	}
	out := make([]interface{}, 0, v.Len())
	for i := 0; i < v.Len(); i++ {
		out = append(out, v.Index(i).String())
	}
	return out
}

// treeLevelCtx bundles what one nesting level of the tree editor needs:
// the element schema for this level, a getter/setter for the slice at
// this level, and id/label strings for the widgets it builds.
type treeLevelCtx struct {
	idPrefix string
	label    string
	element  []widgetschema.Field
	get      func() []interface{}
	set      func([]interface{})
	// canvasManaged drops the trailing "+ Add …" button AND the per-row
	// "✕" delete button at every nesting level reached from this ctx —
	// used by Tree/Table/List rows + Columns and ButtonGroup members,
	// where the canvas already exposes the equivalent affordance (hover
	// "✕" on Tree rows, "+" header slot for columns, right-click "Add
	// child" / "Delete …" menus). renderTreeRow propagates this flag
	// into the nested ctx it builds for sub-tree-shape fields so a
	// canvas-managed editor stays button-free all the way down.
	canvasManaged bool
	// headerless suppresses the section header at this level. Set on
	// the nested ctx renderTreeRow builds for canvas-managed sub-shapes
	// so a Tree row's Children sub-editor doesn't show a "Children" label
	// between rows — the indent + per-row layout already reads as nesting.
	headerless bool
	// paletteTypes is the flat list of widget type names valid as a cell
	// content type for a TreeColumn — populated only at the top inspector
	// entry (RenderInspectorBody has the palette knowledge) and propagated
	// into nested levels unchanged. buildElementEditor consults it when
	// ef.Name == "CellType" to render an Autocomplete instead of a bare
	// TextInput so the user can pick from input / display / custom
	// widgets (FreeSolo so unknown / future-typed names still commit).
	paletteTypes []string
}

// relayoutTreeBox re-runs layout from the topmost ancestor after an in-place
// rebuild. ClearChildren/AddChild only mark for repaint -- they never
// re-arrange (see Canvas.relayout) -- so without this, added rows and the
// trailing add button keep stale bounds until the next full layout and the
// button renders clipped at the panel edge. Skips never-laid-out trees
// (zero bounds): the enclosing panel layout arranges those on its own pass.
func relayoutTreeBox(box core.Widget) {
	root := box
	for {
		par := root.Parent()
		if par == nil {
			break
		}
		root = par
	}
	if b := root.Bounds(); b.W > 0 && b.H > 0 {
		root.Layout(b)
	}
}

// renderTreeLevel builds the UI for one slice of struct entries: a header,
// a row per entry, and an add button. The returned box rebuilds itself in
// place on add/delete so the editor stays in sync without a full inspector
// rebuild. Recursion happens inside the per-row build when an element field
// is itself tree-shape.
func renderTreeLevel(ctx treeLevelCtx) core.Widget {
	box := plainBox(ctx.idPrefix)
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))

	var rebuild func()
	rebuild = func() {
		box.ClearChildren()
		if !ctx.headerless {
			box.AddChild(sectionHeader(ctx.idPrefix+"_hdr", ctx.label))
		}
		entries := ctx.get()
		for i := range entries {
			box.AddChild(renderTreeRow(ctx, i, rebuild))
		}
		if !ctx.canvasManaged {
			box.AddChild(renderAddButton(ctx, rebuild))
		}
		relayoutTreeBox(box)
	}
	rebuild()
	return box
}

// renderTreeRow renders one element entry: a single horizontal strip of
// inline editors for the element's scalar/enum fields followed by a delete
// button, plus (below, full width) recursive sub-editors for any tree-shape
// fields. rebuildParent rebuilds the enclosing level after add/delete.
func renderTreeRow(ctx treeLevelCtx, idx int, rebuildParent func()) core.Widget {
	rowID := fmt.Sprintf("%s_row_%d", ctx.idPrefix, idx)
	entry := entryMap(ctx.get(), idx)
	if entry == nil {
		return plainBox(rowID)
	}

	// Split fields into inline scalars and nested tree-shape fields.
	var nested []widgetschema.Field
	var scalars []widgetschema.Field
	for _, ef := range ctx.element {
		if ef.Element != nil {
			nested = append(nested, ef)
		} else {
			scalars = append(scalars, ef)
		}
	}

	// The scalar editors + (optional) delete button on one horizontal row.
	// Each scalar is wrapped in a [label, editor] vertical stack so its
	// field name sits above the control — the bool field name otherwise
	// had to live inside the checkbox itself, where "Sortable" /
	// "Resizable" clipped to "Sorta" / "Resiz" at the inspector's natural
	// pane width. Canvas-managed shapes drop the trailing "✕" because the
	// canvas already exposes a delete affordance (hover-trash on Tree
	// rows, right-click menu on columns / members). When there are no
	// nested fields, this row IS the whole thing — no wrapper box.
	strip := plainBox(rowID)
	strip.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	for _, ef := range scalars {
		ed := buildElementEditor(rowID, ef, ctx.get, idx, ctx.set, ctx.paletteTypes)
		// Skip the labelledCell stack-label for editors that already carry
		// their own field-name affordance — int/float NumberInputs and
		// string TextInputs float the label into the outlined border.
		// Stacking a second label above would just duplicate the name.
		cellLabel := ef.Name
		if len(ef.EnumOptions) == 0 {
			switch elementEditorKind(ef.GoType) {
			case editInt, editFloat, editString:
				cellLabel = ""
			}
		}
		strip.AddChild(labelledCell(rowID, ef.Name, cellLabel, ed))
	}
	if !ctx.canvasManaged {
		// Delete button gets the same vertical wrapper with a blank label
		// so the trailing ✕ stays aligned with the editor row beneath the
		// labels.
		strip.AddChild(labelledCell(rowID, "_del", "", renderDeleteButton(ctx, idx, rowID, rebuildParent)))
	}
	if len(nested) == 0 {
		return strip
	}

	// Has nested tree-shape fields: stack the strip over each nested editor.
	// Propagate canvasManaged so a Tree row's Children sub-editor also drops
	// its add/delete buttons — the canvas's right-click "Add child" / hover
	// "✕" covers that level too. headerless is set on nested levels of a
	// canvas-managed shape: a "Children" section header between rows reads
	// as noise when the indentation already conveys nesting, so the user
	// asked for it gone.
	nestedHeaderless := ctx.canvasManaged
	box := plainBox(rowID + "_box")
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	box.AddChild(strip)
	for _, ef := range nested {
		ef := ef
		box.AddChild(renderTreeLevel(treeLevelCtx{
			idPrefix:      fmt.Sprintf("%s_%s", rowID, ef.Name),
			label:         ef.Name,
			element:       ef.Element,
			canvasManaged: ctx.canvasManaged,
			headerless:    nestedHeaderless,
			paletteTypes:  ctx.paletteTypes,
			get: func() []interface{} {
				e := entryMap(ctx.get(), idx)
				if e == nil {
					return nil
				}
				return nodeops.AsInterfaceSlice(e[ef.Name])
			},
			set: func(v []interface{}) {
				e := entryMap(ctx.get(), idx)
				if e == nil {
					return
				}
				e[ef.Name] = v
				ctx.set(ctx.get())
			},
		}))
	}
	return box
}

// labelledCell wraps editor in a [label, editor] vertical stack so every
// scalar in a tree-row strip carries its field name directly above the
// control. The label is empty-skip safe: passing "" yields a blank-text
// label that still occupies the label slot's vertical height, keeping the
// editor row aligned with siblings that do have a label (used by the
// trailing delete button).
func labelledCell(rowID, suffix, label string, editor core.Widget) core.Widget {
	box := plainBox(fmt.Sprintf("%s_cell_%s", rowID, suffix))
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0.5)))
	lbl := inputs.NewLabel(fmt.Sprintf("%s_lbl_%s", rowID, suffix), label)
	box.AddChild(lbl)
	box.AddChild(editor)
	return box
}

// buildElementEditor returns the bare editor widget for a non-tree-shape
// element field — no field-name label of its own; the caller wraps it in
// a labelledCell. Mutations write the new value into the entry map at idx
// and call the level's set (which persists + fires onChange). A scalar
// edit does NOT rebuild the row — the value is already in the entry map
// and the live widget gets it via onChange — so a text input keeps focus
// while you type.
func buildElementEditor(rowID string, ef widgetschema.Field, get func() []interface{}, idx int, set func([]interface{}), paletteTypes []string) core.Widget {
	id := fmt.Sprintf("%s_%s", rowID, ef.Name)
	commit := func(v interface{}) {
		e := entryMap(get(), idx)
		if e == nil {
			return
		}
		e[ef.Name] = v
		set(get())
	}
	// CellType picks the widget type that backs a column's default cell;
	// the value must round-trip as a Go-source string ("Label", "Button",
	// "ColorField", a project widget name) so a free-text Autocomplete
	// (FreeSolo so unknown / future-typed names still commit) over the
	// designer's palette types is the right MUI parallel. Falls back to
	// the generic string editor when paletteTypes is empty (tests that
	// call buildElementEditor directly without threading the palette).
	if ef.Name == "CellType" && len(paletteTypes) > 0 {
		ac := inputs.NewComboBox(id, paletteTypes)
		ac.SetComboVariant(inputs.ComboFreeSolo)
		ac.Trigger().SetLabel(ef.Name)
		ac.SetValue(entryString(get(), idx, ef.Name))
		ac.SubscribeChanged(func(ev inputs.ComboChangeEvent) { commit(ev.Value) })
		return ac
	}
	if len(ef.EnumOptions) > 0 {
		names := make([]string, len(ef.EnumOptions))
		for i, opt := range ef.EnumOptions {
			names[i] = opt.Name
		}
		cmb := inputs.NewComboBox(id, names)
		cmb.Selected = elementEnumSelectedIndex(ef, get(), idx)
		cmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			for _, opt := range ef.EnumOptions {
				if opt.Name == ev.Value {
					commit(int(opt.Value))
					return
				}
			}
		})
		return cmb
	}
	switch elementEditorKind(ef.GoType) {
	case editBool:
		// Empty checkbox label — the labelledCell wrapper renders the field
		// name above the box. A label inside the checkbox would clip at
		// narrow widths (the original "Sortable" / "Resizable" became
		// "Sorta" / "Resiz").
		cb := inputs.NewCheckbox(id, []string{""})
		if entryBool(get(), idx, ef.Name) {
			cb.Selected[0] = true
		}
		cb.SubscribeChanged(func(sel []int) { commit(len(sel) > 0) })
		return cb
	case editInt:
		n := labelledNumberField(id, inspectorIntDigits, ef.Name)
		n.Decimals = 0
		n.Step = 1
		n.SetValue(float64(entryInt(get(), idx, ef.Name)))
		n.SubscribeChanged(func(v float64) { commit(int(v)) })
		return n
	case editFloat:
		n := labelledNumberField(id, inspectorFloatDigits, ef.Name)
		n.Decimals = 2
		n.Step = 0.1
		n.SetValue(entryFloat(get(), idx, ef.Name))
		n.SubscribeChanged(func(v float64) { commit(v) })
		return n
	default: // editString and anything we don't specifically handle
		ti := inputs.NewTextInput(id)
		// Floating label inside the outlined border, matching the int /
		// float NumberInputs — the labelledCell wrapper drops its stacked
		// label for editString so the field name reads in one place
		// (notched into the top border) instead of as plain text above.
		ti.SetLabel(ef.Name)
		ti.SetText(entryString(get(), idx, ef.Name))
		ti.SubscribeChanged(func(v string) { commit(v) })
		return ti
	}
}

func renderAddButton(ctx treeLevelCtx, rebuildParent func()) core.Widget {
	btn := inputs.NewButton(ctx.idPrefix+"_add", "+ Add "+strings.ToLower(singular(ctx.label)))
	btn.SetVariant(theme.ButtonText)
	btn.SubscribeClicked(func() {
		ctx.set(append(append([]interface{}{}, ctx.get()...), newElementEntry(ctx.element)))
		if rebuildParent != nil {
			rebuildParent()
		}
	})
	return btn
}

func renderDeleteButton(ctx treeLevelCtx, idx int, rowID string, rebuildParent func()) core.Widget {
	return inspectorDeleteButton(rowID+"_del", func() {
		cur := ctx.get()
		if idx < 0 || idx >= len(cur) {
			return
		}
		ctx.set(append(append([]interface{}{}, cur[:idx]...), cur[idx+1:]...))
		if rebuildParent != nil {
			rebuildParent()
		}
	})
}

// elementEnumSelectedIndex returns the index into ef.EnumOptions to pre-
// select for the enum field ef inside the entry at idx. Tolerates the
// three shapes the stored value can take: the option Name (string), an
// integer matching opt.Value (any int kind, after JSON round-trip), or
// the seeded raw enum value (a named int type — reached via reflect so
// `inputs.ColumnAlign(0)` matches opt.Value=0). Returns 0 when nothing
// matches, so a freshly-added row defaults to the first option.
func elementEnumSelectedIndex(ef widgetschema.Field, entries []interface{}, idx int) int {
	cur := entryMap(entries, idx)
	if cur == nil {
		return 0
	}
	raw := cur[ef.Name]
	if s, ok := raw.(string); ok {
		for i, opt := range ef.EnumOptions {
			if opt.Name == s {
				return i
			}
		}
		return 0
	}
	var n int64
	if rv := reflect.ValueOf(raw); rv.IsValid() && rv.Kind() >= reflect.Int && rv.Kind() <= reflect.Int64 {
		n = rv.Int()
	} else {
		n = int64(coerceInt(raw))
	}
	for i, opt := range ef.EnumOptions {
		if opt.Value == n {
			return i
		}
	}
	return 0
}

// --- editor-kind dispatch for element fields -------------------------------

type elementEditKind int

const (
	editString elementEditKind = iota
	editBool
	editInt
	editFloat
)

// elementEditorKind maps a Go syntactic type string to the editor kind to
// use inside a tree-shape row. This is intentionally narrow — element
// fields are simple by construction (pure-data structs). Enum types and
// wrapper types (icon names, widget-type names) are handled by a later
// pass; until then they fall through to a text input, which is harmless.
func elementEditorKind(goType string) elementEditKind {
	switch goType {
	case "bool":
		return editBool
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		return editInt
	case "float32", "float64":
		return editFloat
	default:
		return editString
	}
}

// --- prop / entry-map accessors --------------------------------------------

// treeShapeRows returns the slice of entry maps for fieldName, seeding it
// from the live widget's current value (via reflection on the typed slice
// returned by get) when the prop is absent. The seeded slice is written
// back into props so subsequent edits mutate it in place.
func treeShapeRows(node *models.NodeJSON, fieldName string, live core.Widget, get func(core.Widget) any) []interface{} {
	if raw, ok := node.Props[fieldName]; ok {
		return nodeops.AsInterfaceSlice(raw)
	}
	seeded := widgets.SeedFromLive(live, get)
	node.Props[fieldName] = seeded
	return seeded
}

// newElementEntry builds a fresh entry map for an "Add" action: every
// scalar field gets its zero value, every nested tree-shape field gets an
// empty slice. Keyed by field name so it round-trips through the same
// accessors used for loaded data.
func newElementEntry(element []widgetschema.Field) map[string]interface{} {
	m := map[string]interface{}{}
	for _, ef := range element {
		if ef.Element != nil {
			m[ef.Name] = []interface{}{}
			continue
		}
		switch elementEditorKind(ef.GoType) {
		case editBool:
			m[ef.Name] = false
		case editInt:
			m[ef.Name] = 0
		case editFloat:
			m[ef.Name] = 0.0
		default:
			m[ef.Name] = ""
		}
	}
	return m
}

func entryMap(entries []interface{}, idx int) map[string]interface{} {
	if idx < 0 || idx >= len(entries) {
		return nil
	}
	m, _ := entries[idx].(map[string]interface{})
	return m
}

func entryString(entries []interface{}, idx int, key string) string {
	if e := entryMap(entries, idx); e != nil {
		if s, ok := e[key].(string); ok {
			return s
		}
	}
	return ""
}

func entryBool(entries []interface{}, idx int, key string) bool {
	if e := entryMap(entries, idx); e != nil {
		if b, ok := e[key].(bool); ok {
			return b
		}
	}
	return false
}

func entryInt(entries []interface{}, idx int, key string) int {
	if e := entryMap(entries, idx); e != nil {
		return coerceInt(e[key])
	}
	return 0
}

func entryFloat(entries []interface{}, idx int, key string) float64 {
	if e := entryMap(entries, idx); e != nil {
		return coerceFloat(e[key])
	}
	return 0
}

// coerceInt accepts the numeric shapes a prop value can take after JSON
// or Go-API round-trips (int, int64, float64) and returns an int. Other
// types yield 0.
func coerceInt(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int8:
		return int(n)
	case int16:
		return int(n)
	case int32:
		return int(n)
	case int64:
		return int(n)
	case uint:
		return int(n)
	case uint8:
		return int(n)
	case uint16:
		return int(n)
	case uint32:
		return int(n)
	case uint64:
		return int(n)
	case float32:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func coerceFloat(v interface{}) float64 {
	switch n := v.(type) {
	case float32:
		return float64(n)
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}

// --- small UI helpers ------------------------------------------------------

// plainBox returns a bare BaseWidget with no chrome (no background, no
// border) — used for the invisible layout wrappers the inspector stacks, so
// nesting doesn't paint a stack of views. (inputs.Container would draw
// themed chrome; that's what made the Columns editor look like nested
// rounded cards.)
func plainBox(id string) *core.BaseWidget {
	return core.NewBaseWidget(id)
}

// singular strips a trailing "s" from a section label so the add button
// reads "+ Add column" rather than "+ Add columns". Conservative: leaves
// labels that don't end in a plain "s" untouched, and never reduces a
// label to the empty string.
func singular(label string) string {
	if len(label) > 1 && strings.HasSuffix(label, "s") && !strings.HasSuffix(label, "ss") {
		return label[:len(label)-1]
	}
	return label
}
