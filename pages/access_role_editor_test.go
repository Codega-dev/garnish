package pages

import (
	"testing"

	"example.com/garnish/app/access"
	"github.com/ricochet2200/glimmer/inputs"
)

func editorTestFixture(name string, members int, rules []access.Rule) *AccessRoleEditor {
	cat := access.BuildCatalog(access.CatalogInput{
		Tables:  []access.SchemaTable{{Name: "Invoices", Fragment: "core"}, {Name: "AccessRequests", IsTicket: true, Fragment: "core"}},
		Plugins: []access.PluginHandlers{{Plugin: "mci", Handlers: []string{"Run"}}},
	})
	e := NewAccessRoleEditor()
	e.setFixture(cat, access.RoleDetail{ID: "r1", GroupID: "g1", Name: name, MemberCount: members, Rules: rules}, "system.acme")
	e.Open("r1", "system.acme")
	return e
}

func TestEditorReadOnly(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"system_admin", "The operator role is not edited here."},
		{"plugin:mci", "omni manages this role: it changes when the plugin's access request is approved."},
	} {
		e := editorTestFixture(tc.name, 5, nil)
		if e.readonlyMsg.Text != tc.want || !e.readonlyMsg.IsVisible() {
			t.Errorf("%s: readonly msg = %q visible=%v, want %q", tc.name, e.readonlyMsg.Text, e.readonlyMsg.IsVisible(), tc.want)
		}
		if e.saveBtn.IsVisible() || e.discardBtn.IsVisible() || e.switchGroup.IsVisible() {
			t.Errorf("%s: read-only editor still shows switch/save/discard", tc.name)
		}
	}
}

func TestEditorConditionalCell(t *testing.T) {
	e := editorTestFixture("editor", 2, []access.Rule{{ID: "1", Resource: "invoices", Action: "read", Effect: "allow", Conditional: true}})
	// Select the conditional cell directly.
	for _, s := range e.catalog.Sections {
		for _, r := range s.Rows {
			if r.Resource == "invoices" {
				e.selectCell(r, "read", s.Name)
			}
		}
	}
	if e.switchGroup.IsVisible() {
		t.Fatal("conditional cell shows a switch")
	}
	if !e.condMsg.IsVisible() || e.condMsg.Text != "This rule has a condition. It cannot be changed here yet." {
		t.Fatalf("conditional msg = %q visible=%v", e.condMsg.Text, e.condMsg.IsVisible())
	}
}

func TestEditorStatusLine(t *testing.T) {
	e := editorTestFixture("editor", 12, nil)
	if e.status.Text != "No unsaved changes." {
		t.Fatalf("initial status = %q", e.status.Text)
	}
	for _, s := range e.catalog.Sections {
		for _, r := range s.Rows {
			if r.Resource == "invoices" {
				e.selectCell(r, "read", s.Name)
			}
		}
	}
	e.onSwitch(1)
	want := "Unsaved changes. Saving ends the open sessions of the 12 people who hold this role; they sign in again."
	if e.status.Text != want {
		t.Fatalf("status = %q, want %q", e.status.Text, want)
	}
}

func TestEditorNonSelectableCell(t *testing.T) {
	e := editorTestFixture("editor", 0, nil)
	for _, s := range e.catalog.Sections {
		for _, r := range s.Rows {
			if r.Resource == "invoices" {
				// "transition" is not an action of a plain table.
				w := e.cellButton(r, "transition", s.Name)
				if _, isBtn := w.(*inputs.Button); isBtn {
					t.Fatal("non-existent cell rendered as a button")
				}
			}
		}
	}
}
