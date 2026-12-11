package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func reproFieldNames(fs []InspectorField) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Name)
	}
	return out
}

func hasName(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}

// The live tree inspector (VariantFields) must honor a variant's "Show" allow-list
// with the SAME kind-aware semantics the Variants tab writes and pages/inspector.go
// reads — the bug the screenshots showed was a style-only list hiding all content:
//   - style fields (FieldColor/FieldDim) are pure opt-in (shown iff listed);
//   - a style-ONLY list does not hide content;
//   - a list naming content fields restricts content to those (others hidden).
func TestVariantFieldsShowSemantics(t *testing.T) {
	catalog.RegisterVariant(catalog.Variant{Base: "Notice", Name: "StyleOnly",
		InspectorFields: []string{"Fill", "TextColor"}})
	catalog.RegisterVariant(catalog.Variant{Base: "Notice", Name: "Mixed",
		InspectorFields: []string{"Title", "Icon", "Dismissible", "ActionLabel", "Fill", "TextColor"}})
	catalog.RegisterVariant(catalog.Variant{Base: "Notice", Name: "ContentOnly",
		InspectorFields: []string{"Title"}})
	// Custom variants live in the shared registry: unregister on the way out
	// so a leaked "ContentOnly" (sorting before "Error") can't hijack a later
	// test's default-variant resolution.
	t.Cleanup(func() {
		catalog.UnregisterVariant("Notice", "StyleOnly")
		catalog.UnregisterVariant("Notice", "Mixed")
		catalog.UnregisterVariant("Notice", "ContentOnly")
	})

	styleOnly := reproFieldNames(VariantFields("Notice", "StyleOnly", effectiveVariantValues("Notice", "StyleOnly")))
	mixed := reproFieldNames(VariantFields("Notice", "Mixed", effectiveVariantValues("Notice", "Mixed")))
	contentOnly := reproFieldNames(VariantFields("Notice", "ContentOnly", effectiveVariantValues("Notice", "ContentOnly")))

	// StyleOnly: styles shown, content NOT hidden.
	if !hasName(styleOnly, "Fill") || !hasName(styleOnly, "TextColor") {
		t.Errorf("StyleOnly must surface the opted-in style fields: %v", styleOnly)
	}
	if !hasName(styleOnly, "Title") || !hasName(styleOnly, "Icon") {
		t.Errorf("StyleOnly must NOT hide content fields: %v", styleOnly)
	}

	// Mixed: exactly the listed 6, Body (unlisted content) hidden.
	if hasName(mixed, "Body") {
		t.Errorf("Mixed must hide unlisted content Body: %v", mixed)
	}
	for _, w := range []string{"Title", "Icon", "Dismissible", "ActionLabel", "Fill", "TextColor"} {
		if !hasName(mixed, w) {
			t.Errorf("Mixed must surface listed field %q: %v", w, mixed)
		}
	}

	// ContentOnly: only Title among content; styles stay opt-out.
	if hasName(contentOnly, "Body") {
		t.Errorf("ContentOnly must restrict content to Title: %v", contentOnly)
	}
	if hasName(contentOnly, "Fill") || hasName(contentOnly, "TextColor") {
		t.Errorf("ContentOnly must keep styles opt-out: %v", contentOnly)
	}
}

// An opted-in style field renders as an EDITABLE ColorField in the inspector's
// STYLE tree (not the Fields tree), so a non-themeable widget's per-instance colour
// can be set — the unified "a colour is a field, shown under Style" model.
func TestInspectorRendersEditableStyleField(t *testing.T) {
	catalog.RegisterVariant(catalog.Variant{Base: "Notice", Name: "ShowFill",
		InspectorFields: []string{"Fill", "Title"}})
	t.Cleanup(func() { catalog.UnregisterVariant("Notice", "ShowFill") })

	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Notice", ID: "a1", Props: map[string]interface{}{"VariantName": "ShowFill"}})

	// The Tree instantiates row cells lazily, so inspect the row sources directly.
	// Fill (a style field) must appear in the Style tree as an editable ColorField…
	var fillCell core.Widget
	for _, row := range in.styleRows() {
		if row.Key == "s:Fill" && len(row.Cells) >= 2 {
			fillCell = row.Cells[1]
		}
	}
	if fillCell == nil {
		t.Fatalf("opted-in style field Fill produced no Style-tree row")
	}
	if _, ok := fillCell.(*inputs.ColorField); !ok {
		t.Fatalf("Fill value cell should be an editable *inputs.ColorField, got %T", fillCell)
	}

	// …and must NOT leak into the Fields tree.
	for _, row := range in.fieldsRows() {
		if row.Key == "f:Fill" {
			t.Fatalf("style field Fill must not appear in the Fields tree")
		}
	}
}

// TabView's built-ins carry InspectorFields (content + opted-in styles),
// so the inspector surfaces the strip's full surface: previously only the
// bare enum (Centered, Emphasis) showed — Vertical, Closable, the add-button
// toggle, and every style slot were unreachable. Overflow needs no variant,
// so the FullWidth allow-list stands in for the retired Scrollable one.
func TestTabViewVariantFieldsInInspector(t *testing.T) {
	fullWidth := reproFieldNames(VariantFields("TabView", "FullWidth", effectiveVariantValues("TabView", "FullWidth")))
	for _, want := range []string{"Vertical", "IconOnly", "NavRail", "RailWidth", "StripHeight", "Emphasis", "Closable", "ShowAddButton"} {
		if !hasName(fullWidth, want) {
			t.Errorf("FullWidth must surface content field %q: %v", want, fullWidth)
		}
	}
	if hasName(fullWidth, "Centered") {
		t.Errorf("FullWidth must not surface Centered (ignored outside standard): %v", fullWidth)
	}
	standard := reproFieldNames(VariantFields("TabView", "Standard", effectiveVariantValues("TabView", "Standard")))
	if !hasName(standard, "Centered") {
		t.Errorf("Standard must surface Centered: %v", standard)
	}

	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "TabView", ID: "tv", Props: map[string]interface{}{"VariantName": "FullWidth"}})
	features := map[string]bool{}
	for _, row := range in.featuresRows() {
		features[string(row.Key)] = true
	}
	for _, want := range []string{"fe:Vertical", "fe:Closable", "fe:ShowAddButton"} {
		if !features[want] {
			t.Errorf("inspector Features tree must offer %q for a FullWidth TabView", want)
		}
	}
	// StripHeight is a Style-group spacing multiple: it surfaces through
	// VariantFields (asserted above) and the Style tree when opted in —
	// never the Fields tree.
	if w, ok := catalog.Get("TabView"); !ok || w.Group("StripHeight") != "Style" {
		t.Error("StripHeight should live in the Style group")
	}
	for _, row := range in.fieldsRows() {
		if row.Key == "f:StripHeight" {
			t.Error("StripHeight must not appear in the Fields tree (Style group)")
		}
	}
	styles := map[string]bool{}
	for _, row := range in.styleRows() {
		styles[string(row.Key)] = true
	}
	for _, want := range []string{"s:StripColor", "s:Fill", "s:BorderColor", "s:BorderWidth"} {
		if !styles[want] {
			t.Errorf("inspector Style tree must offer opted-in %q for a FullWidth TabView", want)
		}
	}
}

// Container migrated off the theme-table (system 2) to the unified style-field
// model: its Fill/BorderColor/… are catalog FieldColor/FieldDim fields, so the
// inspector surfaces them in the STYLE tree as editable, opt-in cells — exactly
// like Alert. This is the screenshot fix (Container's Show checkboxes now govern
// the Style tree instead of being inert).
func TestContainerStyleFieldsInInspector(t *testing.T) {
	catalog.RegisterVariant(catalog.Variant{Base: "Container", Name: "ShowBorder",
		InspectorFields: []string{"BorderColor", "BorderWidth"}})
	t.Cleanup(func() { catalog.UnregisterVariant("Container", "ShowBorder") })

	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Container", ID: "c1", Props: map[string]interface{}{"VariantName": "ShowBorder"}})

	// Opted-in style fields render in the Style tree; a color field is an editable
	// ColorField, a dim field an editable number cell.
	cells := map[string]core.Widget{}
	for _, row := range in.styleRows() {
		if len(row.Cells) >= 2 {
			cells[string(row.Key)] = row.Cells[1]
		}
	}
	if _, ok := cells["s:BorderColor"].(*inputs.ColorField); !ok {
		t.Fatalf("BorderColor should be an editable ColorField in the Style tree, got %T", cells["s:BorderColor"])
	}
	if cells["s:BorderWidth"] == nil {
		t.Fatalf("BorderWidth (opted-in) should have a Style-tree cell")
	}
	// A non-opted-in style field stays hidden (opt-in), and Fill (a style field)
	// never lands in the Fields tree.
	if _, shown := cells["s:Fill"]; shown {
		t.Errorf("Fill was not opted in; it must not show in the Style tree")
	}
	for _, row := range in.fieldsRows() {
		if row.Key == "f:BorderColor" || row.Key == "f:Fill" {
			t.Errorf("style field %s must not appear in the Fields tree", row.Key)
		}
	}
}

// Accordion's Rounded/Square built-ins give the inspector a variant to filter
// against: previously it declared none, so Fields/Features fell back to the
// raw base set with no variant provenance (and no picker). The chrome the
// variant decides (Variant) stays hidden; the rest is instance-set,
// including the Fill / TextColor / BorderColor / BorderWidth style slots the
// variants opt in — so the Style tree is populated, not empty. Plan 15
// removed DisableGutters from the Accordion surface, so it is pinned absent.
func TestAccordionVariantFieldsInInspector(t *testing.T) {
	infos := catalog.VariantsInfo("Accordion")
	names := map[string]bool{}
	builtIn := map[string]bool{}
	for _, vi := range infos {
		names[vi.Name] = true
		builtIn[vi.Name] = vi.BuiltIn
	}
	for _, want := range []string{"Rounded", "Square"} {
		if !names[want] {
			t.Fatalf("Accordion is missing the %q variant (registered: %v)", want, catalog.Variants("Accordion"))
		}
		if !builtIn[want] {
			t.Errorf("Accordion variant %q should be BuiltIn", want)
		}
	}

	rounded := reproFieldNames(VariantFields("Accordion", "Rounded", effectiveVariantValues("Accordion", "Rounded")))
	for _, want := range []string{"Title", "IconName", "IconPosition", "Expanded"} {
		if !hasName(rounded, want) {
			t.Errorf("Rounded must surface %q: %v", want, rounded)
		}
	}
	if hasName(rounded, "DisableGutters") {
		t.Errorf("Rounded must not surface %q (Plan 15 removed it): %v", "DisableGutters", rounded)
	}
	for _, hide := range []string{"Variant", "VariantName"} {
		if hasName(rounded, hide) {
			t.Errorf("Rounded must not surface %q (the variant decides the chrome): %v", hide, rounded)
		}
	}

	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Accordion", ID: "acc1", Props: map[string]interface{}{"VariantName": "Rounded"}})
	features := map[string]bool{}
	for _, row := range in.featuresRows() {
		features[string(row.Key)] = true
	}
	for _, want := range []string{"fe:IconPosition", "fe:Expanded"} {
		if !features[want] {
			t.Errorf("inspector Features tree must offer %q for a Rounded Accordion", want)
		}
	}
	if features["fe:DisableGutters"] {
		t.Errorf("inspector Features tree must not offer %q (Plan 15 removed it)", "fe:DisableGutters")
	}
	// The variants opt the four style slots in, so the Style tree carries
	// them as editable cells: colours as ColorFields, the width as a number.
	styles := map[string]core.Widget{}
	for _, row := range in.styleRows() {
		if len(row.Cells) >= 2 {
			styles[string(row.Key)] = row.Cells[1]
		}
	}
	for _, want := range []string{"s:Fill", "s:TextColor", "s:BorderColor"} {
		if _, ok := styles[want].(*inputs.ColorField); !ok {
			t.Errorf("inspector Style tree must offer opted-in %q as an editable ColorField, got %T", want, styles[want])
		}
	}
	if styles["s:BorderWidth"] == nil {
		t.Errorf("inspector Style tree must offer opted-in s:BorderWidth")
	}
	for _, row := range in.fieldsRows() {
		if row.Key == "f:Fill" || row.Key == "f:TextColor" || row.Key == "f:BorderColor" || row.Key == "f:BorderWidth" {
			t.Errorf("style field %s must not appear in the Fields tree", row.Key)
		}
	}

	// An unpinned Accordion renders Rounded (the zero value) and now filters
	// through that variant.
	in.SetSelection(&models.NodeJSON{Type: "Accordion", ID: "acc2", Props: map[string]interface{}{}})
	for _, row := range in.featuresRows() {
		if row.Key == "fe:Variant" {
			t.Errorf("unpinned Accordion resolves to Rounded; fe:Variant must stay hidden")
		}
	}
}

// The inspector body must not list the fields the header-gear editor owns.
func TestVariantFields_SuppressesManagedCollectionFields(t *testing.T) {
	fields := VariantFields("RadioButton", "", map[string]any{})
	color := false
	for _, f := range fields {
		switch f.Name {
		case "Options", "Descriptions", "Trailing":
			t.Fatalf("managed field %q must be hidden from the inspector body (edited via the gear)", f.Name)
		case "Color":
			color = true
		}
	}
	if !color {
		t.Fatal("a non-managed field (Color) should still be listed in the inspector body")
	}
}
