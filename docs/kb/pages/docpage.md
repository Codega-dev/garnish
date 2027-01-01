# garnish / pages / docpage

`docpage` is the document page: a file explorer beside editor tabs, a comment
margin on prose tabs, and live co-editing. garnish's [Files page](files.md)
mounts it, and another application can import it without the designer.

<!-- Repo-side source for the server page garnish/pages/docpage.md.
     Edit HERE and push with kbupload. -->

## Using it

```go
p := docpage.New()
p.Options = docpage.Options{ /* hooks, all optional */ }
p.UseFS(fs, "/")          // any files.FS
p.UseCollab(relay, exec)  // optional: live co-editing
p.Wire(notifyFn)
```

The page opens `.md`, `.docx` and `.rtxt` files in their own editors, `.ss` files as
[slides](#slides), and every other text file as plain text. It hides binary files. `Rebind` points a wired
page at another backend; close the tabs first (`CloseAllEditors`), because an
open tab saves through whatever backend the page has when it saves.

## Hooks

Set `Page.Options` before `Wire`. Every field is optional.

| Field | What it does | Default |
|---|---|---|
| `ExtraRoots` | adds explorer roots after the backend's own | none |
| `Openers` | builds the tab for a file extension | the page's own editors |
| `CollabChannel` | names the relay channel for a path; the version of the edits and messages goes behind it (`collab.ChannelName`) | `doc.` and the path |
| `OnReviewStatus` | hears that comments or suggestions wait, are stored, or could not be | nothing |
| `ConfigureMarkdown` | changes each markdown editor before its text is parsed: flavor, validators, image store, front-matter panel, and the editor's look; with the `EditorPage` variant the document fills its pane, without mat and frame, and the front matter is a flat strip across it | the page's settings, panel hidden |
| `OnLink` | opens a link clicked in the text of a markdown document; a deck has its own, in `ConfigureDeck` | links do nothing |
| `ConfigureDeck` | sets up each deck of slides before its text is read: links, the voice that reads it, the editor of the text (validators), and the stage (settings of the host's, choosing pictures) | the page's settings |
| `OnNewSlides` | starts a new deck; the explorer then has a button for it while the page may be edited | no button |
| `OnActivePath` | hears which path is in front, `""` for none | nothing |
| `BeforeSave` | may change the text of a document just before it is saved | nothing |
| `OnDirty` | hears that a document's text starts or stops differing from what is saved | nothing |
| `OnOpenError` | takes a file that could not be opened; true means the host shows it | the page's alert |
| `OnExplorerError` | takes a folder that could not be listed, or a file that could not be made, moved or deleted; true means the host shows it | the page's alert |
| `Author` | the signed-in person's id, who signs comments and co-edits | the operating system's user |
| `AuthorName` | the name shown for an author's id | the id |
| `Mentions` | offers the people for an "@" in a comment; who is picked is in the text as `[@Name](user:<id>)` | an "@" is text |
| `ConfigureExplorer` | changes the explorer's editing hooks each time it is bound | the backend's own |
| `RowFile` | says which file a row of the explorer opens | the row's own path |
| `TabTitle` | names a tab | the file's name |
| `Labels` | the words above the explorer, on its root and where no tab is open | Files, the root path, a hint |

And on the page itself:

- `OpenPath` opens a path from outside, for example from a deep link. Before
  `Wire` it waits.
- `Header` is a hidden container above the tabs for the host's own widgets.
- `SetTabs(false)` shows one document at a time, without tabs: what opens takes the
  place of what shows. A document with unsaved text stays, and then both have tabs.
- `ScrollBack` puts a document that opens back to where it was left (`ScrollOffset`),
  once it is laid out.
- `ToggleComments` shows the comments of the document in front or puts them away;
  `CommentsShown` and `HasComments` say how it stands. See [Comment margin](#comment-margin).
- `SetEditable` turns editing off and on for the whole page while it runs. Off
  writes nothing and keeps unsaved edits in their tabs.
- `UnsavedTexts` returns the text of every tab that is not saved, with the text it began
  from. `BringBack` puts one into its document again, in another page or on another day,
  still not saved. Where the document has changed at that place, both show as a suggestion.
- `SaveAll` sends one batch when the backend is a `files.Batcher`: either every
  tab is saved or none is, and each tab reports its own error. With any other
  backend each tab saves by itself, and one failure does not stop the others.
  `WhenSaved` tells when every save that is on its way has its answer.
- A save marks saved what it sent. An edit typed while the request is out stays
  unsaved, and closing the tab asks about it.
- A save leaves the end of the file as it was. A markdown editor's text never
  has the file's final newline, so the page remembers how each open file ended
  and puts that back; a page that had no text yet ends in one newline. The rule
  is in `app/filetext`, and nothing else converts between a file and its text. A
  host that compares the two asks `HoldsFile`, and one that reads a file by
  itself says so with `FileRead` or `MarkSavedAs`.
- `SavePath`, `ClosePath` and `Reload` act on one open file. `Reload` reads it
  again and leaves a tab with unsaved edits alone.
- `CacheImage` gives an open document the bytes of an image the host has just
  stored; `ImageMissing` tells which of its images the backend does not have.
- `FocusedEditor` and `SaveAll` are what a host binds its Save commands to. A
  host that binds Undo checks `Editable` first: the editor's own `Undo` does
  not.

### The channel and the document it names

A session has three things that must name the same document: the channel, the
backend's path, and the saved bytes. When a peer announces a save, the others
read the file back through the page's backend and compare its hash with the
announced one, and they refuse the save when it differs. Every hash is of the
file's bytes, final newline and all, and never of the editor's text
(`collab.Config.SavedBytes`). So a host that puts a
draft id in the channel must give the page a backend that reads that draft. A
backend whose writes are based on a version also implements `SavedPeeker`: the
check then reads the file without making its version the base of the next write,
and the backend hears when the session has proven that the editor holds it. A
backend that changes the bytes as it writes them makes every such check fail.

The name on the wire ends with the version of the protocol,
`doc.wiki.d1/about.md#e4.1` (`collab.ChannelName`): glimmer's merge engine, then the
messages. People whose builds differ there do not co-edit, and see each other's work when
it is saved. A grant names what a channel starts with (`doc.wiki.*`), so it holds for
every version.

### What co-editors can count on

- **Everybody ends up with the same text**, whatever arrives late, twice or not at all
  at first, and also when somebody saves while others type.
- **A save changes nothing for undo.** Steps made before it can be taken back after
  it, and each person takes back their own. A step that would take away what somebody
  else wrote since is skipped, and the page says so.
- **Whoever comes later** takes over the document of those who are there. What they
  had typed by then is merged in; where both changed one place, the other text is shown
  as a suggestion.
- **One person in two windows** co-edits with themselves (`CoEditors` counts windows),
  and is one person in comments, suggestions and `collab.Session.Peers`.
- **invariant:** a tab counts as saved only when it holds all of what was saved: the file
  has the announced hash, and every edit the save covers has arrived.

Not everything can be had: `app/collab`'s tests count what goes wrong. When two people who
do not hear each other both merge the same newer file, a word can stand there twice. What
somebody types into a paragraph while somebody else merges another version of that
paragraph can go with it.

### When co-editing is not allowed

A server may refuse a person the channel. omni has no message for accepting a
subscription, only an `error` for refusing one, so a session counts as live once a
ping sent behind the subscribe is answered and no error has come shortly after
(`gqlws.WatchChannel`). A refusal, to listen or to publish, is final for that session:
it asks and publishes no more, and the document is edited as by one person. The page
says once, as a passing message, that others' edits appear when they save. A dropped
connection is not a refusal: it is made again, and edits made meanwhile go out then.

### Markdown source

The button **Markdown source** beside a markdown document's toolbar shows it as its text,
to be changed there. The document stays what it was: open, shared with co-editors, and with
its suggestions and comments. What is typed goes into it a moment after the last key, as a
change to the text it had, so what others write meanwhile stays, and saving and undo are as
ever. While the person is suggesting, the text can only be read.

### Slides

A `.ss` file is a deck of slides in the SlideScript format (glimmer's `slidescript` and
`slides`). Its tab shows the slides one under the other, and **Present** shows them full
screen, from the slide the reader is at. In a browser that can speak, a presentation can
be read aloud.

- While the page may be edited there is a stage instead: slides are added, moved and
  deleted, callouts, zoom regions and spotlights dragged, and the words of a slide typed
  under it (glimmer's `slides/slideedit`).
- The document is the deck's text all the same. **Source** shows it beside the stage in an
  ordinary editor (`editors/slidetext`). What is done on the stage changes its own part of
  the text, as one step to undo; saving, undo, find and co-editing work as in any document.
  The stage follows a moment after the last key, and shows the slide the caret is in.
- On a narrow page Source shows the text in the place of the stage.
- Pictures are loaded relative to the deck's file, as a markdown page's are. A link on a
  slide goes where a page's goes; `#slide-2` is the second slide, there and in `ScrollTo`.
- What is wrong with the deck is marked in its text.

### Comments and suggestions

Suggestions are marks on the text, so co-editors see them as they are made.
Comments are not part of the text. Neither is in the markdown file: on a backend
that keeps no reviews both are gone when the tab closes, and suggesting is not
offered. A `.docx` file carries its own comments.

A backend that keeps them implements `ReviewStore`. The page then:

- **Stores a change soon after it is made**, without a save of the text. The tab's
  unsaved mark is about the text alone; `HasUnsavedChanges` and `ReviewStatus` count
  what is not stored yet, also of a tab that was closed.
- **Sends what changed**, not all it holds: new and changed items, and in `Removed`
  the ids that are gone. An item left out of a change is kept by the store.
- **Keeps a suggestion and its text together.** While the text has unsaved edits, a
  change to suggestions waits and goes out with the text in one `WriteReviewed`, so
  accepting one cannot be half saved. Comments never wait.
- **Takes every answer in by doing its own unsent changes again on it**, so what
  others did in the meantime stays and nothing here is lost. The caret, unsaved
  text, undo and an open reply box stay too.
- **Tries again** after a failure, later each time, and says so until it is stored.
  A refused change is read again and tried once more; then what the person wrote is
  kept, the rest is undone, and the page says that.

`RefreshReview` reads a document's review again, for a host that hears it changed.
`SetCommenting` lets a person comment on text they may not edit. `FlushReviews` and
`DropReviews` are for a host that is about to leave, and `UnsentComments` names the documents
beside which a comment is still being written.

Somebody who opens a document that others are writing in is given it by one of them
(`app/collab`): runs that a suggestion has cut have node ids no file gives, and edits go
by those. Suggestions only the newcomer has come along.

## No designer packages

`docpage` reaches neither the document model nor the widget catalog.
`TestLeanPackagesReachNoDesignerPackage` (`conformance/lean_closure_test.go`)
lists its whole dependency closure, natively and for the browser, and names the
import chain when a designer package gets in. Add a package to `leanPackages`
there when another application starts to import it. The check itself is package
`conformance/lean`, so that such an application can run it on its own program.

These splits keep that true. Do not undo them:

- `app/server/gqlws` holds the subscription pump (websocket, reconnect,
  liveness), apart from `app/server/gqlsource`, whose data sources bring in
  `app/models` and `app/catalog`. `app/collab/gqlrelay`, the relay over omni's
  pub/sub, is on that pump, so a host can use it without them.
- `app/discussion/ticketsource` holds the ticket thread's source, apart from
  `app/discussion`, for the same reason.
- The Go editor, the GlimmerDoc editor with its live widgets, and the table
  fences are garnish's. They reach the page through `Options.Openers` and
  `editors.RegisterFenceEmbed`.

A remote backend that also implements `docpage.ImageFetcher` serves a
document's relative images, also those that come into the text later from a co-editor. For any other backend the page reads them from the
local disk.

## The explorer's header

The row above the files has the title and, while the page is editable and the explorer has
its `OnNewFile` and `OnNewFolder` hooks, a button for each. The explorer's own strip for them is
off (`FileExplorer.HideToolbar`). A hook that `ConfigureExplorer` takes away takes its
button along.

`ExplorerHeader` is an empty, hidden container between the title "Pages" and the list, for
what the host chooses the list by. wikipage puts its
[repository picker](wikipage.md#several-repositories) there.

## Narrow windows

Below `core.BreakpointSm` (600 units, a phone) there is no room side by side, so the
page shows the document, the file list or the comments at the full width
(`Page.Show(Part)`). The list has a button that closes it, and opening a document shows
it. The host offers the way there, in its bar: `Narrow()` says when, and
`HasComments()` whether there are any or could be. [wikipage](wikipage.md) does so.

## Comment margin

The margin is a glimmer `inputs.Discussion` (widget: glimmer
`../glimmer/docs/kb/widgets/display/discussion/index.md`) over the editor's own
`editors.CommentStore`, mounted by `Page.bindComments`. It
replaced `cards.CommentPanel`.

It takes no room until it is wanted. It opens with a document's first comment or
suggestion, whoever makes it, and with the Comments button at the right end of the
toolbar; the button also puts it away, and then it stays away in that tab. Where there is
no toolbar, for somebody who may comment and not edit, the host offers `ToggleComments`
while `HasComments`.

- **Rows** come from `app/discussion.EditorSource`: each pending suggestion is a
  `Proposal` with Accept and Reject, in document order, and after them each thread is
  a root comment (its anchor from `CommentStore.Resolve`: attached, orphaned, or
  document-level; resolved when the thread is not `Open`) with its replies as
  children. An orphan shows its quote, says that its text has changed, and has no
  Jump; it can still be answered, closed and removed. A suggestion whose text is gone
  can only be rejected. With both kinds present a filter leaves the suggestions out.
- **Modes.** Selection opens a thread on the editor's selection
  (`AnchorForRange`); Document opens one on the whole document
  (`AnchorForDoc`).
- **Roles** (`EditorSource.SetRole`). A reader sees; somebody who may comment also
  writes, and changes, closes and removes their own; an editor closes and removes
  everybody's and settles suggestions. Text that could not be taken goes back to the
  box it was typed in.
- **Jump** moves the caret to the row's text. Open attached threads are tinted
  (`SetMarkHighlights`). Editing beside a thread's text finds it again
  (`ReattachComments`); editing the text itself orphans it.

- **Persistence** is the backend's (see
  [Comments and suggestions](#comments-and-suggestions)), with DOCX tabs seeded
  from the flavor. A live collab session re-signs the source with the vouched peer id
  (`EditorSource.SetAuthor`).

## Suggesting

On a backend that keeps reviews, an editor's toolbar starts with the mode button:
Editing or Suggesting. While Suggesting is on, a note under the toolbar says what it
does and what cannot be suggested and changes at once: headings, lists, quotes,
tables, code, images and line breaks. While there are suggestions, a bar goes to the
previous and the next, accepts or rejects the one at the caret, and accepts or
rejects all after asking. Each of these is one undo step.

## Editor toolbar font picker

When a flavor reports `SupportsFonts` and a font environment is available,
`Page.bindToolbar` adds a `FontPicker` as the first toolbar command. It reads
the design families from a `fontstore.Source` and, when the browser offers
`queryLocalFonts`, merges the computer's installed fonts through
`app/localfonts/picker.go`'s combined source: design fonts first, then installed
families alphabetically without case-insensitive duplicates, with typing
filtering both. Picking an installed family loads its local upright (closest to
regular) and italic bytes, registers the face, and writes the family to the
editor run like any other pick; it is never sent to a server, logged or stored.

- **Permission.** At start only the permission state is read, never a prompt.
  When the feature exists and permission is prompt, the picker shows the
  footer action "Use fonts from this computer"; activating it asks the browser
  for permission. If granted, installed families appear without a reload. The
  action is absent when the feature is missing or permission is granted or
  denied; a refusal shows one toast ("Fonts on this computer are blocked for
  this site. You can allow them in the browser's site settings.").
- **Asset families.** A local copy of a family with an on-demand asset
  (`fonts.AssetPath`) is used only when it is a variable font with a `wght`
  axis; a static copy is skipped and the asset downloads. An unreadable or
  unparseable local file is skipped and the download is tried when there is
  one.
- **Fallback.** A file that names an installed family missing on the current
  computer renders in the fallback face until a font for it is available.
