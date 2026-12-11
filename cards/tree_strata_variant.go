package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// init registers the mci-owned Tree "Strata" variant: a flat multi-column
// table dressed like the strata matrix — borderless and frameless (titles on
// the page surface, no header rule, no outer frame), compact rows, every body
// cell ringed by a dashed rounded chip in the Error tone with breathing room
// between chips.
//
// Ownership: the strata matrix (operator × lens banding) is mci's domain
// concept — glimmer owns Tree, mci owns this look, garnish merely renders it.
// It is registered under Owner "mci" (a project-level extension of a foreign
// base in file-variant terms), so project switches (per-owner unregister)
// and the project variants file (per-owner persist) never touch it; only an
// mci unload (UnregisterOwner "mci") removes it. INTERIM LOCATION: this file
// still lives in garnish pending a checkout that can host mci plugin views —
// the physical move is to an mci-owned .glimmer.go variant block with no
// semantic change, since owner travels with the value.
//
// The FieldOverrides below are the UNIFORM chrome half only (frame,
// header, shape, rows). Cell chrome rides Descendants instead: the
// TreeCell virtual kind (border treatment, ink, gap) maps to the Tree
// itself, so cell looks are descendant style — addressable nowhere else
// since cells are paint, not widgets. The ChildRules are the band-wash
// palette: token fills a host reads by tag ("under"/"over"/"total") when
// it decides matches dynamically — control-driven floor/ceiling
// thresholds and glyph-baked cell text the text matcher can't parse keep
// the band DECISION in code (Tree.CellStyleFor), while the WASHES live
// here as retunable data. Glyphs (▼/▲/○) stay content in code. The
// designer never touches per-cell styling.
//
// Ships variants (this file): Strata.
func init() {
	catalog.RegisterOwnedVariant("mci", catalog.Variant{
		Base:    "Tree",
		Name:    "Strata",
		Summary: "Strata-matrix table: frameless flat titles, dashed rounded cell chips, compact rows.",
		FieldOverrides: []catalog.FieldOverride{
			{Field: "Variant", Value: inputs.TreeTable},
			{Field: "StickyHeader", Value: true},
			{Field: "FlatHeader", Value: true},
			{Field: "SuppressHeaderRule", Value: true},
			{Field: "Frameless", Value: true},
			{Field: "RowSeparator", Value: inputs.RowNone},
			{Field: "ColumnDividers", Value: false},
			{Field: "SuppressHeader", Value: false},
			{Field: "Shape", Value: render.Soft},
			{Field: "RowPadV", Value: 2},
		},
		InspectorFields: []string{"RowPadV", "RowSeparator", "StickyHeader", "FlatHeader", "SuppressHeaderRule", "Frameless", "ColumnDividers", "SuppressHeader", "Shape", "SelectionStyle", "Insertable"},
		Descendants: []catalog.DescendantRule{
			{Role: "cell", Base: "TreeCell", Overrides: []catalog.FieldOverride{
				{Field: "CellBorder", Value: inputs.CellBorderDashed},
				{Field: "CellBorderColor", Value: theme.TokenColor(theme.ColorError)},
				{Field: "CellGap", Value: 1},
			}},
		},
		ChildRules: []catalog.CondRule{
			{Tag: "under", Fill: theme.TokenColor(theme.ColorErrorContainer), Opacity: strataWashOpacity},
			{Tag: "over", Fill: theme.TokenColor(theme.ColorWarningContainer), Opacity: strataWashOpacity},
			{Tag: "total", Fill: theme.TokenColor(theme.ColorErrorContainer), Opacity: strataWashOpacity},
		},
	})
}

// strataWashOpacity is the band-wash strength over a cell chip: the container
// tone at well under half keeps populated cells pink without swallowing the
// count. Declared once so every palette entry agrees.
const strataWashOpacity = 0.65
