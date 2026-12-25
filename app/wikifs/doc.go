// Package wikifs is a glimmer files.FS over omni's wiki plugin, so a file
// explorer and a tabbed editor can browse and save wiki pages. It is
// transport: it paints nothing and knows no widget.
//
// Paths are FS paths ("/guides/setup.md"). A ref is a draft id and "" is the
// published trunk, for reads; writes always land in the current draft
// (WikiFS.SetDraft), so a host that shows a draft points its explorer and its
// reads at that same ref. A page is written only against the version the host
// read under the draft's ref: read a page with that ref before saving it.
//
// The listing is the plugin's: its order, its titles as labels, hidden pages
// dimmed. A folder's own page (_index.md) labels the folder and is opened
// through WikiFS.FolderPage.
//
// Change notices: the git plugin publishes git.changed when trunk moves (a
// publish or a pull), never for a draft save. A host that can subscribe
// (ChangeSubscription) calls WikiFS.ServerChanged on each event and on each
// reconnect; any host may call WikiFS.Refresh.
//
// **invariant:** wikifs imports glimmer's core and files, the server client's
// rate-limit helper, and the standard library only; never pages, cards,
// widgets or the designer.
// **invariant:** nothing is written without a current draft, so trunk is never
// written and no draft is forked implicitly.
// **invariant:** a page's bytes go to and come from the plugin unchanged; bytes
// JSON cannot carry (invalid UTF-8) are refused.
package wikifs
