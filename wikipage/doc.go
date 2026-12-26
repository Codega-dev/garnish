// Package wikipage is a complete wiki client: the pages of an omni server's
// wiki plugin in an explorer and editor tabs (docpage over app/wikifs), with a
// bar for the draft being edited, checks as you type, page settings, links,
// images, history, signatures, publishing, and an address for every page. An
// application imports it as it is; garnish is one host among others.
//
// The host gives a Page its server, the signed-in person and, if it wants them,
// a co-editing relay, a chat panel, a renderer for the plugin's own screens and
// a way to sign in again for signing (Options, Binding).
//
// **invariant:** wikipage reaches no designer package; the closure test in
// conformance holds this.
// **invariant:** the published pages are never edited: editing is on only in a
// draft, for a person the server says may edit.
// **invariant:** the explorer, every read, every write and the co-editing
// channel name the same draft, and change together.
// **invariant:** text the person typed leaves an editor only after a save that
// succeeded, or after they chose to discard it.
// **invariant:** nothing signs by itself: a signature is sent only when the
// person pressed Sign with the pages listed before them, with a proof fetched
// for that one call and kept nowhere.
package wikipage
