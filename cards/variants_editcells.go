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

// This file holds the Variants panel's write-back: the Fields / Style /
// Descendants / Rules grids edit through glimmer's PropertyGrid, and this file
// applies what they publish to the live catalog registry (the single source of
// truth) and renders override values back to glimmer source.
//
// Editing rule: built-in variants are read-only; a project (custom) variant is
// editable. An edit re-registers the variant and fires OnChange, but does NOT
// reload the source — reloading would rebuild the row under the cursor and
// steal a text editor's focus mid-edit. The grids rebuild only on a variant
// switch (SetVariant) or a structural edit, so a row already shows the value
// the user just typed.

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
		if ord, ok := ordinalOf(sf.GoType, val); ok {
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
	case catalog.FieldGradient:
		return dt == reflect.TypeOf(theme.GradientValue{})
	case catalog.FieldDim:
		return dt == reflect.TypeOf(theme.DimValue{})
	default: // FieldEnum (options not carried here), FieldFunc, unknown
		return true
	}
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
