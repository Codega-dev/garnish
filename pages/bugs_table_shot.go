//go:build shots

package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// BugsTableShot builds the queue table with its authored configuration
// and static rows in place of the live query — the chrome the user actually
// sees (rounded frame, "Add filter" / "Add row" band, header strip, dropdown
// cells, delete affordance) without needing a server.
//
// Every setter below is copied from Bugs.Build(); keep it in step with that
// method, since the whole point of the shot is that the frame it renders is
// the frame the page renders.
func BugsTableShot() core.Widget {
	tt := inputs.NewTree("Tree1")
	catalog.ApplyVariant(tt, "Tree", "Tree")
	tt.SetColumns([]inputs.TreeColumn{
		{Title: "Name", Resizable: true, Sortable: true, Editor: inputs.CellEditor{Kind: inputs.EditText}},
		{Title: "Type", Sortable: true},
		{Title: "Assignee", Sortable: true, CellType: "Dropdown"},
		{Title: "Owner", Sortable: true, CellType: "Dropdown"},
		{Title: "State", Sortable: true, CellType: "Dropdown"},
	})
	tt.SuppressHierarchy = true
	tt.HideRoot = true
	tt.OverflowY = inputs.OverflowAuto
	tt.Deletable = true
	tt.Insertable = false
	tt.MinimalChrome = true
	tt.ShowSort = true
	tt.ShowColumnAlign = true
	tt.ShowColumnType = true
	tt.ShowFilter = true
	tt.SetStretch(1, 1)

	rows := []*inputs.TreeNode{
		{Label: "glimmer gap: Draws an elevation shadow, a background/border frame, and clipped…",
			Texts: []string{"", "bugs", "", "MCI Plugin", "Applied"}},
		{Label: "glimmer gap: Draws an elevated, outlined frame (shadow + Surface fill +…",
			Texts: []string{"", "bugs", "", "MCI Plugin", "Applied"}},
		{Label: "conformance: raw-color at pages/wiki.glimmer.go:40",
			Texts: []string{"", "bugs", "", "MCI Plugin", "Applied"}},
	}
	tt.SetRoot(&inputs.TreeNode{Label: "root", Expanded: true, Children: rows})
	return tt
}

// BugsTableEmptyShot is the same table with a single placeholder row and the
// hierarchy left on — the narrow, freshly-added state a table shows on the
// designer canvas before it is bound to data.
func BugsTableEmptyShot() core.Widget {
	tt := inputs.NewTree("Tree1")
	catalog.ApplyVariant(tt, "Tree", "Tree")
	tt.SetColumns([]inputs.TreeColumn{
		{Title: "Name", Resizable: true, Sortable: true, Editor: inputs.CellEditor{Kind: inputs.EditText}},
		{Title: "Assignee", Sortable: true, CellType: "Dropdown"},
		{Title: "Owner", Sortable: true, CellType: "Dropdown"},
	})
	tt.HideRoot = true
	tt.OverflowY = inputs.OverflowAuto
	tt.Deletable = true
	tt.Insertable = true
	tt.MinimalChrome = true
	tt.ShowFilter = true
	tt.SetStretch(1, 1)
	tt.SetRoot(&inputs.TreeNode{Label: "root", Expanded: true, Children: []*inputs.TreeNode{
		{Label: "Items"},
	}})
	return tt
}
