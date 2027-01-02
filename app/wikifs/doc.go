// Package wikifs is a glimmer files.FS over omni's wiki plugin, so a file
// explorer and a tabbed editor can browse and save wiki pages. It is
// transport: it paints nothing and knows no widget.
//
// Paths are FS paths ("/guides/setup.md", "/talks/tour.ss" for a deck of slides).
// A ref is a draft id and "" is the published trunk, for reads; writes always land in the current draft
// (WikiFS.SetDraft), so a host that shows a draft points its explorer and its
// reads at that same ref. A page is written only against the version the host
// read under the draft's ref: read a page with that ref before saving it.
//
// The listing is the plugin's: its order, its titles as labels. Hidden pages are
// dimmed in a draft and left out of the published listing. A folder's own page
// (_index.md) labels the folder and is opened through WikiFS.FolderPage.
//
// A host that shows one draft at a time binds its explorer and its editors to
// WikiFS.At of that draft: a files.FS whose listing, reads and writes all name
// the same draft, so they cannot drift apart.
//
// Change notices: the plugin publishes wiki.changed when what it answers has
// changed, for the published pages and for each draft. A host that can
// subscribe (ChangeSubscription) passes each event to WikiFS.ServerChanged. The
// event has no replay, so it calls WikiFS.Refresh after each reconnect.
//
// An older plugin answers a tree without root, page and shadowed_page; the
// folder pages it does not name are then asked for one by one.
//
// **invariant:** wikifs imports glimmer's core and files, the server client,
// and the standard library only; never pages, cards, widgets or the designer.
// **invariant:** nothing is written without a current draft, so trunk is never
// written and no draft is forked implicitly.
// **invariant:** a page's bytes go to and come from the plugin unchanged; bytes
// JSON cannot carry (invalid UTF-8) are refused.
package wikifs
