package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// countTooltipsWithID walks the whole page tree and counts the widgets that
// are *inputs.ToolTip with the given id, honouring AllChildrenOwner the way
// core.FindByID does.
func countTooltipsWithID(root core.Widget, id string) int {
	count := 0
	var visit func(core.Widget)
	visit = func(w core.Widget) {
		if w == nil {
			return
		}
		if tip, ok := w.(*inputs.ToolTip); ok && tip.ID() == id {
			count++
		}
		var children []core.Widget
		if owner, ok := w.(core.AllChildrenOwner); ok {
			children = owner.AllChildren()
		} else {
			children = w.Children()
		}
		for _, c := range children {
			visit(c)
		}
	}
	visit(root)
	return count
}

// TestWorkflowRefreshTooltipIsDeclared pins the single-source contract for
// the Refresh button's hover text: the .glimmer.go Build declares it with
// SetTooltip, so exactly one ToolTip exists — the Button's own child, text
// Refresh — and no Go code attaches a second one to the toolbar.
func TestWorkflowRefreshTooltipIsDeclared(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	w := NewWorkflow()

	refresh, _ := core.FindByID(w, "workflow-refresh").(*inputs.Button)
	if refresh == nil {
		t.Fatal("workflow-refresh missing")
	}
	if refresh.Tooltip != "Refresh" {
		t.Errorf("refresh Tooltip = %q, want Refresh", refresh.Tooltip)
	}

	if n := countTooltipsWithID(w, "workflow-refresh_tooltip"); n != 1 {
		t.Fatalf("workflow-refresh_tooltip count = %d, want exactly 1 (the Button-hosted one)", n)
	}
	tip, _ := core.FindByID(w, "workflow-refresh_tooltip").(*inputs.ToolTip)
	if tip == nil {
		t.Fatal("workflow-refresh_tooltip missing")
	}
	if tip.Text != "Refresh" {
		t.Errorf("refresh tooltip text = %q, want Refresh", tip.Text)
	}
	if p := tip.Parent(); p == nil || p.ID() != "workflow-refresh" {
		t.Errorf("refresh tooltip parent = %v, want the workflow-refresh button hosting it", p)
	}

	bar, _ := core.FindByID(w, "workflow-toolbar").(*core.BaseWidget)
	if bar == nil {
		t.Fatal("workflow-toolbar missing")
	}
	for _, c := range bar.Children() {
		if _, ok := c.(*inputs.ToolTip); ok {
			t.Error("workflow-toolbar must not carry a tooltip child; the declared tooltip belongs to the button")
		}
	}
}
