package pages

import (
	"encoding/json"
	"testing"

	"example.com/garnish/app/access"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

func conditionTestFixture(name string, rules []access.Rule) *AccessRoleEditor {
	cat := access.BuildCatalog(access.CatalogInput{
		Tables:  []access.SchemaTable{{Name: "Invoices", Fragment: "core"}, {Name: "AccessRequests", IsTicket: true, Fragment: "core"}},
		Plugins: []access.PluginHandlers{{Plugin: "mci", Handlers: []string{"Run"}}},
		ConditionTables: map[string]access.ConditionTable{"invoices": {
			Name: "Invoices",
			Columns: []access.TableColumn{
				{Name: "amount", Type: "int"},
				{Name: "status", Type: "enum", EnumValues: []string{"open", "paid"}},
				{Name: "owner_user_id", Type: "uuid"},
			},
		}},
	})
	e := NewAccessRoleEditor()
	e.setFixture(cat, access.RoleDetail{ID: "r1", GroupID: "g1", Name: name, MemberCount: 1, Rules: rules}, "system.acme")
	e.Open("r1", "system.acme")
	return e
}

func selectCellBy(e *AccessRoleEditor, resource, action string) {
	for _, s := range e.catalog.Sections {
		for _, r := range s.Rows {
			if r.Resource == resource {
				e.selectCell(r, action, s.Name)
			}
		}
	}
}

func TestEditorConditionAreaPresence(t *testing.T) {
	e := conditionTestFixture("editor", []access.Rule{
		{ID: "1", Resource: "invoices", Action: "write", Effect: "allow"},
		{ID: "2", Resource: "invoices", Action: "read", Effect: "allow"},
		{ID: "3", Resource: "handler:run", Action: "invoke", Effect: "allow"},
		{ID: "4", Resource: "schema", Action: "write", Effect: "allow"},
	})
	selectCellBy(e, "invoices", "write")
	if e.ruleEditor == nil || !e.condHost.IsVisible() {
		t.Fatal("Edit on a table with effect allow shows no condition area")
	}
	if e.ruleEditor.Variant() != inputs.RulePanel {
		t.Fatalf("density = %v, want Panel", e.ruleEditor.Variant())
	}
	for _, tc := range []struct{ res, act string }{
		{"invoices", "read"}, {"handler:run", "invoke"}, {"schema", "write"},
	} {
		selectCellBy(e, tc.res, tc.act)
		if e.condHost.IsVisible() {
			t.Fatalf("%s/%s shows a condition area", tc.res, tc.act)
		}
	}
	// No rule: select delete on invoices (no rule).
	selectCellBy(e, "invoices", "delete")
	if e.condHost.IsVisible() {
		t.Fatal("No rule cell shows a condition area")
	}
}

func TestEditorConditionSavesAcceptanceText(t *testing.T) {
	e := conditionTestFixture("editor", []access.Rule{
		{ID: "1", Resource: "invoices", Action: "write", Effect: "allow"},
	})
	selectCellBy(e, "invoices", "write")
	if e.ruleEditor == nil {
		t.Fatal("no editor")
	}
	// Start from the unconditioned cell through the Add control, the way
	// a user would: the editor appears only after startCondition.
	if e.ruleEditor.IsVisible() {
		t.Fatal("unconditioned cell shows a RuleEditor before Add")
	}
	if e.condAddBtn == nil || !e.condAddBtn.IsVisible() {
		t.Fatal("unconditioned cell shows no Add a condition control")
	}
	e.startCondition()
	if !e.ruleEditor.IsVisible() {
		t.Fatal("Add a condition did not reveal the RuleEditor")
	}
	n := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpLte, Ref: "row.amount", Val: "50000"},
		{Op: predicate.OpEq, Ref: "row.owner_user_id", Val: predicate.RefValue("actor.id")},
	}}
	e.ruleEditor.SetNode(n)
	e.onConditionChanged(n)
	changes := access.DiffRules(e.original, e.edited)
	if len(changes) != 1 || !changes[0].HasCondition {
		t.Fatalf("changes = %+v, want one update with condition", changes)
	}
	b, _ := json.Marshal(changes[0].Condition)
	want := `{"op":"and","args":[{"op":"lte","ref":"row.amount","val":"50000"},{"op":"eq","ref":"row.owner_user_id","val":{"ref":"actor.id"}}]}`
	if string(b) != want {
		t.Fatalf("saved condition = %s, want %s", b, want)
	}
}

func TestEditorSaveBlockedWhenIncomplete(t *testing.T) {
	e := conditionTestFixture("editor", []access.Rule{
		{ID: "1", Resource: "invoices", Action: "write", Effect: "allow"},
	})
	selectCellBy(e, "invoices", "write")
	if e.ruleEditor == nil {
		t.Fatal("no editor")
	}
	// An untouched unconditioned cell shows only the always text, no
	// editor, and Save is not blocked.
	if e.ruleEditor.IsVisible() {
		t.Fatal("unconditioned cell shows a RuleEditor")
	}
	if e.condAlways == nil || !e.condAlways.IsVisible() ||
		e.condAlways.Text != "Always allowed. Add a condition to narrow it." {
		t.Fatalf("always text = %q visible=%v", e.condAlways.Text, e.condAlways.IsVisible())
	}
	// Start editing through the Add control, as a user would: a blank
	// leaf is incomplete and blocks Save.
	e.startCondition()
	if !e.ruleEditor.IsVisible() {
		t.Fatal("Add a condition did not reveal the RuleEditor")
	}
	if e.ruleEditor.Complete() {
		t.Fatal("blank editor reported complete")
	}
	e.save()
	if e.condBlock == nil || !e.condBlock.IsVisible() || e.condBlock.Text == "" {
		t.Fatal("incomplete condition did not block Save with a reason")
	}
}

func TestEditorReadOnlyNoRuleEditor(t *testing.T) {
	e := conditionTestFixture("system_admin", []access.Rule{
		{ID: "1", Resource: "invoices", Action: "write", Effect: "allow"},
	})
	selectCellBy(e, "invoices", "write")
	if e.ruleEditor == nil || e.ruleEditor.IsVisible() {
		t.Fatal("read-only role shows a RuleEditor")
	}
}
