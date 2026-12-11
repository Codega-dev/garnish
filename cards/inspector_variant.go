package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
)

// This file supplies the "pull fields + style from the selected variant"
// helpers a configure-data–style Inspector wiring needs to fill the Fields and
// Style trees authored in inspector.glimmer.go (Tree1 / Tree7).
//
// The pattern to mirror is pages/configure_data.go: a sibling .go for a
// .glimmer.go layout that resolves the authored widgets by ID in wire(), takes
// the selected target in Configure(target, cx), and refills the trees in
// Rebuild() from the live document — reading the target node through the
// binding context and writing edits straight back onto it, then committing.
// These functions are the read half of that Rebuild: given the selected
// widget's base type and chosen variant they resolve WHICH fields to surface
// and WHAT the variant's style overrides are. Turning the descriptors into Tree
// rows (SetColumns + SetRoot + interactive Cells) and wiring each cell's
// write-back + commit is the Rebuild's job, exactly as populateTreeColumns does
// for the columns grid.
//
// VariantFields / VariantStyle are variant-scoped: values come from the variant
// itself (its FieldOverride / StyleLayer), matching the Variants panel's read
// shape. The caller pulls the (base, variant) pair off a selected node so the
// node-centric Rebuild can call them. If the Inspector should instead show an
// INSTANCE's authored value (the designer inspector's node.Props ← live ←
// default chain), overlay node.Props[f.Name] onto InspectorField.Value in the
// cell renderer, coercing per InspectorField.Type as renderField does.

// InspectorField is one field the inspector should surface for a widget under a
// chosen variant: the base widget's FieldSpec metadata plus the value the
// variant resolves it to.
type InspectorField struct {
	Name       string            // FieldSpec.Name (the Go field name)
	Label      string            // human label — FieldSpec.Label, else Name
	Type       catalog.FieldType // editor hint (string/bool/int/float/color/enum/func)
	Default    any               // the field's zero-state default
	Value      any               // the variant's override for this field, else Default
	Overridden bool              // whether the variant sets an explicit override
	Doc        string            // one-line help (FieldSpec.Doc), may be empty
	Group      string            // declaring list: "Fields" (data), "Features", "Style", or "Descendants"
	// Child names the virtual child kind for Group "Descendants" rows
	// (e.g. "TreeCell"), resolving the field through the owning parent.
	// Empty for base fields.
	Child string
	// Role names the descendant role the row styles (e.g. "cell"), for
	// display. Empty for base fields.
	Role string
}

// VariantFields returns the fields the inspector should show for base under the
// variant named variantName, in the base widget's declared field order.
//
// The variant's InspectorFields allow-list, when non-empty, filters the set: a
// variant that fixes a field's value hides it from the inspector. An empty
// allow-list — or an unknown base/variant — surfaces the base's full field set.
// The "Variant" / "VariantName" fields are always dropped: the inspector selects
// the variant through its own dedicated combo (ed_fld_Variant), so echoing it as
// a field row would be a circular dead control. Each returned field carries the
// value the variant resolves it to — its FieldOverride when present, else the
// FieldSpec default.
//
// eff is the variant's precomputed effective field values (see
// effectiveVariantValues) — nil falls back to declared-override-or-default. The
// caller passes a cached map rather than letting this construct a probe widget,
// because VariantFields runs from the Page/render path where rebuilding a widget
// would re-enter the live layout loop.
//
// Returns nil when base is not a registered catalog widget.
func VariantFields(base, variantName string, eff map[string]any) []InspectorField {
	w, ok := catalog.Get(base)
	if !ok {
		return nil
	}
	vr, hasVariant := catalog.LookupVariant(base, variantName)

	// The variant's InspectorFields is the "Show" allow-list the Variants tab
	// writes. nil (unconfigured) drives the default heuristic below; a non-empty
	// list is applied kind-aware, exactly as pages.fieldVisibleInInspector does —
	// so this live tree inspector and that surface agree.
	var allow map[string]bool
	if hasVariant && len(vr.InspectorFields) > 0 {
		allow = make(map[string]bool, len(vr.InspectorFields))
		for _, f := range vr.InspectorFields {
			allow[f] = true
		}
	}

	// Overrides keyed by field name — a later entry already won during
	// registration, so a plain map is the effective set.
	over := map[string]any{}
	if hasVariant {
		for _, fo := range vr.FieldOverrides {
			over[fo.Field] = fo.Value
		}
	}
	// eff (passed in) is what a fresh instance renders after ApplyVariant, so a
	// field a variant changes through its Variant enum's SetVariant (not a named
	// FieldOverride) reads its real value and counts as variant-controlled.

	// A collection widget's list fields (Options / Descriptions / Trailing) are
	// authored through the header-gear option editor, not the flat field table —
	// the same "edited elsewhere" carve-out that hides a Tree's Columns.
	managed := map[string]bool{}
	for _, name := range collectionManagedFields(base) {
		managed[name] = true
	}

	// Content-allow is active only when the Show-list names at least one CONTENT
	// (non-style) field. A list of only style opt-ins (Fill/TextColor) must not
	// hide content — the split that keeps a "surface these colours" edit from
	// blanking the field table (mirrors pages.contentFilterActive).
	contentFiltered := false
	if allow != nil {
		for _, f := range w.AllFields() {
			if allow[f.Name] && w.Group(f.Name) != "Style" {
				contentFiltered = true
				break
			}
		}
	}

	out := make([]InspectorField, 0, len(w.Fields)+len(w.Features)+len(w.Style))
	for _, f := range w.AllFields() {
		if f.Name == "Variant" || f.Name == "VariantName" {
			continue // selected via the inspector's own variant combo
		}
		if managed[f.Name] {
			continue // authored in the header-gear option editor
		}
		val, overridden := f.Default, false
		if ov, ok := over[f.Name]; ok {
			val, overridden = ov, true
		}
		if e, ok := eff[f.Name]; ok {
			val = e
		}
		if !variantFieldVisible(f.Name, w.Group(f.Name), val, f.Default, allow, contentFiltered) {
			continue
		}
		overridden = overridden || !valuesEqual(val, f.Default)
		label := f.Label
		if label == "" {
			label = f.Name
		}
		out = append(out, InspectorField{
			Name:       f.Name,
			Label:      label,
			Type:       f.Type,
			Default:    f.Default,
			Value:      val,
			Overridden: overridden,
			Doc:        f.Doc,
			Group:      w.Group(f.Name),
		})
	}
	return append(out, descendantFields(base, variantName)...)
}

// descendantFields enumerates the selected variant's Descendants as
// inspector rows: one per rule override, addressed by PLAIN field name.
// Plain names resolve unambiguously — Register forbids a kind spec from
// shadowing a base field, and FieldSpecFor falls back to kind specs — so
// instance props, condition stores, and generated bind code all keep
// using plain names while kind-addressed slots resolve underneath.
// Values read straight from the rules — last rule wins, mirroring apply
// order — since kind specs Set directly with no indirection for
// effValues to surface. Real child bases resolve through FieldSpecFor;
// virtual kinds through the owning parent's kind specs. Unresolvable
// entries are skipped: registration plus CI resolution make that
// unreachable for registered variants.
func descendantFields(base, variantName string) []InspectorField {
	vr, ok := catalog.LookupVariant(base, variantName)
	if !ok || len(vr.Descendants) == 0 {
		return nil
	}
	// Last rule wins per field, like application order.
	seen := map[string]int{}
	var out []InspectorField
	for _, d := range vr.Descendants {
		specs := descendantFieldSpecs(d.Base)
		if specs == nil {
			continue
		}
		byName := make(map[string]catalog.FieldSpec, len(specs))
		for _, f := range specs {
			byName[f.Name] = f
		}
		for _, ov := range d.Overrides {
			fs, ok := byName[ov.Field]
			if !ok {
				continue
			}
			label := fs.Label
			if label == "" {
				label = fs.Name
			}
			if i, dup := seen[ov.Field]; dup {
				out[i].Value = ov.Value
				out[i].Role = d.Role
				out[i].Child = d.Base
				continue
			}
			seen[ov.Field] = len(out)
			out = append(out, InspectorField{
				Name:       ov.Field,
				Label:      label,
				Type:       fs.Type,
				Default:    fs.Default,
				Value:      ov.Value,
				Overridden: true,
				Doc:        fs.Doc,
				Group:      "Descendants",
				Child:      d.Base,
				Role:       d.Role,
			})
		}
	}
	return out
}

// descendantFieldSpecs returns the pinnable specs for a DescendantRule
// child base: a real widget's Features + Style, or a virtual kind's
// specs through its owner. Nil when the base resolves to neither.
func descendantFieldSpecs(childBase string) []catalog.FieldSpec {
	if _, specs, ok := catalog.VirtualChildSpecs(childBase); ok {
		return specs
	}
	bw, ok := catalog.Get(childBase)
	if !ok {
		return nil
	}
	var out []catalog.FieldSpec
	out = append(out, bw.Features...)
	out = append(out, bw.Style...)
	return out
}

// variantFieldVisible decides whether one field is surfaced in an instance's
// inspector, given its group, its effective value, the variant's Show
// allow-list (nil when unconfigured) and whether that list restricts
// content. It is the single visibility rule the live tree inspector, the
// Variants tab's Show checkboxes, and pages/inspector.go all resolve
// against:
//
//   - configured (allow != nil): STYLE fields are pure opt-in (shown iff listed);
//     CONTENT fields show unless the list names content fields, then allow-list.
//   - unconfigured (allow == nil): STYLE fields stay opt-in (hidden by default);
//     CONTENT fields show unless the variant controls their value (val differs
//     from the field default), matching the Variants tab's default Show state.
//
// val is the field's effective value for the instance (override / eff / default);
// def is the FieldSpec default it is compared against.
func variantFieldVisible(name, group string, val, def any, allow map[string]bool, contentFiltered bool) bool {
	style := group == "Style"
	if allow != nil {
		if style {
			return allow[name]
		}
		if contentFiltered {
			return allow[name]
		}
		// A style-only allow-list does not content-filter: content fields keep the
		// unconfigured heuristic (a variant-controlled field stays hidden), so
		// surfacing a variant's style slots never un-hides its structural fields.
		return valuesEqual(val, def)
	}
	if style {
		return false
	}
	return valuesEqual(val, def)
}

// The inspector's Style section is resolved directly from the selected widget's
// style FIELDS (theme.ColorValue / theme.DimValue) the variant opts in — see the
// Inspector's styleFieldRows / optedInStyleFields. There is no separate
// StyleLayer-based "Style section" resolver any more.

// rootLayoutInspectorField returns the Layout row the document root surfaces
// when its own type carries no catalog entry (a project widget like MainPage).
// The root is a layout host whatever its type — the canvas materializes it as
// a child-hosting shell and sourcetrip round-trips layout/spacing through the
// Container slot — so it gets the Container LayoutKind spec directly. The
// value is the spec default; the inspector overlays node.Props["layout"] on
// top when rendering, so an authored layout still reads back.
func rootLayoutInspectorField() (InspectorField, bool) {
	w, ok := catalog.Get("Container")
	if !ok {
		return InspectorField{}, false
	}
	for _, f := range w.AllFields() {
		if f.Name != "LayoutKind" {
			continue
		}
		label := f.Label
		if label == "" {
			label = f.Name
		}
		return InspectorField{
			Name:    f.Name,
			Label:   label,
			Type:    f.Type,
			Default: f.Default,
			Value:   f.Default,
			Doc:     f.Doc,
			Group:   w.Group(f.Name),
		}, true
	}
	return InspectorField{}, false
}
