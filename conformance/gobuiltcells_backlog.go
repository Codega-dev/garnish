package conformance

// goBuiltCellHookBacklog is the exact per-file count of cell-builder
// findings (`.CellFor =`, `.CellFromType =`, `.SetCellFor(...)`) surfaced
// when go-built-cells widened to the hook shapes. It is the temporary
// baseline for sites that existed before the widening; the rule treats a
// file's hook findings within its entry as Advisory and everything in a
// file with no entry, or past its entry, as Blocking. The three Cells
// shapes are not backlogged: they stay Blocking. Never add or raise an
// entry: declare the column's cell as a CellTemplate in the glimmer file
// instead.
//
// TestGoBuiltCellHookBacklogExact fails on a finding in an unlisted file,
// on a count above its entry, on an entry whose file has no hook finding
// any more, and on an entry higher than the actual count.
//
// Keys are repo-relative with forward slashes (e.g. "pages/access_people.go"),
// matching the exemption key style.
var goBuiltCellHookBacklog = map[string]int{
	// People-of-a-group tree: cell builder for member rows.
	"pages/access_people.go": 1,
	// Access person detail: two trees' cell builders and an action factory.
	"pages/access_person.go": 3,
	// Access requests tree: one cell builder.
	"pages/access_requests.go": 1,
	// Role editor: two role trees' cell builders.
	"pages/access_role_editor.go": 2,
	// Access roles tree: one cell builder.
	"pages/access_roles.go": 1,
	// GPU queue tree: action-cell factory.
	"pages/gpu_queue.go": 1,
	// Tickets tree: designer action-cell factory.
	"pages/tickets.go": 1,
	// Plugin permissions card: permission rows' cell builder.
	"cards/plugin_permissions.go": 1,
	// Designer canvas preview cells built from the edited document.
	"widgets/canvas_hooks.go": 1,
}
