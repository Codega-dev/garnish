//go:build shots

package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// TreeStrataShot builds a small strata-matrix table through the mci-owned
// Tree "Strata" variant (flat multi-column, frameless flat titles, dashed
// rounded cell chips, compact rows) plus data rules and two minimal hooks:
// SetCondRules fills populated count cells with the variant palette's "under"
// wash (one NotEquals rule per data column — the declarative conditional
// formatting a host copies for its own matrices), a gutter guard keeps column
// 0 and empty cells unfilled, and a CellGlyphFor prefixes counts with ▼
// (○ on empty ones). The variant carries the uniform chrome and the wash
// palette; rules carry the fills; the hooks carry only what rules cannot —
// out-of-grid columns and glyph content.
func TreeStrataShot() core.Widget {
	tt := inputs.NewTree("Tree1")
	if err := catalog.ApplyVariant(tt, "Tree", "Strata"); err != nil {
		tt.SetVariant(inputs.TreeTable)
		tt.StickyHeader = true
		tt.FlatHeader = true
		tt.SuppressHeaderRule = true
		tt.Frameless = true
		tt.RowSeparator = inputs.RowNone
		tt.CellBorder = inputs.CellBorderDashed
	}
	tt.SetColumns([]inputs.TreeColumn{
		{Title: ""},
		{Title: "mcl/train"},
		{Title: "tmp/gocorpus"},
		{Title: "glimmer/docs"},
		{Title: "all domains", Align: inputs.ColumnAlignRight},
	})
	tt.SetStretch(1, 1)
	// Populated cells are any cells that aren't the empty mark. The wash
	// comes from the variant palette so a retune lands here without
	// touching code.
	if vr, ok := catalog.LookupVariant("Tree", "Strata"); ok {
		if wash, ok := inputs.ChildRuleStyle(vr.ChildRules, "under"); ok {
			tt.SetCondRules([]inputs.CondRule{
				{Column: 1, When: predicate.Node{Op: predicate.OpNe, Val: "—"}, Style: wash},
				{Column: 2, When: predicate.Node{Op: predicate.OpNe, Val: "—"}, Style: wash},
				{Column: 3, When: predicate.Node{Op: predicate.OpNe, Val: "—"}, Style: wash},
				{Column: 4, When: predicate.Node{Op: predicate.OpNe, Val: "—"}, Style: wash},
			})
		}
	}
	// Data columns carry counts ("—" when empty); column 0 mirrors the label
	// and sits outside the chip grid (NoBorder), like the reference's
	// unchipped operator gutter.
	tt.CellStyleFor = func(n *inputs.TreeNode, col int) inputs.TreeCellStyle {
		if col == 0 || col >= len(n.Texts) {
			return inputs.TreeCellStyle{NoBorder: true}
		}
		return inputs.TreeCellStyle{}
	}
	tt.CellGlyphFor = func(n *inputs.TreeNode, col int) string {
		if col == 0 || col >= len(n.Texts) {
			return ""
		}
		if n.Texts[col] == "" || n.Texts[col] == "—" {
			// U+25CB, in the same Geometric Shapes block as the ▼ below —
			// the UI face covers that block (U+2205 ∅ renders as tofu).
			return "○"
		}
		return "▼"
	}
	rows := []*inputs.TreeNode{
		{Label: "paraphrase", Texts: []string{"paraphrase", "—", "1", "—", "1"}},
		{Label: "default-qualifier", Texts: []string{"default-qualifier", "6", "1", "—", "7"}},
		{Label: "modality-must", Texts: []string{"modality-must", "1", "1", "—", "2"}},
		{Label: "near-miss", Texts: []string{"near-miss", "1", "—", "—", "1"}},
		{Label: "scope-always", Texts: []string{"scope-always", "—", "1", "—", "1"}},
		{Label: "scope-only", Texts: []string{"scope-only", "—", "1", "—", "1"}},
		{Label: "antonym-swap", Texts: []string{"antonym-swap", "1", "—", "1", "2"}},
		{Label: "all operators", Texts: []string{"all operators", "9", "5", "1", "15"}},
	}
	tt.SetRoot(&inputs.TreeNode{Label: "root", Expanded: true, Children: rows})
	// Near-white wrap: the variant is frameless, so the tree shows whatever
	// sits behind it — the white ground the reference matrix sits on.
	// SurfaceHighest is the ramp's near-white top rather than a hardcoded
	// #FFF, so dark themes still resolve sanely. Hosts frame a frameless
	// matrix the same way instead of painting a background into the grid.
	wrap := inputs.NewContainer("TreeStrataWrap")
	wrap.Fill = theme.TokenColor(theme.ColorSurfaceHighest)
	wrap.SetLayout(layout.NewVerticalLayout(0))
	wrap.SetStretch(1, 1)
	wrap.AddChild(tt)
	return wrap
}
