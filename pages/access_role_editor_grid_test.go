package pages

import (
	"fmt"
	"image/color"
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

// editorFixtureData builds the catalog and role detail shared by the
// standalone gridTestFixture and the real-shell layout helper.
func editorFixtureData(rules []access.Rule) (access.Catalog, access.RoleDetail) {
	tables := []access.SchemaTable{
		{Name: "Invoices", Fragment: "core"},
		{Name: "Customers", Fragment: "core"},
		{Name: "Products", Fragment: "core"},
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
	return cat, access.RoleDetail{ID: "r1", GroupID: "g1", Name: "editor", MemberCount: 2, Template: "standard", Rules: rules}
}

// gridTestFixture builds an editor over tables from two fragments, one
// ticket kind, a plugin handler and a channel, with condition columns
// on the first table.
func gridTestFixture(rules []access.Rule) *AccessRoleEditor {
	cat, detail := editorFixtureData(rules)
	e := NewAccessRoleEditor()
	e.setFixture(cat, detail, "system.acme")
	e.Open("r1", "system.acme")
	return e
}

// shellEditor opens the role editor in the real shell at 1400x900, staged
// with the gridTestFixture catalog and rules, and lays the window out.
// When selectWrite is set, the invoices write cell is selected before the
// final layout, so the condition row is shown. The editor returned is
// laid out inside the shell (1240x712), not at the full viewport.
func shellEditor(t *testing.T, rules []access.Rule, selectWrite bool) *AccessRoleEditor {
	t.Helper()
	if err := appsettings.Save(appsettings.Settings{ServerURL: "http://127.0.0.1:1/query", APIKey: "token-1"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appsettings.Save(appsettings.Settings{}) })
	shell := newTestShell(t)
	mw := newTestWindow(t, shell)
	mw.MeasureAndLayout(1400, 900)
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
	cat, detail := editorFixtureData(rules)
	page.editor.setFixture(cat, detail, "system.acme")
	page.groups = []access.Group{{ID: "g1", Name: "Acme", Path: "system.acme"}}
	page.editor.groups = page.groups
	page.editor.groupID = "g1"
	if page.tree != nil {
		page.tree.SetVisible(false)
	}
	if page.tabs != nil {
		page.tabs.SetVisible(false)
	}
	page.editor.SetVisible(true)
	page.editor.Open("r1", "system.acme")
	if selectWrite {
		for _, s := range page.editor.catalog.Sections {
			for _, r := range s.Rows {
				if r.Resource == "invoices" {
					page.editor.selectCell(r, "write", s.Name)
				}
			}
		}
	}
	for i := 0; i < 5; i++ {
		mw.UpdateRoot()
		mw.MeasureAndLayout(1400, 900)
	}
	return page.editor
}

// layoutEditorAt lays the editor out at an arbitrary viewport.
func layoutEditorAt(e *AccessRoleEditor, w, h int) {
	e.Measure(render.Constraints{MaxW: w, MaxH: h})
	e.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
}

// editorNodeFor finds the visible data row for a resource.
func editorNodeFor(e *AccessRoleEditor, resource string) *inputs.TreeNode {
	for _, n := range dataRows(e) {
		if r, ok := n.Record["row"].(access.Row); ok && r.Resource == resource {
			return n
		}
	}
	return nil
}

// makeEditorNode builds a synthetic node for cellStyleFor tests.
func makeEditorNode(resource, label, section string, actions []string) *inputs.TreeNode {
	n := &inputs.TreeNode{Label: label}
	n.Record = map[string]any{"row": access.Row{Resource: resource, Label: label, Actions: actions}, "section": section}
	return n
}

// assertEditorColumns checks the shared column sizing on editor-data.
func assertEditorColumns(t *testing.T, e *AccessRoleEditor) {
	t.Helper()
	tr := e.trees["editor-data"]
	widths := tr.ColumnWidths()
	if len(widths) != 8 {
		t.Fatalf("editor-data columns = %d, want 8", len(widths))
	}
	sum := 0
	for _, w := range widths {
		sum += w
	}
	if sum > tr.Bounds().W {
		t.Fatalf("column widths sum %d exceeds table width %d", sum, tr.Bounds().W)
	}
	if widths[0] < 160 {
		t.Fatalf("name column width %d, want at least 160", widths[0])
	}
	for i := 1; i < 8; i++ {
		if widths[i] != widths[1] {
			t.Fatalf("action column %d width %d != %d", i, widths[i], widths[1])
		}
		if widths[i] < 72 || widths[i] > 96 {
			t.Fatalf("action column %d width %d outside 72..96", i, widths[i])
		}
	}
	for _, label := range []string{"Customers", "Invoices", "Products", "AccessRequests"} {
		lab := findEditorLabel(e, label)
		if lab == nil {
			t.Fatalf("label %q not found", label)
		}
		if lab.Bounds().W < render.MeasureUITextWidth(label) {
			t.Fatalf("label %q width %d < text width %d", label, lab.Bounds().W, render.MeasureUITextWidth(label))
		}
	}
}

func TestEditorAllColumnsFit(t *testing.T) {
	if testing.Short() {
		t.Skip("real-shell version; the standalone column checks run under -short")
	}
	cond := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpLte, Ref: "row.amount", Val: "50000"},
		{Op: predicate.OpEq, Ref: "row.owner_user_id", Val: predicate.RefValue("actor.id")},
	}}
	e := shellEditor(t, []access.Rule{
		{ID: "1", Resource: "invoices", Action: "write", Effect: "allow", Conditional: true, Condition: &cond},
		{ID: "2", Resource: "invoices", Action: "delete", Effect: "deny"},
		{ID: "3", Resource: "customers", Action: "write", Effect: "deny"},
	}, false)
	assertEditorColumns(t, e)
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

func TestEditorOwnerColumnReachableWhenNarrow(t *testing.T) {
	e := gridTestFixture(nil)
	layoutEditorAt(e, 900, 700)
	tr := e.trees["editor-data"]
	widths := tr.ColumnWidths()
	sum := 0
	for _, w := range widths {
		sum += w
	}
	if sum <= tr.Bounds().W {
		t.Fatalf("columns fit at 900px (sum %d <= width %d); narrow case not exercised", sum, tr.Bounds().W)
	}
	maxX := tr.TotalColumnsWidth() - tr.Bounds().W
	if maxX <= 0 {
		t.Fatalf("horizontal scroll range = %d, want positive", maxX)
	}
	tr.SetScrollOffset(maxX, 0)
	rows := tr.VisibleNodes()
	idx := -1
	for i, n := range rows {
		if !n.IsSubheader {
			if r, ok := n.Record["row"].(access.Row); ok && r.Resource == "invoices" {
				idx = i
			}
		}
	}
	if idx < 0 {
		t.Fatal("invoices row not visible")
	}
	owner := tr.CellRect(idx, 7)
	if owner.W == 0 || owner.X < tr.Bounds().X || owner.Right() > tr.Bounds().Right() {
		t.Fatalf("owner cell %+v outside table bounds %+v", owner, tr.Bounds())
	}
	name := tr.CellRect(idx, 0)
	if name.X != tr.Bounds().X {
		t.Fatalf("name cell X %d, want table left edge %d", name.X, tr.Bounds().X)
	}
}

func TestEditorGridHeight(t *testing.T) {
	if testing.Short() {
		t.Skip("real-shell version; TestEditorControlsStayOnScreenStandalone covers the -short tier")
	}
	e := shellEditor(t, []access.Rule{
		{ID: "1", Resource: "invoices", Action: "write", Effect: "allow"},
	}, false)
	tmpl := core.FindByID(e, "editor-template")
	if tmpl == nil || !tmpl.Base().IsVisible() {
		t.Fatal("template note not visible")
	}
	grid := core.FindByID(e, "editor-grid")
	if grid.Bounds().H < 560 {
		t.Fatalf("editor-grid height %d, want at least 560", grid.Bounds().H)
	}
	centres := map[string]int{}
	for _, id := range []string{"editor-back", "editor-title", "editor-chips"} {
		w := core.FindByID(e, id)
		if w == nil || w.Bounds().H <= 0 {
			t.Fatalf("%s missing or has no height", id)
		}
		centres[id] = w.Bounds().Y + w.Bounds().H/2
	}
	for _, id := range []string{"editor-title", "editor-chips"} {
		if d := centres[id] - centres["editor-back"]; d < -4 || d > 4 {
			t.Fatalf("%s centre differs from editor-back by %d px", id, d)
		}
	}
	save := core.FindByID(e, "editor-save")
	if save.Bounds().Y < 0 || save.Bounds().Bottom() > 900 || save.Bounds().Right() > 1400 {
		t.Fatalf("editor-save bounds %+v outside 1400x900", save.Bounds())
	}
}

func TestEditorConditionRowFits(t *testing.T) {
	if testing.Short() {
		t.Skip("real-shell version; the standalone column checks run under -short")
	}
	theme.SetTheme(themes.Light())
	cond := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpLte, Ref: "row.amount", Val: "50000"},
		{Op: predicate.OpEq, Ref: "row.owner_user_id", Val: predicate.RefValue("actor.id")},
	}}
	e := shellEditor(t, []access.Rule{
		{ID: "1", Resource: "invoices", Action: "write", Effect: "allow", Conditional: true, Condition: &cond},
		{ID: "2", Resource: "invoices", Action: "delete", Effect: "deny"},
		{ID: "3", Resource: "customers", Action: "write", Effect: "deny"},
	}, true)
	assertEditorColumns(t, e)
	ruleEditor := core.FindByID(e, "editor-rule-editor")
	if ruleEditor == nil || !ruleEditor.Base().IsVisible() {
		t.Fatal("rule editor not visible for conditional write cell")
	}
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w.Base().IsVisible() && w.Bounds().Right() > ruleEditor.Bounds().Right() {
			t.Errorf("descendant %s right edge %d past rule editor right edge %d", w.ID(), w.Bounds().Right(), ruleEditor.Bounds().Right())
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	for _, c := range ruleEditor.Children() {
		walk(c)
	}
	if e.condHost.IsVisible() && e.ruleEditor != nil && !e.ruleEditor.IsVisible() {
		t.Fatal("condition host visible but rule editor hidden")
	}
}

// selectRow selects one cell of the editor's fixture by resource and action.
func selectRow(t *testing.T, e *AccessRoleEditor, resource, action string) {
	t.Helper()
	for _, s := range e.catalog.Sections {
		for _, r := range s.Rows {
			if r.Resource == resource {
				e.selectCell(r, action, s.Name)
				return
			}
		}
	}
	t.Fatalf("row %q not in catalog", resource)
}

func TestEditorSelectedCellFill(t *testing.T) {
	theme.SetTheme(themes.Light())
	e := gridTestFixture([]access.Rule{
		{ID: "1", Resource: "invoices", Action: "read", Effect: "allow"},
		{ID: "2", Resource: "invoices", Action: "delete", Effect: "deny"},
	})
	inv := makeEditorNode("invoices", "Invoices", "Data", []string{"read", "write", "delete", "subscribe"})
	style := func(col int) inputs.TreeCellStyle { return e.cellStyleFor(inv, col) }
	allowUnsel, emptyUnsel, denyUnsel := style(1), style(2), style(3)
	t.Logf("unselected: allow=%+v empty=%+v deny=%+v", allowUnsel, emptyUnsel, denyUnsel)
	if denyUnsel.Fill == (color.RGBA{}) {
		t.Fatal("unselected deny cell has no fill")
	}
	// Selecting a cell refreshes the tables (renderGrid), so a settled
	// tree is flagged for repaint when the selection moves on: the old
	// cell loses its fill and the new one gains it on the next paint.
	tr := e.trees["editor-data"]
	core.ClearSubtreeRepaint(tr)
	selectRow(t, e, "invoices", "read")
	if !tr.Base().NeedsRepaint() {
		t.Fatal("selecting a cell did not refresh editor-data")
	}
	selAllow := style(1)
	if selAllow.Fill == emptyUnsel.Fill || selAllow.Fill == denyUnsel.Fill {
		t.Fatalf("selected allow fill %+v not distinct", selAllow.Fill)
	}
	if selAllow.Fill == (color.RGBA{}) {
		t.Fatal("selected allow cell has no fill")
	}
	core.ClearSubtreeRepaint(tr)
	selectRow(t, e, "invoices", "write")
	if !tr.Base().NeedsRepaint() {
		t.Fatal("moving the selection did not refresh editor-data")
	}
	selEmpty := style(2)
	if selEmpty.Fill == emptyUnsel.Fill {
		t.Fatal("selected empty cell fill unchanged")
	}
	if selEmpty.Fill == (color.RGBA{}) {
		t.Fatal("selected empty cell has no fill")
	}
	selectRow(t, e, "invoices", "delete")
	selDeny := style(3)
	if selDeny.Fill == denyUnsel.Fill {
		t.Fatal("selected deny cell keeps unselected deny fill")
	}
	if selDeny.Fill == (color.RGBA{}) {
		t.Fatal("selected deny cell has no fill")
	}
	if got := style(1); got.Fill != allowUnsel.Fill {
		t.Fatalf("previous cell fill %+v, want restored %+v", got.Fill, allowUnsel.Fill)
	}
}
