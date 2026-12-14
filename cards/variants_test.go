package cards

import (
	"sort"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// pageAll drains a flat source's single page synchronously.
func pageAll(src data.PagedSource[data.Row]) data.Page[data.Row] {
	var got data.Page[data.Row]
	src.Page("", 0, 0, func(p data.Page[data.Row], _ error) { got = p })
	return got
}

// pageProps drains one level of a property source synchronously.
func pageProps(src inputs.PropertySource, parent data.Key) data.Page[inputs.PropertyRow] {
	var got data.Page[inputs.PropertyRow]
	src.Page(parent, 0, 0, func(p data.Page[inputs.PropertyRow], _ error) { got = p })
	return got
}

// fieldRowOf returns the Fields row labelled field.
func fieldRowOf(v *Variants, field string) (inputs.PropertyRow, bool) {
	for _, r := range pageProps(v.FieldsSource(), "").Items {
		if r.Label == field {
			return r, true
		}
	}
	return inputs.PropertyRow{}, false
}

// TestVariants_FieldsSourceEnumeratesFields: FieldsSource yields one row per
// FieldSpec of the selected base widget, each with a label, a toggle and a
// value-or-note kind.
func TestVariants_FieldsSourceEnumeratesFields(t *testing.T) {
	v := NewVariants()
	got := pageProps(v.FieldsSource(), "")
	if got.Total == 0 || len(got.Items) == 0 {
		t.Fatalf("FieldsSource returned no rows for %s/%s: %+v", v.base, v.variantName, got)
	}
	if got.Total != len(got.Items) {
		t.Errorf("Total %d != len(Items) %d for a flat source", got.Total, len(got.Items))
	}
	for _, r := range got.Items {
		if r.Label == "" {
			t.Errorf("field row %q has an empty Label", r.Key)
		}
		if r.Toggle == inputs.ToggleNone {
			t.Errorf("field row %q has no toggle", r.Label)
		}
		if r.Kind != inputs.PropertyValue && r.Kind != inputs.PropertyNote {
			t.Errorf("field row %q has kind %v, want PropertyValue or PropertyNote", r.Label, r.Kind)
		}
	}
}

// TestVariants_StyleSourceEnumeratesSlots: StyleSource yields the fixed style
// slots, each with a label, a toggle and a value-or-note kind.
func TestVariants_StyleSourceEnumeratesSlots(t *testing.T) {
	v := NewVariants()
	got := pageProps(v.StyleSource(), "")
	if len(got.Items) == 0 {
		t.Fatalf("StyleSource returned no slots")
	}
	for _, r := range got.Items {
		if r.Label == "" {
			t.Errorf("style row %q has an empty Label", r.Key)
		}
		if r.Toggle == inputs.ToggleNone {
			t.Errorf("style row %q has no toggle", r.Label)
		}
		if r.Kind != inputs.PropertyValue && r.Kind != inputs.PropertyNote {
			t.Errorf("style row %q has kind %v, want PropertyValue or PropertyNote", r.Label, r.Kind)
		}
	}
}

// TestVariants_SetVariantReloads: switching variants broadcasts a ChangeReload
// on both sources so a bound container re-pages.
func TestVariants_SetVariantReloads(t *testing.T) {
	v := NewVariants()
	fieldsReloaded, styleReloaded := false, false
	uf := v.FieldsSource().Changes().Subscribe(func(c data.Change[inputs.PropertyRow]) {
		if c.Kind == data.ChangeReload {
			fieldsReloaded = true
		}
	})
	defer uf()
	us := v.StyleSource().Changes().Subscribe(func(c data.Change[inputs.PropertyRow]) {
		if c.Kind == data.ChangeReload {
			styleReloaded = true
		}
	})
	defer us()

	v.SetVariant("Button", "Tonal")
	if !fieldsReloaded || !styleReloaded {
		t.Errorf("SetVariant should reload both sources (fields=%v style=%v)", fieldsReloaded, styleReloaded)
	}
}

// TestVariants_SetBaseDrivesPanelAndStub: the designer's selection-scoped entry
// point points the editor at a widget type (panel shown), shows the empty-state
// stub for no selection, and shows a "no variants" stub for a type without any.
func TestVariants_SetBaseDrivesPanelAndStub(t *testing.T) {
	v := NewVariants()
	if v.stub == nil || v.panel == nil {
		t.Fatal("wire() should resolve the panel and create the stub")
	}

	// A widget type with variants → panel visible, base switched, stub hidden.
	v.SetBase("Container")
	if v.base != "Container" {
		t.Fatalf("SetBase should switch base to Container, got %q", v.base)
	}
	if v.stub.IsVisible() || !v.panel.Base().IsVisible() {
		t.Errorf("a widget with variants should show the panel, not the stub")
	}

	// No selection → stub.
	v.SetBase("")
	if !v.stub.IsVisible() || v.panel.Base().IsVisible() {
		t.Errorf("empty selection should show the stub and hide the panel")
	}

	// A type with no variants → stub with its own message. Resolved from the
	// catalog rather than named outright: this used to say "Label", and started
	// failing the day Label gained a built-in variant.
	noVariants := typeWithoutVariants(t)
	v.SetBase(noVariants)
	if !v.stub.IsVisible() {
		t.Errorf("%s has no variants, so it should show the stub", noVariants)
	}
}

// typeWithoutVariants returns a registered widget type that declares no
// variants, skipping the test if every widget has at least one.
func typeWithoutVariants(t *testing.T) string {
	t.Helper()
	all := catalog.All()
	names := make([]string, 0, len(all))
	for _, w := range all {
		names = append(names, w.Name)
	}
	sort.Strings(names) // deterministic pick
	for _, name := range names {
		if len(catalog.VariantsInfo(name)) == 0 {
			return name
		}
	}
	t.Skip("every registered widget declares a variant; nothing to assert the stub against")
	return ""
}

// TestVariants_DuplicateCreatesEditableCustom: Copy duplicates the current
// (built-in) variant into a selected, editable project variant, and the Delete
// affordance appears for it.
func TestVariants_DuplicateCreatesEditableCustom(t *testing.T) {
	v := NewVariants() // Button / Filled (built-in)
	v.duplicateCurrent()
	t.Cleanup(func() { catalog.UnregisterVariant("Button", v.variantName) })

	if v.variantName == "Filled" {
		t.Fatalf("duplicate did not switch to the new variant (still %q)", v.variantName)
	}
	vr, ok := catalog.LookupVariant("Button", v.variantName)
	if !ok || vr.BuiltIn {
		t.Fatalf("duplicate should create an owned (custom) variant, got %+v ok=%v", vr, ok)
	}
	// The copy deep-copies its FieldOverrides (style is field overrides now — there
	// is no StyleLayer snapshot), so it is an editable custom variant with a Delete
	// affordance.
	if v.delBtn != nil && !v.delBtn.Base().IsVisible() {
		t.Errorf("Delete button should be visible for a custom variant")
	}
}

// TestVariants_DeleteGuardsBuiltinRemovesCustom: Delete is a no-op on a
// built-in (can't remove it) and removes an owned variant, falling back to
// another.
func TestVariants_DeleteGuardsBuiltinRemovesCustom(t *testing.T) {
	v := NewVariants()

	// Built-in current → delete is a no-op (Filled still exists).
	v.deleteCurrent()
	if _, ok := catalog.LookupVariant("Button", "Filled"); !ok {
		t.Fatalf("deleting a built-in must be a no-op; Filled disappeared")
	}

	// Create a custom, then delete it → gone, selection falls back.
	v.duplicateCurrent()
	custom := v.variantName
	v.deleteCurrent()
	if _, ok := catalog.LookupVariant("Button", custom); ok {
		catalog.UnregisterVariant("Button", custom) // cleanup if the test failed
		t.Fatalf("deleteCurrent did not remove the custom variant %q", custom)
	}
	if v.variantName == custom || v.variantName == "" {
		t.Errorf("after delete, selection should fall back to another variant, got %q", v.variantName)
	}
}

// TestVariants_BuiltinReadOnly_CustomEditable: a built-in variant's value cells
// are read-only (a string is a Label), while a custom variant's FEATURE cells
// are editable (an enum a ComboBox). DATA cells stay read-only even on a
// custom variant — a variant cannot pin data (registration refuses), so there
// is no editable data cell to offer; data rows carry only the Show checkbox.
func TestVariants_BuiltinReadOnly_CustomEditable(t *testing.T) {
	withDevFlag(t, false) // this test asserts the normal (non-dev) read-only rule
	v := NewVariants()    // built-in Filled

	// Text (string) is a read-only row on the built-in.
	if row, _ := fieldRowOf(v, "Text"); !row.ReadOnly {
		t.Errorf("built-in string value row should be read-only, got %+v", row)
	}
	if row, _ := fieldRowOf(v, "IconName"); !row.ReadOnly {
		t.Errorf("built-in icon value row should be read-only, got %+v", row)
	}

	v.duplicateCurrent()
	t.Cleanup(func() { catalog.UnregisterVariant("Button", v.variantName) })

	// Data stays read-only on the custom variant too: no pin, no editor.
	if row, _ := fieldRowOf(v, "Text"); !row.ReadOnly {
		t.Errorf("custom data value row should stay read-only, got %+v", row)
	}
	if row, _ := fieldRowOf(v, "IconName"); !row.ReadOnly {
		t.Errorf("custom icon value row should stay read-only, got %+v", row)
	}
	// Size (enum feature) becomes an editable dropdown on the custom variant.
	if row, _ := fieldRowOf(v, "Size"); row.ReadOnly || row.Field.Type != catalog.FieldEnum || len(row.Field.Options) == 0 {
		t.Errorf("custom enum row should be an editable enum with options, got %+v", row)
	}
}

// TestVariants_EditWritesOverride: editVariant records an override on an owned
// variant and is a no-op on a built-in (with dev editing off).
func TestVariants_EditWritesOverride(t *testing.T) {
	withDevFlag(t, false) // assert the normal rule: a built-in is not mutated
	v := NewVariants()    // built-in Filled

	// Built-in: editVariant must not mutate. (Button built-ins now carry an
	// intrinsic {Variant} override — the enum-variant mechanism — so assert no NEW
	// override, e.g. IconName, was written rather than a zero override count.)
	v.editVariant(func(vr *catalog.Variant) { setVariantFieldOverride(vr, "IconName", "star") })
	vrb, _ := catalog.LookupVariant("Button", "Filled")
	for _, fo := range vrb.FieldOverrides {
		if fo.Field == "IconName" {
			t.Fatalf("editVariant on a built-in must be a no-op, but IconName was written: %+v", vrb.FieldOverrides)
		}
	}

	v.duplicateCurrent()
	t.Cleanup(func() { catalog.UnregisterVariant("Button", v.variantName) })
	v.editVariant(func(vr *catalog.Variant) { setVariantFieldOverride(vr, "Enabled", false) })

	vr, _ := catalog.LookupVariant("Button", v.variantName)
	found := false
	for _, fo := range vr.FieldOverrides {
		if fo.Field == "Enabled" && fo.Value == false {
			found = true
		}
	}
	if !found {
		t.Errorf("edit on a custom variant should persist the override, got %+v", vr.FieldOverrides)
	}
}

// TestVariants_RulesSourceEmptyByDefault: a variant without ChildRules yields
// no Rules or Child-styles rows (uniform chrome decides).
func TestVariants_RulesSourceEmptyByDefault(t *testing.T) {
	v := NewVariants() // Button / Filled, no ChildRules
	if got := pageProps(v.RulesSource(), ""); got.Total != 0 {
		t.Fatalf("RulesSource = %d rows for a rule-less variant, want 0", got.Total)
	}
	if got := pageProps(v.ChildStylesSource(), ""); got.Total != 0 {
		t.Fatalf("ChildStylesSource = %d rows for a rule-less variant, want 0", got.Total)
	}
	// Conditional formatting is a field's own conditions now; the Rules
	// section exists only for a variant carrying legacy rules, so a rule-less
	// variant shows none of it — no empty table, no add button.
	if v.rulesEmpty == nil || v.rulesEmpty.Base().IsVisible() {
		t.Errorf("a rule-less variant must not show the legacy Rules empty state")
	}
	if tbl := core.FindByID(v, "RulesGrid"); tbl == nil || tbl.Base().IsVisible() {
		t.Errorf("a rule-less variant must not show the legacy Rules table")
	}
	if v.childStylesEmpty == nil || !v.childStylesEmpty.Base().IsVisible() {
		t.Errorf("Child-styles empty state should show for a rule-less variant")
	}
}

// seedRulesVariant registers a scratch Button variant carrying rules,
// cleaned up by the caller.
func seedRulesVariant(t *testing.T, name string, rules []catalog.CondRule) {
	t.Helper()
	if err := catalog.TryRegisterVariant(catalog.Variant{Base: "Button", Name: name, ChildRules: rules}); err != nil {
		t.Fatalf("TryRegisterVariant: %v", err)
	}
	t.Cleanup(func() { catalog.UnregisterVariant("Button", name) })
}

var rulesTestFill = theme.TokenColor(theme.ColorError)

// TestVariants_RulesRowsEditableAndLocked: editable rules expand to
// property→value children with editors (operator combo, value field,
// state toggles, token colours, move/delete cluster).
func TestVariants_RulesRowsEditableAndLocked(t *testing.T) {
	seedRulesVariant(t, "RulesCase", []catalog.CondRule{
		{Column: 1, Ref: "count", Op: "greater_than", Value: "30", Fill: rulesTestFill},
		{Tag: "under", Fill: rulesTestFill},
	})
	v := NewVariants()
	v.SetVariant("Button", "RulesCase")

	parents := pageProps(v.RulesSource(), "")
	if len(parents.Items) != 1 {
		t.Fatalf("RulesSource = %d parents, want 1 (palette lives below)", len(parents.Items))
	}
	ed := parents.Items[0]
	if ed.Kind != inputs.PropertyNote {
		t.Errorf("editable parent should be a summary note, got kind %v", ed.Kind)
	}
	if got := strings.Join(ed.Actions, ","); got != "up,down,delete" {
		t.Errorf("editable parent actions = %v, want up/down/delete", ed.Actions)
	}
	kids := pageProps(v.RulesSource(), ed.Key)
	if len(kids.Items) != 9 {
		t.Fatalf("editable rule expands to %d children, want 9 slots", len(kids.Items))
	}
	byLabel := map[string]inputs.PropertyRow{}
	for _, k := range kids.Items {
		byLabel[k.Label] = k
		if k.Kind != inputs.PropertyValue {
			t.Errorf("child %q has kind %v, want PropertyValue", k.Label, k.Kind)
		}
	}
	if op := byLabel["Operator"]; op.Field.Type != catalog.FieldEnum || len(op.Field.Options) != len(condRuleOps) {
		t.Errorf("Operator child should be an enum over condRuleOps, got %+v", op.Field)
	}
	if fill := byLabel["Fill"]; fill.Field.Type != catalog.FieldColor {
		t.Errorf("Fill child should be a color field, got %v", fill.Field.Type)
	}
	if sel := byLabel["Selected"]; sel.Field.Type != catalog.FieldBool {
		t.Errorf("Selected child should be a bool field, got %v", sel.Field.Type)
	}
	if v.rulesEmpty != nil && v.rulesEmpty.Base().IsVisible() {
		t.Errorf("Rules empty state should hide when rules exist")
	}
}

// TestVariants_ChildStylesListsPalette: tagged rules render in the Child
// styles list below Rules — locked, tag-chipped, but expandable for
// inspection.
func TestVariants_ChildStylesListsPalette(t *testing.T) {
	seedRulesVariant(t, "RulesPalette", []catalog.CondRule{
		{Column: 1, Op: "equals", Value: "a", Fill: rulesTestFill},
		{Tag: "under", Fill: rulesTestFill},
	})
	v := NewVariants()
	v.SetVariant("Button", "RulesPalette")

	if got := pageProps(v.RulesSource(), ""); len(got.Items) != 1 {
		t.Fatalf("RulesSource = %d parents, want 1 (untagged only)", len(got.Items))
	}
	parents := pageProps(v.ChildStylesSource(), "")
	if len(parents.Items) != 1 {
		t.Fatalf("ChildStylesSource = %d parents, want 1 (tagged only)", len(parents.Items))
	}
	locked := parents.Items[0]
	if locked.Label != "tag: under" {
		t.Errorf("palette parent should read %q, got %q", "tag: under", locked.Label)
	}
	if len(locked.Actions) != 0 {
		t.Errorf("palette parent should carry no actions, got %v", locked.Actions)
	}
	lkids := pageProps(v.ChildStylesSource(), locked.Key)
	if len(lkids.Items) != 9 {
		t.Fatalf("palette rule expands to %d children, want 9 readings", len(lkids.Items))
	}
	for _, k := range lkids.Items {
		if k.Kind != inputs.PropertyNote {
			t.Errorf("palette child %q should be a note, got kind %v", k.Label, k.Kind)
		}
	}
	if v.childStylesEmpty != nil && v.childStylesEmpty.Base().IsVisible() {
		t.Errorf("Child-styles empty state should hide when palette entries exist")
	}
}

// TestVariants_RulesAddDeleteMove: structural mutations rewrite ChildRules
// order and content through the standard edit path.
func TestVariants_RulesAddDeleteMove(t *testing.T) {
	seedRulesVariant(t, "RulesMut", []catalog.CondRule{
		{Column: 1, Op: "equals", Value: "a"},
	})
	v := NewVariants()
	v.SetVariant("Button", "RulesMut")

	v.addCondRule()
	vr, _ := catalog.LookupVariant("Button", "RulesMut")
	if len(vr.ChildRules) != 2 {
		t.Fatalf("after add: %d rules, want 2", len(vr.ChildRules))
	}
	v.moveCondRule(1, -1)
	vr, _ = catalog.LookupVariant("Button", "RulesMut")
	if vr.ChildRules[0].Value != "0" || vr.ChildRules[1].Value != "a" {
		t.Fatalf("after move: order %+v, want default first", vr.ChildRules)
	}
	v.deleteCondRuleAt(0)
	vr, _ = catalog.LookupVariant("Button", "RulesMut")
	if len(vr.ChildRules) != 1 || vr.ChildRules[0].Value != "a" {
		t.Fatalf("after delete: %+v, want the original rule back", vr.ChildRules)
	}
	if got := pageProps(v.RulesSource(), ""); len(got.Items) != 1 {
		t.Errorf("RulesSource = %d rows after mutations, want 1", len(got.Items))
	}
}

// TestVariants_RulesLockedForForeignOwner: another owner's rules render
// read-only and the add button hides (no dead control, no silent loss —
// / persistence skips foreign-owned sets).
func TestVariants_RulesLockedForForeignOwner(t *testing.T) {
	seedRulesVariant(t, "RulesForeign", []catalog.CondRule{
		{Column: 1, Op: "equals", Value: "a", Fill: rulesTestFill},
	})
	v := NewVariants()
	v.SetVariant("Button", "RulesForeign")
	// Re-tag as foreign-owned (seed helper registers unowned).
	v.editVariant(func(vr *catalog.Variant) { vr.Owner = "mci" })
	t.Cleanup(func() { catalog.UnregisterVariant("Button", "RulesForeign") })
	v.SetVariant("Button", "RulesForeign")

	rows := pageProps(v.RulesSource(), "")
	if len(rows.Items) != 1 {
		t.Fatalf("RulesSource = %d rows, want 1", len(rows.Items))
	}
	kids := pageProps(v.RulesSource(), rows.Items[0].Key)
	if len(kids.Items) == 0 {
		t.Fatalf("foreign rule should still expand for inspection")
	}
	for _, k := range kids.Items {
		if k.Kind != inputs.PropertyNote {
			t.Errorf("foreign child %q should be a note, got kind %v", k.Label, k.Kind)
		}
	}
	if v.ruleAddBtn != nil && v.ruleAddBtn.Base().IsVisible() {
		t.Errorf("add-rule button should hide for a foreign-owned variant")
	}
}

// TestRuleWhenSummary pins the When column's sentence rendering: states,
// predicates, set operands, tags, and the honest never-matches note.
func TestRuleWhenSummary(t *testing.T) {
	cases := []struct {
		rule catalog.CondRule
		want string
	}{
		{catalog.CondRule{Ref: "count", Op: "greater_than", Value: "30"}, "count > 30"},
		{catalog.CondRule{Op: "equals", Value: "a"}, "value is a"},
		{catalog.CondRule{Ref: "lens", Op: "is_one_of", Values: []string{"a", "b"}}, "lens is one of {a, b}"},
		{catalog.CondRule{Ref: "lens", Op: "is_not_one_of", Values: []string{"a"}}, "lens is not one of {a}"},
		{catalog.CondRule{States: []string{"selected"}, Ref: "count", Op: "less_than", Value: "3"}, "selected: count < 3"},
		{catalog.CondRule{Tag: "under"}, "tag: under"},
		{catalog.CondRule{Ref: "count", Op: "equals", Value: "  "}, "count (never matches — empty)"},
		{catalog.CondRule{Ref: "count", Op: "between", Value: "1"}, "count ? between"},
	}
	for _, c := range cases {
		if got := ruleWhenSummary(c.rule); got != c.want {
			t.Errorf("ruleWhenSummary(%+v) = %q, want %q", c.rule, got, c.want)
		}
	}
}

// TestVariantPicker_ChipOffersFilter verifies the Chip's built-in Filter
// variant is offered by the picker: selecting a Chip surfaces its variants,
// and Filter is among them (a pickable, droppable variant).
func TestVariantPicker_ChipOffersFilter(t *testing.T) {
	v := NewVariants()
	v.SetBase("Chip")
	if v.base != "Chip" {
		t.Fatalf("SetBase should switch base to Chip, got %q", v.base)
	}
	if v.picker == nil {
		t.Fatal("wire() should resolve the variant picker")
	}
	opts := v.picker.Options()
	if indexOfFilter(opts) < 0 {
		t.Fatalf("Chip picker options = %v, want Filter among them", opts)
	}
}

// indexOfFilter reports the index of "Filter" in opts, or -1 when absent.
func indexOfFilter(opts []string) int {
	for i, o := range opts {
		if o == "Filter" {
			return i
		}
	}
	return -1
}

// TestVariants_ToggleShowWritesInspectorFields: unchecking Show for a field on a
// custom variant narrows its InspectorFields allow-list.
func TestVariants_ToggleShowWritesInspectorFields(t *testing.T) {
	v := NewVariants()
	v.duplicateCurrent()
	t.Cleanup(func() { catalog.UnregisterVariant("Button", v.variantName) })

	// Gather the content field set and the Show state the tab currently renders
	// (an unconfigured variant shows every field it doesn't control).
	w, _ := catalog.Get("Button")
	var content []string
	shownNow := map[string]bool{}
	for _, f := range w.AllFields() {
		if w.Group(f.Name) == "Style" {
			continue
		}
		content = append(content, f.Name)
		shownNow[f.Name] = true
	}
	v.editVariant(func(vr *catalog.Variant) { toggleVariantShow(vr, "IconName", false, content, shownNow) })

	vr, _ := catalog.LookupVariant("Button", v.variantName)
	if len(vr.InspectorFields) == 0 {
		t.Fatalf("hiding one field should produce a non-empty allow-list (the rest)")
	}
	for _, f := range vr.InspectorFields {
		if f == "IconName" {
			t.Errorf("IconName should be excluded from InspectorFields after hiding it")
		}
	}
}

// TestVariantPicker_OffersTier2Variants: the inspector's variant picker lists
// the Tier-2 looks — Split and SplitOutlined on a ButtonGroup, Feed on a
// Timeline, Toolbar on a DateRangePicker.
func TestVariantPicker_OffersTier2Variants(t *testing.T) {
	for base, want := range map[string][]string{
		"ButtonGroup":     {"Split", "SplitOutlined"},
		"Timeline":        {"Feed"},
		"DateRangePicker": {"Toolbar"},
	} {
		v := NewVariants()
		v.SetBase(base)
		if v.picker == nil {
			t.Fatalf("%s: no variant picker", base)
		}
		opts := v.picker.Options()
		for _, w := range want {
			found := false
			for _, o := range opts {
				if o == w {
					found = true
				}
			}
			if !found {
				t.Errorf("%s picker options = %v, want %q among them", base, opts, w)
			}
		}
	}
}
