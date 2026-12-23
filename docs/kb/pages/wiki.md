# garnish / pages / wiki

The Wiki page is a sidebar tree of wiki pages beside a read-only markdown
viewer. Selecting a node loads that page; following a link in the page is
resolved by its kind.

<!-- Repo-side source for the server page garnish/pages/wiki.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Ask the wiki

The **Ask the wiki** button sits at the top of the sidebar and toggles a
Persistent right-hand sheet holding a `ChatTabsPanel` with the `Wiki` chat
profile — answers grounded in the wiki's pages, with sources. The panel
starts only when the sheet is first opened, so simply opening the Wiki page
starts no chat traffic. Its tabs persist under the scope `wiki`: each
conversation stays open there across visits and can be renamed, archived or
reopened from the history menu. A search hit's sources and the assistant's
page links open the page in the Wiki (see below). The sheet is declared in
`wiki.glimmer.go` (`wiki-ask`, `wiki-chat-sheet`, `wiki-chat`);
`openWikiChat` in `wiki_chat.go` toggles it and starts the chat once.

## Links in a page

- **External** (`http(s)://`, `mailto:`) opens in the system browser.
- **Internal** (a slug or relative path, `wiki://…`) opens that wiki page and
  selects its sidebar node. Links use the riki clean URL form: `/dir/page/` for a
  page `page.md` inside `dir`, `/dir/` for the folder page `_index.md` inside
  `dir`, `/` for the root `_index.md`, and `/dir/page/#slug` for a heading. Older relative and `.md`
  forms still open.
- **Anchors** (`#heading`) scroll the viewer to the heading. An internal href
  carrying a fragment (`page#section`, `page.md#section`) opens that page and
  lands on the heading the fragment names — matched by the slug the editor
  gives the heading (lowercased, spaces as hyphens); one that names no heading
  leaves the page open at the top. A link to a section of the page already
  showing scrolls straight to it.
- **App URLs** (`#/…`) open a place in garnish. The editor hands them to the
  router garnish installs at startup (`nav.SetDefault` in `newMainPage`);
  the Wiki page's own handler ignores them, so they are never read as a wiki
  page or a browser link. The file browser's editor tabs do the same.

### Linking to a ticket

- `#/tickets/<ticket id>` in a page opens that ticket: the rail page holding
  the Tickets page comes forward with the ticket open in its detail column.
- `#/tickets/<ticket id>/comments/<comment id>` opens the ticket and targets
  that comment in its thread. This is also the button URL a mention
  notification carries.

Any other shape under `#/tickets` opens nothing. The route is
`MainPage.ticketsRoute`; it opens through `MainPage.openInTickets`, the same
path the chat drawers and the Board use.

### Links in a chat answer

- `#/wiki/<slug>` opens that page in the Wiki, and `#/wiki/<slug>#<heading>`
  opens it at that heading; `#/wiki/` opens the home page. The route is
  `MainPage.wikiRoute`, and it raises the rail page holding the Wiki.
- A chat answer's page links (a slug or app-relative path such as
  `/setup/install#steps`) open there: the chat link handler converts them to
  that app URL, so a search hit's sources entry opens the page in the Wiki.
  External links still open in the browser.

## Making links

The viewer's editor is a markdown editor, so links are authored the usual
way. Ctrl+K (or the link command) opens the link dialog; typing `[text](`
in the body triggers page suggestions from the wiki's in-memory page tree,
and accepting one inserts the riki clean-URL form (`/dir/page/`). A target
that names no page shows a `No page at …` notice beside the target field.
Heading suggestions (`#…`) come in a later Epic.

## Editing

The viewer is a markdown editor. Edits mark the page dirty and enable the
Save button in the toolbar above the viewer. Save persists the current page's
body (and reports `Saved <slug>.` or `Saved <slug> to draft <id>.`); on a
connection failure the page stays dirty so no edit is dropped.

## Saving into drafts

The first save forks a draft off the default branch; its id comes back from
the server and later saves name it, so edits accumulate in one draft instead
of forking one per save. The drafts dialog publishes or discards that draft.

## Drafts

The Drafts button opens a dialog listing drafts for this page. Selecting one
loads its body into the viewer; Publish merges it back, Discard drops it and
clears the working draft.

## History

The History button opens a dialog listing prior commits for the page. Selecting
a commit loads its body into the viewer for inspection.

## PDF export

The shared toolbar also carries the PDF export action, which renders the
current page through the printing pipeline and saves a `.pdf` (filename from
`wikiPDFFilename`).

## Data sources

The page reads the wiki plugin (`wiki.tree`, `wiki.page`, `wiki.save`) over
the gql client, and image assets through the omni Files store (`omnifs.FilesFS`).

## States

- Loading: tree and page loads are async; the viewer shows the last body until
  the response arrives, and an empty tree or load error surfaces in the viewer.
- Empty: a tree with no pages leaves the viewer empty until a page is selected.
- Error: a failed `wiki.tree` or `wiki.page` call renders `# Wiki unavailable`
  or `# Couldn't load page` in the viewer.
