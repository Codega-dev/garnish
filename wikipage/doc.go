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
// In a dialog show "problems", "page_history", "guides", "draft_publish" (parameter
// "name"), "print_choice" ("title", and what wiki.pdf.outline takes), "sync_questions" (the
// "head", "trunk" and "choices" of a conflict, see wiki.draft.sync), "draft_changes",
// "rename_draft" ("name") and "assign_draft" ("title", and "assigned", an address). Each
// has the parameters "draft", "" for the published pages, and, where it is about the page
// in front, "path" and "title". The parameters are also the row of the records without a
// list. A page in a dialog hears wiki.changed and wiki.draft.changed.
//
// In the place of the pages show:
//
//   - "draft_list", below the heading of the drafts and the choice of a repository. Its
//     "draft" is the one that an address asks for, and it hears wiki.changed and
//     wiki.draft.changed after any change to the drafts or to what is published.
//   - "languages", below a heading where the person chooses the "draft" that it is about.
//     It is read again after such a change.
//   - "search", with the parameter "lang", and the search that an address asks for as the
//     host's row, with the columns that "searched" gets. Its first text field gets the
//     caret.
//
// The commands are
//
//	open          a page of the wiki: href, written from the root
//	open_version  the page in front as it was: version, date, summary
//	save_pdf      a PDF that the archive has of the page in front: name
//	restore       a version of the page in front into the draft shown, or a new one:
//	              version, date
//	open_draft    a draft, at a page it changes: draft
//	open_page     a page of a draft: draft, path, and at, "suggestion" for its first one
//	publish, discard, rename, assign, copy_link, signatures
//	              what the page has for a draft: draft
//	send          publish a draft: draft, the head that the person saw, minor, unlogged,
//	              and later with at for a set time
//	translate     starts a translation, as wiki.translate takes it: draft, pages, folder,
//	              changed, languages, only
//	delete_file   a file of the draft shown, whose tab closes: draft, path, title
//	print         the PDF that "print_choice" is about: exclude, the parts to leave out
//	undo_change   takes back what a draft changes in a file, after asking: draft, path,
//	              status, title
//	bring_in      the published changes into a draft, as chosen where both changed the
//	              same: draft, head, trunk, choices, as wiki.draft.sync takes them
//	new_draft
//	searched      a search that the person made in "search", for the address and for next
//	              time: query, smart, word and title, and in, the guides to look in
//	answers       in "search", the plugin's page that answers a list of questions
//	close, message
//
// and the slots
//
//	comparison    what changed in the page in front from before to version, or lines
//	              where that does not show
//	repositories  the choice of the repository to search; the search is told with
//	              repositories in its row that there are several
//	changed_file  what a draft changes in a file: draft, path, status, version, before
//	discussion    the comments on a draft: draft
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
