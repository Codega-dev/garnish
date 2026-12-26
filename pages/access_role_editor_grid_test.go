package pages

import (
	"fmt"
	"strings"
	"testing"

	"encoding/json"

	"example.com/garnish/app/access"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// gridTestFixture builds an editor over tables from two fragments, one
// ticket kind, a plugin handler and a channel, with condition columns
// on the first table.
func gridTestFixture(rules []access.Rule) *AccessRoleEditor {
	tables := []access.SchemaTable{
		{Name: "Invoices", Fragment: "core"},
		{Name: "Customers", Fragment: "core"},
		{Name: "AccessRequests", IsTicket: true, Fragment: "core"},
		{Name: "Notes", Fragment: "acme"},
	}
	cat := access.BuildCatalog(access.CatalogInput{
		Tables:   tables,
		Plugins:  []access.PluginHandlers{{Plugin: "mci", Handlers: []string{"Run"}}},
		Channels: []access.ChannelDecl{{Name: "chat.*"}},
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
	e.setFixture(cat, access.RoleDetail{ID: "r1", GroupID: "g1", Name: "editor", MemberCount: 2, Rules: rules}, "system.acme")
	e.Open("r1", "system.acme")
	return e
}

func layoutEditor(e *AccessRoleEditor) {
	e.Measure(render.Constraints{MaxW: 1400, MaxH: 900})
	e.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: 900})
}

func dataRows(e *AccessRoleEditor) []*inputs.TreeNode {
	var out []*inputs.TreeNode
	for _, n := range e.trees["editor-data"].VisibleNodes() {
		if !n.IsSubheader {
			out = append(out, n)
		}
	}
	return out
}

func TestEditorColumnsAlign(t *testing.T) {
	e := gridTestFixture(nil)
	layoutEditor(e)
	tr := e.trees["editor-data"]
	rows := dataRows(e)
	if len(rows) < 3 {
		t.Fatalf("data rows = %d, want at least 3", len(rows))
	}
	// Column 1 = View, column 3 = Delete.
	for _, col := range []int{1, 3} {
		want := tr.CellRect(0, col)
		if want.W == 0 {
			t.Fatalf("col %d first rect is zero: %+v", col, want)
		}
		for i := range rows {
			got := tr.CellRect(i, col)
			if got.X != want.X || got.W != want.W {
				t.Fatalf("col %d row %d rect %+v, want X/W of %+v", col, i, got, want)
			}
		}
	}
}

func TestEditorEveryOfferedCellHasATarget(t *testing.T) {
	e := gridTestFixture(nil)
	for _, s := range e.catalog.Sections {
		if s.Name == "Other rules" {
			continue
		}
		for _, r := range s.Rows {
			for _, a := range []string{"read", "write", "delete", "subscribe", "transition", "assign", "change_owner", "invoke"} {
				w := e.cellButton(r, a, s.Name)
				offers := false
				for _, ra := range r.Actions {
					if ra == a {
						offers = true
					}
				}
				if !offers {
					if w != nil {
						t.Fatalf("%s/%s not offered but cellButton returned %T", r.Resource, a, w)
					}
					continue
				}
				if w == nil {
					t.Fatalf("%s/%s offered but no widget", r.Resource, a)
				}
				b := findEditorButton(w, "editor-cell-"+r.Resource+"-"+a)
				if b == nil {
					t.Fatalf("%s/%s: no button with expected id in %T", r.Resource, a, w)
				}
				if b.Label.IconName == "" {
					t.Fatalf("%s/%s: button has no icon", r.Resource, a)
				}
			}
		}
	}
}

func findEditorButton(w core.Widget, id string) *inputs.Button {
	if w == nil {
		return nil
	}
	if b, ok := w.(*inputs.Button); ok && b.ID() == id {
		return b
	}
	for _, c := range w.Children() {
		if b := findEditorButton(c, id); b != nil {
			return b
		}
	}
	return nil
}

func findEditorLabel(w core.Widget, text string) *inputs.Label {
	if w == nil {
		return nil
	}
	if l, ok := w.(*inputs.Label); ok && l.Text == text {
		return l
	}
	for _, c := range w.Children() {
		if l := findEditorLabel(c, text); l != nil {
			return l
		}
	}
	return nil
}

func editorCondNode(t *testing.T, js string) *predicate.Node {
	t.Helper()
	var n predicate.Node
	if err := json.Unmarshal([]byte(js), &n); err != nil {
		t.Fatal(err)
	}
	return &n
}

func TestEditorCellMarks(t *testing.T) {
	theme.SetTheme(themes.Light())
	cond := editorCondNode(t, `{"op":"eq","ref":"row.status","val":"open"}`)
	e := gridTestFixture([]access.Rule{
		{ID: "1", Resource: "invoices", Action: "write", Effect: "allow", Condition: cond},
		{ID: "2", Resource: "customers", Action: "read", Effect: "deny"},
		{ID: "3", Resource: "notes", Action: "read", Effect: "allow"},
	})
	byRes := map[string]access.Row{}
	for _, r := range e.catalog.Sections[0].Rows {
		byRes[r.Resource] = r
	}
	// Conditional allow: caption "if".
	w := e.cellButton(byRes["invoices"], "write", "Data")
	if findEditorLabel(w, "if") == nil {
		t.Fatalf("conditional allow cell has no \"if\" caption: %T", w)
	}
	// Plain deny: close icon, fill from CellStyleFor.
	denyW := e.cellButton(byRes["customers"], "read", "Data")
	if b := findEditorButton(denyW, "editor-cell-customers-read"); b == nil || b.Label.IconName != theme.IconClose {
		t.Fatalf("deny button icon = %v, want %s", b, theme.IconClose)
	}
	for _, n := range e.trees["editor-data"].VisibleNodes() {
		if r, ok := n.Record["row"].(access.Row); ok && r.Resource == "customers" {
			if st := e.cellStyleFor(n, 1); st.Fill.A == 0 {
				t.Fatal("deny cell has no fill from CellStyleFor")
			}
		}
	}
	// Plain allow: check icon, no caption, no fill.
	allowW := e.cellButton(byRes["notes"], "read", "Data")
	if findEditorLabel(allowW, "if") != nil || findEditorLabel(allowW, "several") != nil {
		t.Fatal("plain allow cell unexpectedly has a caption")
	}
	if b := findEditorButton(allowW, "editor-cell-notes-read"); b == nil || b.Label.IconName != theme.IconCheck {
		t.Fatalf("allow button icon = %v, want %s", b, theme.IconCheck)
	}
	for _, n := range e.trees["editor-data"].VisibleNodes() {
		if r, ok := n.Record["row"].(access.Row); ok && r.Resource == "notes" {
			if st := e.cellStyleFor(n, 1); st.Fill.A != 0 {
				t.Fatal("plain allow cell unexpectedly has a fill")
			}
		}
	}
	// No rule: horizontal rule icon.
	noneW := e.cellButton(byRes["notes"], "delete", "Data")
	if b := findEditorButton(noneW, "editor-cell-notes-delete"); b == nil || b.Label.IconName != theme.IconHorizontalRule {
		t.Fatalf("no-rule button icon = %v, want %s", b, theme.IconHorizontalRule)
	}
}

func TestEditorSelectedCellIsChecked(t *testing.T) {
	e := gridTestFixture(nil)
	for _, r := range e.catalog.Sections[0].Rows {
		if r.Resource == "invoices" {
			e.selectCell(r, "read", "Data")
		}
	}
	if e.selected == nil {
		t.Fatal("no selection")
	}
	checked := 0
	for _, w := range e.trees["editor-data"].Children() {
		_ = w
	}
	// Rebuild cells and inspect the built button directly.
	for _, r := range e.catalog.Sections[0].Rows {
		if r.Resource == "invoices" {
			w := e.cellButton(r, "read", "Data")
			b := findEditorButton(w, "editor-cell-invoices-read")
			if b == nil || !b.Checked() {
				t.Fatalf("selected button not checked: %v", b)
			}
			// Clicking it again must leave it checked.
			b.TriggerClick()
			if !b.Checked() {
				t.Fatal("clicking the selected cell left it unchecked")
			}
			checked++
		}
	}
	if checked != 1 {
		t.Fatalf("checked count = %d, want 1", checked)
	}
	// A non-selected cell is not checked.
	for _, r := range e.catalog.Sections[0].Rows {
		if r.Resource == "customers" {
			w := e.cellButton(r, "read", "Data")
			if b := findEditorButton(w, "editor-cell-customers-read"); b != nil && b.Checked() {
				t.Fatal("non-selected cell button is checked")
			}
		}
	}
}

func TestEditorOtherRules(t *testing.T) {
	e := gridTestFixture([]access.Rule{
		{ID: "9", Resource: "legacy_thing", Action: "write", Effect: "allow"},
	})
	if !e.otherTree.IsVisible() || !e.otherNote.IsVisible() {
		t.Fatal("other rules present but editor-other / editor-other-note hidden")
	}
	found := false
	for _, n := range e.otherTree.VisibleNodes() {
		if r, ok := n.Record["other"].(access.Rule); ok && r.Resource == "legacy_thing" {
			found = true
			if w := e.cellFor(n, 0); w == nil || w.(*inputs.Label).Text != "legacy_thing" {
				t.Fatalf("other col 0 = %v, want legacy_thing", w)
			}
			if w := e.cellFor(n, 1); w == nil || w.(*inputs.Label).Text != "write" {
				t.Fatalf("other col 1 = %v, want write", w)
			}
			if w := e.cellFor(n, 2); w == nil || w.(*inputs.Label).Text != "allow" {
				t.Fatalf("other col 2 = %v, want allow", w)
			}
		}
	}
	if !found {
		t.Fatal("other rule not in editor-other")
	}
	e2 := gridTestFixture(nil)
	if e2.otherTree.IsVisible() || e2.otherNote.IsVisible() {
		t.Fatal("no other rules but editor-other / editor-other-note visible")
	}
}

func TestEditorGroupChip(t *testing.T) {
	e := NewAccessRoleEditor()
	e.groups = []access.Group{
		{ID: "sys", Name: "System", Path: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme"},
		{ID: "sales", Name: "Sales", Path: "system.acme.sales"},
	}
	e.groupID = "sales"
	e.setFixture(access.BuildCatalog(access.CatalogInput{
		Tables: []access.SchemaTable{{Name: "Invoices", Fragment: "core"}},
	}), access.RoleDetail{ID: "r1", GroupID: "sales", Name: "editor", MemberCount: 1}, "system.acme.sales")
	e.Open("r1", "system.acme.sales")
	if e.chipGroup == nil {
		t.Fatal("no group chip")
	}
	if e.chipGroup.Text != "Role in Acme / Sales" {
		t.Fatalf("group chip = %q, want %q", e.chipGroup.Text, "Role in Acme / Sales")
	}
	if strings.Contains(e.chipGroup.Text, ".") {
		t.Fatalf("group chip contains a dot: %q", e.chipGroup.Text)
	}
}

func TestEditorSectionGroups(t *testing.T) {
	e := gridTestFixture(nil)
	var subs []string
	for _, n := range e.trees["editor-data"].VisibleNodes() {
		if n.IsSubheader {
			subs = append(subs, n.Label)
		}
	}
	if len(subs) != 2 || subs[0] != "core" || subs[1] != "acme" {
		t.Fatalf("subheaders = %v, want [core acme] in first-seen order", subs)
	}
}

// TestEditorControlsStayOnScreen drives the real shell: the editor is
// opened from the Roles tab on a 40-table fixture and the controls that
// used to be pushed off the window stay inside the viewport. Under -short
// it is replaced by TestEditorControlsStayOnScreenStandalone, which keeps
// the same geometry promise on a standalone editor without a full shell.
func TestEditorControlsStayOnScreen(t *testing.T) {
	if testing.Short() {
		t.Skip("full-shell version; -short stand-in is TestEditorControlsStayOnScreenStandalone")
	}
	if err := appsettings.Save(appsettings.Settings{ServerURL: "http://127.0.0.1:1/query", APIKey: "token-1"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appsettings.Save(appsettings.Settings{}) })
	shell := newTestShell(t)
	mw := newTestWindow(t, shell)
	viewport := render.Rect{X: 0, Y: 0, W: 1400, H: 900}
	mw.MeasureAndLayout(viewport.W, viewport.H)
	rail := mainShellOf(t, shell)
	idx := railIndexOf(rail, "access")
	if idx < 0 {
		t.Fatal("no access page in rail")
	}
	rail.Select(idx)
	page, _ := core.FindByID(shell, "access").(*Access)
	if page == nil || page.editor == nil {
		t.Fatal("access page or editor missing")
	}
	// Stage the fixture through the editor's own seam, then open it the
	// way the Roles tab does.
	tables := make([]access.SchemaTable, 0, 40)
	for i := 0; i < 40; i++ {
		tables = append(tables, access.SchemaTable{Name: fmt.Sprintf("Table%02d", i), Fragment: "core"})
	}
	cat := access.BuildCatalog(access.CatalogInput{
		Tables: tables,
		ConditionTables: map[string]access.ConditionTable{"table00": {
			Name:    "Table00",
			Columns: []access.TableColumn{{Name: "status", Type: "enum", EnumValues: []string{"open", "paid"}}},
		}},
	})
	page.editor.setFixture(cat, access.RoleDetail{ID: "r1", GroupID: "g1", Name: "editor", MemberCount: 1, Rules: []access.Rule{
		{ID: "1", Resource: "table00", Action: "write", Effect: "allow"},
	}}, "system.acme")
	page.groups = []access.Group{{ID: "g1", Name: "Acme", Path: "system.acme"}}
	page.editor.groups = page.groups
	page.editor.groupID = "g1"
	if page.tree != nil {
		page.tree.SetVisible(false)
	}
	page.editor.SetVisible(true)
	page.editor.Open("r1", "system.acme")
	// Select the Edit cell of the first table.
	for _, s := range page.editor.catalog.Sections {
		for _, r := range s.Rows {
			if r.Resource == "table00" {
				page.editor.selectCell(r, "write", s.Name)
			}
		}
	}
	for i := 0; i < 5; i++ {
		mw.UpdateRoot()
		mw.MeasureAndLayout(viewport.W, viewport.H)
	}
	inside := func(id string) render.Rect {
		w := core.FindByID(page.editor, id)
		if w == nil {
			t.Fatalf("widget %s not found", id)
		}
		b := w.Bounds()
		if b.H <= 0 || b.X < viewport.X || b.Y < viewport.Y || b.Right() > viewport.Right() || b.Bottom() > viewport.Bottom() {
			t.Fatalf("%s bounds %+v outside viewport %+v", id, b, viewport)
		}
		return b
	}
	inside("editor-switch")
	inside("editor-summary")
	inside("editor-save")
	// The condition panel must be visible and inside the viewport.
	cond := inside("editor-condition")
	if !page.editor.condHost.IsVisible() {
		t.Fatal("condition panel not visible for allowed Edit cell")
	}
	if cond.H <= 0 {
		t.Fatal("condition panel has no height")
	}
	if page.editor.grid.OverflowY != inputs.OverflowAuto {
		t.Fatalf("editor-grid OverflowY = %v, want OverflowAuto", page.editor.grid.OverflowY)
	}
	if page.tree != nil && page.tree.IsVisible() {
		t.Fatal("access-tree visible while editor is open")
	}
	page.editor.goBack()
	if page.tree == nil || !page.tree.IsVisible() {
		t.Fatal("access-tree not visible after Back")
	}
}

// TestEditorControlsStayOnScreenStandalone is the -short stand-in for
// TestEditorControlsStayOnScreen: same 40-table fixture, same viewport,
// same controls checked inside it — on a standalone editor, which needs no
// full shell, so the -short shell budget holds.
func TestEditorControlsStayOnScreenStandalone(t *testing.T) {
	if !testing.Short() {
		t.Skip("the full-shell TestEditorControlsStayOnScreen covers this tier")
	}
	tables := make([]access.SchemaTable, 0, 40)
	for i := 0; i < 40; i++ {
		tables = append(tables, access.SchemaTable{Name: fmt.Sprintf("Table%02d", i), Fragment: "core"})
	}
	cat := access.BuildCatalog(access.CatalogInput{
		Tables: tables,
		ConditionTables: map[string]access.ConditionTable{"table00": {
			Name:    "Table00",
			Columns: []access.TableColumn{{Name: "status", Type: "enum", EnumValues: []string{"open", "paid"}}},
		}},
	})
	e := NewAccessRoleEditor()
	e.setFixture(cat, access.RoleDetail{ID: "r1", GroupID: "g1", Name: "editor", MemberCount: 1, Rules: []access.Rule{
		{ID: "1", Resource: "table00", Action: "write", Effect: "allow"},
	}}, "system.acme")
	e.groups = []access.Group{{ID: "g1", Name: "Acme", Path: "system.acme"}}
	e.groupID = "g1"
	e.SetVisible(true)
	e.Open("r1", "system.acme")
	for _, s := range e.catalog.Sections {
		for _, r := range s.Rows {
			if r.Resource == "table00" {
				e.selectCell(r, "write", s.Name)
			}
		}
	}
	viewport := render.Rect{X: 0, Y: 0, W: 1400, H: 900}
	layoutEditor(e)
	inside := func(id string) render.Rect {
		w := core.FindByID(e, id)
		if w == nil {
			t.Fatalf("widget %s not found", id)
		}
		b := w.Bounds()
		if b.H <= 0 || b.X < viewport.X || b.Y < viewport.Y || b.Right() > viewport.Right() || b.Bottom() > viewport.Bottom() {
			t.Fatalf("%s bounds %+v outside viewport %+v", id, b, viewport)
		}
		return b
	}
	inside("editor-switch")
	inside("editor-summary")
	inside("editor-save")
	cond := inside("editor-condition")
	if !e.condHost.IsVisible() {
		t.Fatal("condition panel not visible for allowed Edit cell")
	}
	if cond.H <= 0 {
		t.Fatal("condition panel has no height")
	}
	if e.grid.OverflowY != inputs.OverflowAuto {
		t.Fatalf("editor-grid OverflowY = %v, want OverflowAuto", e.grid.OverflowY)
	}
}
