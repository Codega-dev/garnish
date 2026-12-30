// Package wikipage is a complete wiki client: the pages of an omni server's
// wiki plugin in an explorer and editor tabs (docpage over app/wikifs), with a
// bar for the draft being edited, checks as you type, page settings, links,
// images, history, signatures, publishing, and an address for every page. An
// application imports it as it is; garnish is one host among others.
//
// The host gives a Page its server, the signed-in person and, if it wants them,
// a co-editing relay, a chat panel, a renderer for the plugin's screen of signatures and
// a way to sign in again for signing (Options, Binding).
//
// # The plugin's pages
//
// Most screens beside the pages are the wiki plugin's: it serves them, and app/servedpage
// shows them. The server decides what is in such a page; wikipage gives it a place, what it
// is about, and the commands and slots below. A page that the server does not have, or that
// cannot be shown, says so in its place (servedpage.Open).
//
// In a dialog show "problems" and "page_history". Each
// has the parameters "draft", "" for the published pages, and, where it is about the page
// in front, "path" and "title". The parameters are also the row of the records without a
// list. A page in a dialog hears wiki.changed and wiki.draft.changed.
//
// The commands are
//
//	open          a page of the wiki: href, written from the root
//	open_version  the page in front as it was: version, date, summary
//	save_pdf      a PDF that the archive has of the page in front: name
//	restore       a version of the page in front into the draft shown, or a new one:
//	              version, date
//	close, message
//
// and the slots
//
//	comparison    what changed in the page in front from before to version, or lines
//	              where that does not show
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
