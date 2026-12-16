package tasklist

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func laidOut(t *testing.T) *Tasklist {
	t.Helper()
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
	p := NewTasklist()
	t.Cleanup(func() { core.FireUnmount(p) })
	p.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
	p.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
	return p
}

func tree(p *Tasklist, id string) *inputs.Tree { return core.FindByID(p, id).(*inputs.Tree) }

func click(p *Tasklist, id string) { core.FindByID(p, id).(*inputs.Button).TriggerClick() }

func rows(p *Tasklist, id string) int { return len(tree(p, id).VisibleNodes()) }

// TestSelectingRowsRaisesTheBulkBar: the selection signal is wired in the
// glimmer file, so selecting a row shows the bar with no further call.
func TestSelectingRowsRaisesTheBulkBar(t *testing.T) {
	p := laidOut(t)
	bar := core.FindByID(p, "tasklist-bulk").(*inputs.Container)
	if bar.IsVisible() {
		t.Fatal("bulk bar should start hidden")
	}
	tr := tree(p, "tasklist-todo-tree")
	tr.SetSelected(tr.VisibleNodes()[0], true)
	if !bar.IsVisible() {
		t.Fatal("bulk bar still hidden with a row selected")
	}
	click(p, "tasklist-bulk-clear")
	if bar.IsVisible() {
		t.Error("bulk bar still visible after Clear selection")
	}
}

// TestBulkDeleteRemovesTheSelectedRows.
func TestBulkDeleteRemovesTheSelectedRows(t *testing.T) {
	p := laidOut(t)
	tr := tree(p, "tasklist-done-tree")
	before := rows(p, "tasklist-done-tree")
	tr.SetSelected(tr.VisibleNodes()[0], true)
	click(p, "tasklist-bulk-delete")
	if got := rows(p, "tasklist-done-tree"); got != before-1 {
		t.Fatalf("rows after delete = %d, want %d", got, before-1)
	}
}

// TestAddTaskAppendsARow and TestGroupToggleHidesTheTree cover the group header.
func TestAddTaskAppendsARow(t *testing.T) {
	p := laidOut(t)
	before := rows(p, "tasklist-review-tree")
	click(p, "tasklist-review-add")
	if got := rows(p, "tasklist-review-tree"); got != before+1 {
		t.Fatalf("rows after Add task = %d, want %d", got, before+1)
	}
}

func TestGroupToggleHidesTheTree(t *testing.T) {
	p := laidOut(t)
	click(p, "tasklist-todo-toggle")
	if tree(p, "tasklist-todo-tree").IsVisible() {
		t.Error("tree still visible after collapsing its group")
	}
	click(p, "tasklist-todo-toggle")
	if !tree(p, "tasklist-todo-tree").IsVisible() {
		t.Error("tree hidden after expanding its group again")
	}
}

// TestSidebarCollapses: the collapse button hides the sidebar and reveals the
// button that brings it back, and that button restores it.
func TestSidebarCollapses(t *testing.T) {
	p := laidOut(t)
	side := core.FindByID(p, "tasklist-sidebar").(*inputs.Container)
	open := core.FindByID(p, "tasklist-sidebar-open").(*inputs.Button)
	if open.IsVisible() {
		t.Fatal("show-sidebar button should start hidden")
	}
	click(p, "tasklist-sidebar-collapse")
	if side.IsVisible() || !open.IsVisible() {
		t.Fatalf("after collapse: sidebar visible=%v open visible=%v", side.IsVisible(), open.IsVisible())
	}
	click(p, "tasklist-sidebar-open")
	if !side.IsVisible() || open.IsVisible() {
		t.Fatalf("after reopening: sidebar visible=%v open visible=%v", side.IsVisible(), open.IsVisible())
	}
}

// TestSearchesNarrowTheirTrees: the task search filters the groups by name and
// the sidebar search filters the workspace tree; emptying a box restores both.
func TestSearchesNarrowTheirTrees(t *testing.T) {
	p := laidOut(t)
	all := rows(p, "tasklist-todo-tree")
	search := core.FindByID(p, "tasklist-search").(*inputs.TextInput)
	search.SetText("audit")
	if got := rows(p, "tasklist-todo-tree"); got != 1 {
		t.Fatalf("rows matching %q = %d, want 1", "audit", got)
	}
	search.SetText("")
	if got := rows(p, "tasklist-todo-tree"); got != all {
		t.Fatalf("rows after clearing = %d, want %d", got, all)
	}
	navAll := rows(p, "tasklist-nav")
	core.FindByID(p, "tasklist-sidebar-search").(*inputs.TextInput).SetText("hiring")
	if got := rows(p, "tasklist-nav"); got >= navAll {
		t.Errorf("sidebar rows for %q = %d, want fewer than %d", "hiring", got, navAll)
	}
}

// TestSubtasksToggleFoldsTheSubtaskRows.
func TestSubtasksToggleFoldsTheSubtaskRows(t *testing.T) {
	p := laidOut(t)
	open := rows(p, "tasklist-todo-tree")
	click(p, "tasklist-subtasks") // checked -> unchecked
	folded := rows(p, "tasklist-todo-tree")
	if folded >= open {
		t.Fatalf("rows with subtasks folded = %d, want fewer than %d", folded, open)
	}
	click(p, "tasklist-subtasks")
	if got := rows(p, "tasklist-todo-tree"); got != open {
		t.Fatalf("rows with subtasks shown again = %d, want %d", got, open)
	}
}

// TestMeToggleShowsOnlyMyTasks.
func TestMeToggleShowsOnlyMyTasks(t *testing.T) {
	p := laidOut(t)
	all := rows(p, "tasklist-todo-tree")
	click(p, "tasklist-me")
	mine := rows(p, "tasklist-todo-tree")
	if mine == 0 || mine >= all {
		t.Fatalf("rows for Me = %d, want between 1 and %d", mine, all-1)
	}
	click(p, "tasklist-me")
	if got := rows(p, "tasklist-todo-tree"); got != all {
		t.Fatalf("rows after Me off = %d, want %d", got, all)
	}
}

// TestAddColumnPlus: the header "+" appends a column to its own tree only.
func TestAddColumnPlus(t *testing.T) {
	p := laidOut(t)
	todo, done := tree(p, "tasklist-todo-tree"), tree(p, "tasklist-done-tree")
	before, doneBefore := len(todo.Columns()), len(done.Columns())
	p.addColumn("tasklist-todo-tree")
	if len(todo.Columns()) != before+1 || len(done.Columns()) != doneBefore {
		t.Fatalf("columns todo %d->%d, done %d->%d", before, len(todo.Columns()), doneBefore, len(done.Columns()))
	}
}

// TestEveryCellTemplateNamesABuildColumn: a template keyed by a title Build()
// does not declare would silently never apply.
func TestEveryCellTemplateNamesABuildColumn(t *testing.T) {
	p := laidOut(t)
	for _, id := range groupIDs {
		titles := map[string]bool{}
		for _, c := range tree(p, id).Columns() {
			titles[c.Title] = true
		}
		for name := range cellTemplates {
			if !titles[name] {
				t.Errorf("%s: cellTemplates names column %q, which Build() does not declare", id, name)
			}
		}
	}
}

// TestTemplatedCellsAreCatalogWidgets: the tag chips and progress bars on screen
// come from the column templates (the source builds no such widget), and every
// templated column of every group carries its template.
func TestTemplatedCellsAreCatalogWidgets(t *testing.T) {
	p := laidOut(t)
	tr := tree(p, "tasklist-todo-tree")
	templated := map[string]bool{}
	for _, c := range tr.Columns() {
		if c.CellTemplate != nil {
			templated[c.Title] = true
		}
	}
	for name := range cellTemplates {
		if !templated[name] {
			t.Errorf("column %q has no CellTemplate on the bound tree", name)
		}
	}
	var chips, bars int
	walkEvery(tr, func(w core.Widget) {
		switch w.(type) {
		case *inputs.Chip:
			chips++
		case *inputs.ProgressBar:
			bars++
		}
	})
	if chips == 0 || bars == 0 {
		t.Errorf("templated cells drawn: %d chips, %d progress bars, want some of each", chips, bars)
	}
	// The source itself builds nothing but avatars.
	for _, row := range []inputs.Row{taskRow(sampleTasks[0]), taskRow(sampleTasks[1])} {
		for i, c := range row.Cells {
			if c == nil {
				continue
			}
			if _, ok := c.(*inputs.Avatar); !ok {
				t.Errorf("row cell %d is %T, want only avatars built in Go", i, c)
			}
		}
	}
}
