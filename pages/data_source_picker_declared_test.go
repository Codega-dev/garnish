package pages

import (
	"testing"

	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// declaredKindLabels is the kind radio's option list as Build declares it —
// every origin the picker can express, in radio order. The seed setters
// (AddWorkflowOption and friends) must never grow or reorder it: hosts narrow
// the list through RemoveKind, never through hand-composed options.
var declaredKindLabels = []string{"Server table", "Standalone", "Function Call", "Ticket workflow"}

// TestDataSourcePicker_BuildDeclaresEveryCard: the Ticket-workflow card and
// its table combo are declared in Build like the stock three, and wire
// resolves them — the picker composes nothing at seed time.
func TestDataSourcePicker_BuildDeclaresEveryCard(t *testing.T) {
	p := NewDataSourcePicker()
	kind, _ := core.FindByID(p, "SourceKind").(*inputs.RadioButton)
	if kind == nil {
		t.Fatal("SourceKind must resolve")
	}
	if !equalStrs(kind.Options, declaredKindLabels) {
		t.Errorf("declared options = %v, want %v", kind.Options, declaredKindLabels)
	}
	if len(kind.Descriptions) != len(declaredKindLabels) {
		t.Errorf("descriptions = %d, want one per declared option (%d)", len(kind.Descriptions), len(declaredKindLabels))
	}
	wantKinds := []DataSourceKind{DataSourceTable, DataSourceStandalone, DataSourceFunction, DataSourceWorkflow}
	if len(p.kinds) != len(wantKinds) {
		t.Fatalf("kinds = %v, want %v", p.kinds, wantKinds)
	}
	for i, k := range wantKinds {
		if p.kinds[i] != k {
			t.Errorf("kinds[%d] = %v, want %v", i, p.kinds[i], k)
		}
	}

	card, _ := core.FindByID(p, "WorkflowCard").(*inputs.Container)
	if card == nil {
		t.Fatal("WorkflowCard must resolve")
	}
	wf, _ := core.FindByID(p, "WorkflowTable").(*inputs.ComboBox)
	if wf == nil {
		t.Fatal("WorkflowTable must resolve")
	}
	if wf.Parent() == nil || core.Widget(wf.Parent()) != core.Widget(card) {
		t.Error("WorkflowTable must sit inside the declared WorkflowCard")
	}
	if core.Widget(card.Parent()) != core.Widget(kind.OptionContainer(3)) {
		t.Error("WorkflowCard must sit in the Ticket workflow card's option container")
	}
	if p.workflow != wf {
		t.Error("wire must resolve the declared WorkflowTable")
	}
}

// TestDataSourcePicker_BuildDeclaresStandaloneForm: the Standalone card's
// manual-options editor is declared in Build (the same widget type the
// inspector gear opens) and rebinds per collection — SetStandaloneCollection
// must never swap the widget under the card.
func TestDataSourcePicker_BuildDeclaresStandaloneForm(t *testing.T) {
	p := NewDataSourcePicker()
	host, _ := core.FindByID(p, "Container3").(*inputs.Container)
	if host == nil {
		t.Fatal("Container3 must resolve")
	}
	form, _ := core.FindByID(p, "options-form").(*cards.OptionsForm)
	if form == nil {
		t.Fatal("the declared standalone editor (options-form) must resolve")
	}
	if core.Widget(form.Parent()) != core.Widget(host) {
		t.Error("the declared editor must sit inside Container3")
	}
	if p.standaloneForm != form {
		t.Error("wire must resolve the declared standalone editor")
	}
	if form.Rows() != 0 {
		t.Errorf("fresh picker: editor rows = %d, want 0 (no collection bound)", form.Rows())
	}
}

// TestDataSourcePicker_AddWorkflowOptionSeedsOnly: seeding the declared
// workflow card grows nothing — the option list, the card, and the combo all
// stay exactly as Build declared them — and a pick on the declared combo
// flips the kind and reports through the seeded onPick.
func TestDataSourcePicker_AddWorkflowOptionSeedsOnly(t *testing.T) {
	p := NewDataSourcePicker()
	kind, _ := core.FindByID(p, "SourceKind").(*inputs.RadioButton)
	if kind == nil {
		t.Fatal("SourceKind must resolve")
	}
	declared := p.workflow
	picks := 0
	picked := ""
	combo := p.AddWorkflowOption([]string{"tickets", "users"}, "users", func(table string) {
		picks++
		picked = table
	})
	if combo == nil || combo != declared {
		t.Fatal("AddWorkflowOption must return the declared combo")
	}
	if !equalStrs(kind.Options, declaredKindLabels) {
		t.Errorf("seeding changed the option list: %v, want the declared %v", kind.Options, declaredKindLabels)
	}
	if !equalStrs(p.wftables, []string{"tickets", "users"}) {
		t.Errorf("wftables = %v, want [tickets users]", p.wftables)
	}
	if combo.Value() != "users" || combo.Selected != 1 {
		t.Errorf("seeded pick = %q (index %d), want users (index 1)", combo.Value(), combo.Selected)
	}
	if core.FindByID(p, "WorkflowTable") == nil {
		t.Error("seeding must not detach the declared card")
	}

	// SetValue does not fire Changed (seeding stays quiet); a real pick does —
	// ClearSelection is the exported path that publishes one.
	combo.ClearSelection()
	if picks != 1 {
		t.Fatalf("a workflow pick fired onPick %d times, want 1", picks)
	}
	if picked != "" {
		t.Errorf("onPick = %q, want the cleared pick", picked)
	}
	if p.KindIndex() != int(DataSourceWorkflow) {
		t.Errorf("a workflow pick must flip the kind radio: index = %d, want %d",
			p.KindIndex(), int(DataSourceWorkflow))
	}
}

// TestDataSourcePicker_RemoveKindDetachesWorkflowCard: a host that does not
// offer the workflow removes the declared option, and the card subtree goes
// with it — the stock three keep their labels, order, and containers.
func TestDataSourcePicker_RemoveKindDetachesWorkflowCard(t *testing.T) {
	p := NewDataSourcePicker()
	p.AddWorkflowOption([]string{"tickets"}, "tickets", nil)
	kind, _ := core.FindByID(p, "SourceKind").(*inputs.RadioButton)
	if kind == nil {
		t.Fatal("SourceKind must resolve")
	}

	p.RemoveKind(DataSourceWorkflow)

	if want := declaredKindLabels[:3]; !equalStrs(kind.Options, want) {
		t.Errorf("options after RemoveKind = %v, want %v", kind.Options, want)
	}
	if len(kind.Descriptions) != 3 {
		t.Errorf("descriptions after RemoveKind = %d, want 3 (lockstep with the options)", len(kind.Descriptions))
	}
	if want := []DataSourceKind{DataSourceTable, DataSourceStandalone, DataSourceFunction}; len(p.kinds) != len(want) {
		t.Errorf("kinds after RemoveKind = %v, want %v", p.kinds, want)
	}
	if core.FindByID(p, "WorkflowTable") != nil {
		t.Error("WorkflowTable must be unreachable once its card is removed")
	}
	if core.FindByID(p, "WorkflowCard") != nil {
		t.Error("WorkflowCard must be detached once its option is removed")
	}
	if core.FindByID(p, "SourceTable") == nil || core.FindByID(p, "FunctionCallDropdown") == nil {
		t.Error("the stock cards must survive RemoveKind")
	}
}

// TestDataSourcePicker_StandaloneFormRebindsInPlace: mounting a collection
// rebinds the declared editor (same widget, still inside Container3) and
// unmounting empties it back to the declared skeleton; RefreshStandalone
// rebuilds a bound editor and is inert on an unbound one.
func TestDataSourcePicker_StandaloneFormRebindsInPlace(t *testing.T) {
	p := NewDataSourcePicker()
	host, _ := core.FindByID(p, "Container3").(*inputs.Container)
	form, _ := core.FindByID(p, "options-form").(*cards.OptionsForm)
	if host == nil || form == nil {
		t.Fatal("the declared standalone editor must resolve")
	}

	coll := standaloneTestCollection(t)
	noop := func() {}
	p.SetStandaloneCollection(coll, noop, noop)
	if !p.HasStandaloneEditor() {
		t.Error("mounted collection: picker should host a standalone editor")
	}
	if p.standaloneForm != form || core.Widget(form.Parent()) != core.Widget(host) {
		t.Error("mounting must rebind the declared editor in place, not swap widgets")
	}
	if form.Rows() != coll.Count() {
		t.Errorf("mounted editor: rows = %d, want one per option (%d)", form.Rows(), coll.Count())
	}
	p.RefreshStandalone() // rebuilds the bound editor — must not panic or rebind
	if p.standaloneForm != form {
		t.Error("RefreshStandalone must not swap the declared editor")
	}

	p.SetStandaloneCollection(nil, nil, nil)
	if p.HasStandaloneEditor() {
		t.Error("cleared collection: picker should host no standalone editor")
	}
	if form.Rows() != 0 {
		t.Errorf("cleared editor: rows = %d, want 0 (back to the declared skeleton)", form.Rows())
	}
	if core.Widget(form.Parent()) != core.Widget(host) {
		t.Error("clearing must not detach the declared editor from Container3")
	}
	p.RefreshStandalone() // inert while unbound
	if core.FindByID(p, "options-form") == nil {
		t.Error("the declared editor must stay declared while unbound")
	}
}
