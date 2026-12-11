// Package views is the view half of garnish's view/controller split: the
// data a plugin serves so the client can render one of its glimmer files
// without compiling plugin code.
//
// A Doc carries what a .glimmer.go file carries, minus the Go: a layout
// tree (the same models.NodeJSON goread parses out of Build), list datasets
// (table + columns, the data half of a models.Dataset), record scopes
// (table + field bindings, the data half of a models.RecordBinding, with
// optional registry value functions), series (chart + goal line, the data
// half of a chart binding), funnels (one bar per workflow stage, the data
// half of a ticketFunnel binding), and wires (sender signal to controller
// command, the data half of a Wire() connection). Ops stay table-named
// (ops.TableQuery-shaped) so the doc is plain data over the wire; the
// client rehydrates table names into queries.
//
// Behavior arrives only as command ids, resolved through a Scope the
// host mounts: the view's own commands bound at the view's root and,
// for plugin views, a fallback forwarding dotted ids to plugin handlers.
// Unknown commands are no-ops, unknown widget types degrade to notes,
// unknown tables fail closed at fetch — a doc can never execute.
//
// **invariant:** a Doc is JSON-safe — strings, maps, and slices only, no
// funcs, no interface values — so it can cross reverse-RPC as bytes.
// **invariant:** PrefixIDs is pure — it returns a rewritten copy and never
// mutates its input, so one served doc mounts in many trees.
package views

// StateDoc pairs one workflow-state name with the view doc that renders
// rows in that state. The host mounts the variant matching the row's state
// name and falls back to the kind's default doc for states with no entry —
// an unknown future state renders without actions rather than failing.
// State is the stored workflow state name ("proposed"), matched
// case-insensitively after trimming; "" is never a valid variant state
// (the default doc covers it).
type StateDoc struct {
	State string `json:"state"`
	Doc   Doc    `json:"doc"`
}
