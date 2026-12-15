package cards

import (
	"fmt"
	"log"
	"reflect"
	"strconv"
	"strings"

	"example.com/garnish/app/enumcodec"
	"example.com/garnish/app/glimmervariantsrc"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// This file gives the Variants panel's Fields / Style tables real inline
// editing with write-back to the live catalog registry (the single source of
// truth). It mirrors the designer's VariantsPanel editors (pages/variants_edit.go)
// but is built on the glimmer FieldSpec set the widget already enumerates, plus
// widgetschema/enumcodec for the enum option vocabulary.
//
// Editing rule: built-in variants are read-only (their cells render disabled /
// as labels); a project (custom) variant is editable. An edit re-registers the
// variant and fires OnChange, but does NOT reload the source — reloading would
// rebuild the row under the cursor and steal a TextInput's focus mid-edit. The
// tables rebuild only on a variant switch (SetVariant), so a cell already shows
// the value the user just typed.

// writeStructuralFn is the glimmer-source-writer seam. It defaults to the real
// on-disk writer; tests override it so exercising a built-in edit never mutates
// the developer's glimmer checkout.
var writeStructuralFn = glimmervariantsrc.WriteStructural

// applyEdit mutates the current variant in the live catalog registry, honoring
// the dev gate for built-ins, and returns the updated variant plus whether it is
// an editable built-in (whose change must also be written to glimmer source).
//
// A custom variant re-registers via RegisterVariant (the normal path). A built-in
// — only reachable under DevEditGlimmerVariants — re-registers via
// RegisterBuiltinVariant so it KEEPS its BuiltIn flag and dodges the built-in-name
// collision RegisterVariant guards against. ok is false when the variant is
// missing or a built-in edit is not permitted.
func (v *Variants) applyEdit(mut func(*catalog.Variant)) (vr catalog.Variant, ok, builtin bool) {
	vr, found := catalog.LookupVariant(v.base, v.variantName)
	if !found {
		return catalog.Variant{}, false, false
	}
	if vr.BuiltIn && !DevEditGlimmerVariants {
		return catalog.Variant{}, false, false
	}
	mut(&vr)
	if vr.BuiltIn {
		_ = catalog.TryRegisterBuiltinVariant(vr)
	} else {
		_ = catalog.TryRegisterVariant(vr)
	}
	v.fireChange()
	return vr, true, vr.BuiltIn
}

// editVariant applies a STRUCTURAL mutation (field override / inspector toggle)
// to the current variant. For an editable built-in it also writes the change back
// into glimmer's variants_builtin.go (dev mode).
func (v *Variants) editVariant(mut func(*catalog.Variant)) {
	vr, ok, builtin := v.applyEdit(mut)
	if ok && builtin {
		v.persistStructural(vr)
	}
}

// persistStructural renders vr's full structural state (field overrides,
// including style-field overrides, + inspector allow-list + descendant
// rules) to source fragments and writes it into glimmer's variants_builtin.go.
// It is a best-effort dev convenience: if a field-override value can't be
// rendered as Go source, the on-disk write is skipped (the edit is already
// live in the in-memory registry) and the reason is logged.
func (v *Variants) persistStructural(vr catalog.Variant) {
	overrides, ok := v.renderOverrides(vr)
	if !ok {
		return
	}
	descendants, ok := v.renderDescendants(vr)
	if !ok {
		return
	}
	edit := glimmervariantsrc.StructuralEdit{
		Base:            v.base,
		Name:            vr.Name,
		Summary:         vr.Summary,
		Overrides:       overrides,
		InspectorFields: vr.InspectorFields,
		Descendants:     descendants,
	}
	if err := writeStructuralFn(edit); err != nil {
		log.Printf("garnish: persist %s/%s structure: %v", v.base, vr.Name, err)
	}
}

// renderOverrides converts vr.FieldOverrides into source fragments, formatting
// each value as a Go expression via the field's schema (enums resolve to their
// package-qualified const name). ok is false if any value can't be rendered, so
// the caller skips the source write rather than emit a malformed literal.
func (v *Variants) renderOverrides(vr catalog.Variant) ([]glimmervariantsrc.Override, bool) {
	schema := widgetschemaFieldsFor(v.base)
	out := make([]glimmervariantsrc.Override, 0, len(vr.FieldOverrides))
	for _, fo := range vr.FieldOverrides {
		expr, ok := renderOverrideValue(v.base, schema[fo.Field], fo.Value)
		if !ok {
			log.Printf("garnish: cannot render override %s.%s=%v as Go source; skipping source write", v.base, fo.Field, fo.Value)
			return nil, false
		}
		out = append(out, glimmervariantsrc.Override{Field: fo.Field, ValueExpr: expr})
	}
	return out, true
}

// renderDescendants converts vr.Descendants into source fragments: each
// rule's overrides render against the CHILD base's schema (enum consts
// qualify against the child's package, not the variant's base). ok is
// false if any value can't be rendered — same skip-the-write contract
// as renderOverrides, so a dev edit never erases rules it can't spell.
func (v *Variants) renderDescendants(vr catalog.Variant) ([]glimmervariantsrc.DescendantEdit, bool) {
	out := make([]glimmervariantsrc.DescendantEdit, 0, len(vr.Descendants))
	for _, d := range vr.Descendants {
		schema := widgetschemaFieldsFor(d.Base)
		de := glimmervariantsrc.DescendantEdit{Role: d.Role, Base: d.Base}
		for _, fo := range d.Overrides {
			expr, ok := renderOverrideValue(d.Base, schema[fo.Field], fo.Value)
			if !ok {
				log.Printf("garnish: cannot render descendant override %s.%s=%v as Go source; skipping source write", d.Base, fo.Field, fo.Value)
				return nil, false
			}
			de.Overrides = append(de.Overrides, glimmervariantsrc.Override{Field: fo.Field, ValueExpr: expr})
		}
		out = append(out, de)
	}
	return out, true
}

// setVariantFieldOverride records field=val on the variant (replacing any
// existing override for that field). Pure helper mirroring the designer's
// setFieldOverride.
func setVariantFieldOverride(v *catalog.Variant, field string, val any) {
	for i := range v.FieldOverrides {
		if v.FieldOverrides[i].Field == field {
			v.FieldOverrides[i].Value = val
			return
		}
	}
	v.FieldOverrides = append(v.FieldOverrides, catalog.FieldOverride{Field: field, Value: val})
}

// toggleVariantShow sets whether CONTENT field is shown in an instance's
// inspector. contentFields is every content field name in declared order and
// shownNow is the subset the Variants tab currently renders checked — the state
// the user is editing. The result is written back as an explicit content
// allow-list, with the variant's STYLE entries carried through untouched.
//
// Two things this must not do, both of which silently corrupted variants:
//
//   - Rebuild the list from content names alone. InspectorFields holds BOTH
//     halves (style names are the opt-in list toggleVariantStyleShow writes), so
//     filtering it through contentFields erased every style opt-in the moment
//     any content checkbox was clicked — and under DevEditGlimmerVariants that
//     erasure was persisted straight into glimmer's source. The inspector's
//     Style section then had nothing to show for that variant ever again.
//
//   - Seed from "every content field" when the list is empty, or normalise a
//     full list back to nil. Empty does NOT mean "show all": it means "no list
//     configured", and both readers then fall back to the heuristic that hides a
//     field the variant CONTROLS (effective value ≠ default). Round-tripping
//     through nil therefore changed which fields show. Seeding from shownNow —
//     what the checkboxes actually read — makes a toggle edit exactly the row it
//     is on and leave every other row where the user sees it.
func toggleVariantShow(v *catalog.Variant, field string, on bool, contentFields []string, shownNow map[string]bool) {
	isContent := make(map[string]bool, len(contentFields))
	for _, f := range contentFields {
		isContent[f] = true
	}
	shown := make(map[string]bool, len(shownNow)+1)
	for f, ok := range shownNow {
		if ok && isContent[f] {
			shown[f] = true
		}
	}
	if on {
		shown[field] = true
	} else {
		delete(shown, field)
	}

	// Preserve the existing entries' order (so a dev-mode source write is a
	// minimal diff), then append content fields the list didn't name yet.
	out := make([]string, 0, len(v.InspectorFields)+1)
	kept := map[string]bool{}
	for _, f := range v.InspectorFields {
		if !isContent[f] {
			out = append(out, f) // style opt-in — not this toggle's business
			kept[f] = true
			continue
		}
		if shown[f] {
			out = append(out, f)
			kept[f] = true
		}
	}
	for _, f := range contentFields {
		if shown[f] && !kept[f] {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		v.InspectorFields = nil
		return
	}
	v.InspectorFields = out
}

// toggleVariantStyleShow adds or removes a STYLE field from the variant's
// InspectorFields. Unlike content fields (toggleVariantShow, "empty = show
// all"), style fields are pure opt-in: hidden from an instance's inspector
// unless explicitly listed. So this edits the list directly, and a style field's
// presence never activates content-field filtering (the inspector's kind-aware
// filter treats a list of only style names as "all content shown + these
// styles").
func toggleVariantStyleShow(v *catalog.Variant, field string, on bool) {
	out := make([]string, 0, len(v.InspectorFields)+1)
	found := false
	for _, f := range v.InspectorFields {
		if f == field {
			found = true
			if on {
				out = append(out, f)
			}
			continue
		}
		out = append(out, f)
	}
	if on && !found {
		out = append(out, field)
	}
	if len(out) == 0 {
		v.InspectorFields = nil
		return
	}
	v.InspectorFields = out
}

// styleShowCell is the Style table's Show checkbox: whether the style field is
// surfaced in an instance's inspector (opt-in). Commits through
// toggleVariantStyleShow.
func (v *Variants) styleShowCell(id, field string, shown, owned bool) core.Widget {
	return checkboxCell(id, shown, owned, showColW, func(on bool) {
		v.editVariant(func(vr *catalog.Variant) { toggleVariantStyleShow(vr, field, on) })
	})
}

// renderOverrideValue formats a FieldOverride value as the Go expression a
// glimmer source literal needs. Scalars render directly; an enum-typed value
// resolves to its package-qualified const name via the field's schema. ok is
// false when the value's type isn't handled (the caller then skips the source
// write, keeping the edit live only in memory).
func renderOverrideValue(base string, sf widgetschema.Field, val any) (string, bool) {
	switch x := val.(type) {
	case bool:
		return strconv.FormatBool(x), true
	case string:
		return strconv.Quote(x), true
	case int:
		return strconv.Itoa(x), true
	case int64:
		return strconv.FormatInt(x, 10), true
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64), true
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32), true
	case theme.ColorValue:
		return glimmervariantsrc.ColorValueExpr(x), true
	case theme.DimValue:
		return glimmervariantsrc.DimValueExpr(x), true
	case theme.SpaceValue:
		return glimmervariantsrc.SpaceValueExpr(x), true
	}
	// Enum: a named integer type — match it to its const name through the schema.
	if len(sf.EnumOptions) > 0 && enumcodec.Registered(sf.GoType) {
		if ord, ok := enumcodec.Ordinal(sf.GoType, val); ok {
			for _, o := range sf.EnumOptions {
				if int(o.Value) == ord {
					return qualifyEnumConst(base, sf.GoType, o.Name), true
				}
			}
		}
	}
	return "", false
}

// qualifyEnumConst returns the enum const name qualified with its package unless
// that package is the same one the target source file lives in (where a
// same-package const is written bare). goType is the schema's package-qualified
// type name (e.g. "theme.TextInputVariant", "inputs.ChipVariant").
func qualifyEnumConst(base, goType, name string) string {
	pkg := ""
	if i := strings.Index(goType, "."); i >= 0 {
		pkg = goType[:i]
	}
	if pkg == "" || pkg == packageForBase(base) {
		return name
	}
	return pkg + "." + name
}

// packageForBase names the glimmer package whose variants_builtin.go registers
// base's built-in variants — used to decide enum-const qualification. Every
// handled file is package inputs, so it doubles as the target file's own
// package: an inputs-owned const (SelectableSizeSmall) emits bare, a theme
// const qualified. A base missing here emits its consts package-qualified,
// which fails to compile in a same-package file — add the base when a new
// inputs-owned enum reaches a descendant override.
func packageForBase(base string) string {
	switch base {
	case "Button", "Checkbox", "Chip", "TextInput", "ButtonGroup", "ComboBox", "NumberInput", "RadioButton", "Tree",
		"Badge", "Avatar", "NotificationList", "Skeleton", "Separator", // display widgets folded into inputs
		"Container", "TabView", "Drawer": // containers folded into inputs
		return "inputs"
	}
	return ""
}

// checkboxCell builds a single-box checkbox reflecting checked. When editable
// it commits through onToggle; otherwise it renders disabled (state visible,
// inert) — the read-only affordance for a built-in variant.
func checkboxCell(id string, checked, editable bool, w int, onToggle func(bool)) core.Widget {
	cb := inputs.NewCheckbox(id, []string{""})
	cb.Options = []string{""}
	if checked {
		cb.Selected = map[int]bool{0: true}
	}
	cb.Enabled = editable
	cb.SetFixedSize(w, 0)
	if editable && onToggle != nil {
		cb.SubscribeChanged(func(sel []int) { onToggle(len(sel) > 0 && sel[0] == 0) })
	}
	return cb
}

// fieldShowCell is the Fields table's Show checkbox: whether the field is
// surfaced in the inspector for instances using this variant.
//
// shownNow is the ONE map every row in this table shares, and each toggle writes
// its own row back into it. An edit deliberately does not reload the source (that
// would rebuild the row under the cursor), so without this the second checkbox
// clicked would re-apply the state captured before the first click and silently
// revert it.
func (v *Variants) fieldShowCell(id, field string, shown, owned bool, contentFields []string, shownNow map[string]bool) core.Widget {
	return checkboxCell(id, shown, owned, showColW, func(on bool) {
		shownNow[field] = on
		v.editVariant(func(vr *catalog.Variant) { toggleVariantShow(vr, field, on, contentFields, shownNow) })
	})
}

// fieldValueEditor returns the value editor for one field: a typed, write-back
// control for an owned variant, else a read-only rendering. sf is the field's
// widgetschema entry (for enum options), zero when the field isn't in the
// schema. Commits flow through commit (normally a setVariantFieldOverride
// edit); descendant-override editors pass their own nested commit.
//
// A field whose Default is not the Go type its FieldType's editor writes gets
// no committing editor at any ownership — the control would hand the field's
// Set a value of another type — and renders its value read-only instead.
func (v *Variants) fieldValueEditor(id string, f catalog.FieldSpec, sf widgetschema.Field, cur any, owned bool, commit func(val any)) core.Widget {
	if !editorTypeMatchesDefault(f) {
		return valueLabel(id, fmt.Sprintf("%v", cur))
	}
	switch f.Type {
	case catalog.FieldBool:
		b, _ := cur.(bool)
		return checkboxCell(id, b, owned, valueColW, func(on bool) {
			commit(on)
		})

	case catalog.FieldString:
		if !owned {
			return valueLabel(id, fmt.Sprintf("%v", cur))
		}
		ti := inputs.NewTextInput(id)
		ti.SetSize(theme.TextInputSizeSmall)
		// Table cells: the Tree grid supplies the chrome, so the editor is a
		// flush Bare cell (no fill/underline) rather than a form field.
		ti.SetVariant(theme.TextInputBare)
		if s, ok := cur.(string); ok {
			ti.SetText(s)
		}
		ti.SetFixedSize(valueColW, 0)
		ti.SubscribeChanged(func(text string) {
			commit(text)
		})
		return ti

	case catalog.FieldInt:
		if !owned {
			return valueLabel(id, fmt.Sprintf("%v", cur))
		}
		return v.numberEditor(id, cur, func(text string) {
			if n, err := strconv.Atoi(text); err == nil {
				commit(n)
			}
		})

	case catalog.FieldFloat:
		if !owned {
			return valueLabel(id, fmt.Sprintf("%v", cur))
		}
		return v.numberEditor(id, cur, func(text string) {
			if n, err := strconv.ParseFloat(text, 64); err == nil {
				commit(n)
			}
		})

	case catalog.FieldIcon:
		name, _ := cur.(string)
		if !owned {
			return valueLabel(id, name)
		}
		return iconPickerCell(id, name, valueColW, func(picked string) {
			commit(picked)
		})

	case catalog.FieldEnum:
		return v.enumEditor(id, f, sf, cur, owned, commit)

	case catalog.FieldColor:
		// A widget style field carrying a theme.ColorValue. cur is the EFFECTIVE
		// value (the widget's Get reports the derived token even while the slot is
		// unset), so the cell always shows a concrete, token-bound colour rather
		// than a blank — and editing it writes an override on the variant. This is
		// the unified styling path: colours are ordinary fields, not a separate
		// Style table.
		cv, _ := cur.(theme.ColorValue)
		if !owned {
			return valueLabel(id, cv.String())
		}
		cf := inputs.NewColorField(id)
		cf.SetVariant(theme.TextInputBare) // flush cell — the Tree grid is the chrome
		cf.SetSize(theme.TextInputSizeSmall)
		cf.SetColorValue(cv)
		cf.SetFixedSize(valueColW, 0)
		cf.SubscribeColorValueChanged(func(nv theme.ColorValue) {
			commit(nv)
		})
		return cf

	case catalog.FieldDim:
		dv, _ := cur.(theme.DimValue)
		if !owned {
			return valueLabel(id, strconv.Itoa(dv.Literal))
		}
		return v.numberEditor(id, dv.Literal, func(text string) {
			if n, err := strconv.Atoi(text); err == nil {
				commit(theme.DimValue{Literal: n})
			}
		})

	default:
		// Func / struct fields: read-only here. Show the value's rendering.
		return valueLabel(id, fmt.Sprintf("%v", cur))
	}
}

// numberEditor is a small text input seeded from a numeric value, committing on
// change through commit.
func (v *Variants) numberEditor(id string, cur any, commit func(string)) core.Widget {
	ti := inputs.NewTextInput(id)
	ti.SetSize(theme.TextInputSizeSmall)
	// Flush Bare cell — the Tree grid is the chrome (see fieldValueEditor).
	ti.SetVariant(theme.TextInputBare)
	ti.SetText(fmt.Sprintf("%v", cur))
	ti.SetFixedSize(valueColW, 0)
	ti.SubscribeChanged(commit)
	return ti
}

// enumEditor builds a dropdown over an enum field's options, storing the
// override as the field's typed value (via enumcodec) so ApplyVariant applies
// it. Falls back to a read-only label when the variant is a built-in, the enum
// has no registered codec / options, or the catalog field's enum is not the one
// the schema names (a name collision resolved to another field's schema, e.g.
// Chart.Shape). Commits flow through commit so descendant-override editors can
// nest values.
func (v *Variants) enumEditor(id string, f catalog.FieldSpec, sf widgetschema.Field, cur any, owned bool, commit func(val any)) core.Widget {
	if !owned || len(sf.EnumOptions) == 0 || !enumcodec.Registered(sf.GoType) || !enumOptionsMatchSchema(f, sf) {
		return valueLabel(id, enumDisplay(sf, cur))
	}
	labels := make([]string, len(sf.EnumOptions))
	for i, o := range sf.EnumOptions {
		labels[i] = enumOptionShort(sf.GoType, o.Name)
	}
	cb := inputs.NewComboBox(id, labels)
	// Flush Bare trigger so the dropdown reads as a table cell, not a form field.
	cb.Trigger().SetVariant(theme.TextInputBare)
	cb.SetFixedSize(valueColW, 0)
	if ord, ok := enumOrdinalSafe(sf.GoType, cur); ok {
		for i, o := range sf.EnumOptions {
			if int(o.Value) == ord {
				cb.SetSelected(i, true)
				break
			}
		}
	}
	cb.SubscribeChanged(func(e inputs.ComboChangeEvent) {
		if e.Index < 0 || e.Index >= len(sf.EnumOptions) {
			return
		}
		typed, ok := enumcodec.FromOrdinal(sf.GoType, int(sf.EnumOptions[e.Index].Value))
		if !ok {
			return
		}
		commit(typed)
	})
	return cb
}

// enumDisplay renders an enum value as its short option label for a read-only
// cell, falling back to the raw value.
func enumDisplay(sf widgetschema.Field, cur any) string {
	if ord, ok := enumOrdinalSafe(sf.GoType, cur); ok {
		for _, o := range sf.EnumOptions {
			if int(o.Value) == ord {
				return enumOptionShort(sf.GoType, o.Name)
			}
		}
	}
	return fmt.Sprintf("%v", cur)
}

// enumOptionShort strips the enum type-name prefix from a Go const so the
// dropdown reads "Large" rather than "ButtonSizeLarge".
func enumOptionShort(goType, name string) string {
	typeName := goType
	for i := len(goType) - 1; i >= 0; i-- {
		if goType[i] == '.' {
			typeName = goType[i+1:]
			break
		}
	}
	if len(name) > len(typeName) && len(typeName) > 0 && name[:len(typeName)] == typeName {
		return name[len(typeName):]
	}
	return name
}

// editorTypeMatchesDefault reports whether f.Default carries the Go type the
// editor for f.Type writes, so that offering the editor cannot hand the field's
// Set a value of another type. glimmer declares the Go types no FieldType
// carries — a list, a struct, a time.Time — as FieldString with a typed Default
// (its catalog-save-access rule); a text editor over such a field commits a
// plain string where the field expects the typed value, so those fields get a
// read-only cell instead. A nil Default carries no type to disagree with;
// FieldFunc has no determinate committed type. An enum's committed type is
// taken from its first option's value.
func editorTypeMatchesDefault(f catalog.FieldSpec) bool {
	if f.Default == nil {
		return true
	}
	if f.Type == catalog.FieldEnum {
		if len(f.Options) == 0 || f.Options[0].Value == nil {
			return true
		}
		return reflect.TypeOf(f.Default) == reflect.TypeOf(f.Options[0].Value)
	}
	return defaultMatchesEditorType(f.Type, f.Default)
}

// defaultMatchesEditorType reports whether def carries the Go type the editor
// for ft writes. It is the type half of the cell-build rule, for callers that
// hold a field's type and default but not its options: an enum's committed type
// comes from its options, so enums are left to the enum editor's own schema
// check (defaultMatchesEditorType treats one as having nothing to compare).
func defaultMatchesEditorType(ft catalog.FieldType, def any) bool {
	if def == nil {
		return true
	}
	dt := reflect.TypeOf(def)
	switch ft {
	case catalog.FieldString, catalog.FieldIcon:
		return dt == reflect.TypeOf("")
	case catalog.FieldBool:
		return dt == reflect.TypeOf(false)
	case catalog.FieldInt:
		return dt == reflect.TypeOf(0)
	case catalog.FieldFloat:
		return dt == reflect.TypeOf(float64(0))
	case catalog.FieldColor:
		return dt == reflect.TypeOf(theme.ColorValue{})
	case catalog.FieldDim:
		return dt == reflect.TypeOf(theme.DimValue{})
	default: // FieldEnum (options not carried here), FieldFunc, unknown
		return true
	}
}

// enumOrdinalSafe returns the ordinal of v under the enum named by goType, or
// ok=false when v is not that enum's concrete type. enumcodec.Ordinal asserts
// the value to the type it registered and panics on a mismatch; a catalog enum
// that resolves to a schema field of a different concrete type (a name
// collision, e.g. Chart.Shape's charts.FlowShape against the BaseWidget's
// render.ShapeRole) must not panic the cell build. The value's package-
// qualified type name is the form enumcodec registers enums under.
func enumOrdinalSafe(goType string, v any) (ord int, ok bool) {
	if v == nil || goType == "" || reflect.TypeOf(v).String() != goType {
		return 0, false
	}
	return enumcodec.Ordinal(goType, v)
}

// enumTypeMatchesSchema reports whether the schema enum named by goType is the
// enum sample's concrete type belongs to, by package-qualified type name. An
// empty goType or a nil sample has nothing to compare.
func enumTypeMatchesSchema(goType string, sample any) bool {
	if goType == "" || sample == nil {
		return true
	}
	return reflect.TypeOf(sample).String() == goType
}

// enumOptionsMatchSchema reports whether the catalog field's enum is the one
// the schema names: the first option's concrete type must equal sf.GoType. A
// catalog enum whose type differs from the schema's GoType (a name collision
// resolved to another field's schema) must not be edited through that schema's
// options or codec.
func enumOptionsMatchSchema(f catalog.FieldSpec, sf widgetschema.Field) bool {
	if len(f.Options) == 0 {
		return true
	}
	return enumTypeMatchesSchema(sf.GoType, f.Options[0].Value)
}

// widgetschemaFieldsFor returns the base widget's widgetschema fields keyed by
// name (for enum option lookup). The schema is keyed by the concrete Go type,
// resolved from a probe instance's %T. Virtual child kinds (TreeCell) resolve
// through the owning parent's schema.
func widgetschemaFieldsFor(base string) map[string]widgetschema.Field {
	out := map[string]widgetschema.Field{}
	name := base
	if parent, _, ok := catalog.VirtualChildSpecs(base); ok {
		name = parent
	}
	w, ok := catalog.Get(name)
	if !ok || w.New == nil {
		return out
	}
	key := fmt.Sprintf("%T", w.New("variants-schema-probe"))
	add := func(fields []widgetschema.Field) {
		for _, f := range fields {
			out[f.Name] = f
		}
	}
	add(widgetschema.BaseWidgetSchema.ConfigFields)
	if s, ok := widgetschema.WidgetRegistry[key]; ok {
		add(s.ConfigFields)
	}
	return out
}
