package conformance

// goBuiltCellsBacklog is the shrink-only map of consumer files that still
// build widgets in Go behind a data binding (a row's Cells, or a
// widget-valued field fed a glimmer constructor), as file → count of those
// sites, snapshotted from a real run over the tracked tree.
//
// CheckGoBuiltCells blocks go-built cells in any file not listed here, and
// in a listed file whose count rose past its entry; at or under the entry
// it stays advisory. A file leaves the map by moving its cells into a
// CellTemplate. Never add an entry. A count that fell is logged by
// TestGoBuiltCellsBacklogShrinkOnly, not failed, so conversions running in
// parallel need not all edit this file; prune fallen entries in one pass.
//
// Keys are repo-relative with forward slashes (RepoRoot="../garnish" yields
// "cards/inspector.go").
//
// inspector-style stamped editor rows: programmatic by design, convert to
// CellTemplate when the designer reads it.
var goBuiltCellsBacklog = map[string]int{
	"cards/board_bind_panel.go":       1,
	"cards/buttongroup_bind_panel.go": 1,
	"cards/chart_bind_panel.go":       1,
	"cards/chat_tickets.go":           1,
	"cards/field_conditions.go":       3,
	"cards/inspector.go":              10,
	"cards/signal_connector.go":       1,
	"cards/table_card.go":             2,
	"cards/variants.go":               3,
	"cards/variants_conditions.go":    1,
	"cards/variants_descendants.go":   3,
	"cards/variants_rules.go":         2,
	"pages/configure_data.go":         1,
}
