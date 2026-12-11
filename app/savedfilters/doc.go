// Package savedfilters backs a glimmer Tree's saved-filter picker with
// omni's SavedTreeFilters and SavedTreeFilterDefaults tables, and a glimmer
// Kanban's lane arrangement with omni's SavedBoardLayouts table, so a
// person's named filters and board layouts follow them across machines.
// Each store is scoped to one table on one page (scopeKey, e.g.
// "pages.Tickets/Tree1" for a page table, "pages.Board/Board1" for a
// board, "omniblocks/<table>" for a table block).
//
// The store reflects what omni decides and enforces nothing: visibility,
// who may change a filter, and the viewer's default pointer all come
// from the server. A filter is private to its author (no audience) or
// shared with a group (Audience is the group's id). The listing reports
// each filter's audience label, author ("" for the viewer's own,
// "someone else" when the name cannot be read) and read-only verdict,
// plus the audiences the viewer may share into. The viewer's default is
// their own pointer row and may name another author's shared filter; a
// pointer to a filter that is gone or hidden marks nothing.
//
// The wire spelling of "no group" is the nil UUID: the GraphQL library
// the server runs cannot carry an explicit null, so a private filter is
// created with, and unshared with, 00000000-0000-0000-0000-000000000000,
// stored as SQL NULL.
//
// **invariant:** ForTree returns nil without a token or server URL, so
// the Tree shows no picker instead of a broken one.
// **invariant:** the viewer's identity comes only from viewer — the
// package lists no users to guess who is signed in.
// **invariant:** every request runs off the UI thread with the viewer's
// token; auth failures report through authstate.Fail. The author-name
// lookup is best effort: a permission refusal on it still lists, with
// "someone else".
// **invariant:** a row whose query text no longer decodes is skipped with
// one log line naming it — the list never fails because of one bad row.
// **invariant:** omni's refusals reach the picker as omni wrote them,
// without a Go prefix chain; a null viewer is the store's own
// signed-in-person error.
// **invariant:** Changes publishes after every successful write, and
// never after a failed one.
//
// How a person becomes a curator (write on the sharedfilters
// pseudo-resource) lives in omni's guide,
// docs/kb/saved-tree-filters.md: the store only reflects the canCurate
// verdict omni reports.
package savedfilters
