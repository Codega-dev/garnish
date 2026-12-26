// Package wikifake is omni's wiki plugin in memory, over HTTP, for tests and
// rendered examples of the wiki page: the plugin's handlers in its own JSON
// shapes (omni docs/kb/plugins/wiki/wiki.md), the short links images travel by, the
// Files store calls that older set-ups and a PDF need, and the wiki.changed event
// over a WebSocket. A caller has the grants of a wiki role and no others.
//
// It checks what the plugin checks as far as a client can tell: base versions,
// links between pages, titles, who may change what in a page's comments and
// suggestions (ApplyReview), that a draft with pending suggestions is not
// published, and that comments follow a move only from a page the save deletes.
//
// **invariant:** used by tests and the shot tool only.
package wikifake
