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

The page opens `.md`, `.docx` and `.rtxt` files in their own editors and every
other text file as plain text. It hides binary files. `Rebind` points a wired
page at another backend; close the tabs first (`CloseAllEditors`), because an
open tab saves through whatever backend the page has when it saves.

## Hooks

Set `Page.Options` before `Wire`. Every field is optional.

| Field | What it does | Default |
|---|---|---|
| `ExtraRoots` | adds explorer roots after the backend's own | none |
| `Openers` | builds the tab for a file extension | the page's own editors |
| `CollabChannel` | names the relay channel for a path | `doc.` and the path |
| `Reviews` | stores comments and suggestions | they last as long as the tab |
| `ConfigureMarkdown` | changes each markdown editor before its text is parsed: flavor, validators, image store, front-matter panel | the page's settings, panel hidden |
| `OnActivePath` | hears which path is in front, `""` for none | nothing |
| `OnOpenError` | takes a file that could not be opened; true means the host shows it | the page's alert |
| `Author` | the signed-in person's id, who signs comments and co-edits | the operating system's user |
| `AuthorName` | the name shown for an author's id | the id |
| `ConfigureExplorer` | changes the explorer's editing hooks each time it is bound | the backend's own |
| `TabTitle` | names a tab | the file's name |
| `Labels` | the words above the explorer, on its root and where no tab is open | Files, the root path, a hint |

And on the page itself:

- `OpenPath` opens a path from outside, for example from a deep link. Before
  `Wire` it waits.
- `Header` is a hidden container above the tabs for the host's own widgets.
- `SetEditable` turns editing off and on for the whole page while it runs. Off
  writes nothing and keeps unsaved edits in their tabs.
- `SaveAll` sends one batch when the backend is a `files.Batcher`: either every
  tab is saved or none is, and each tab reports its own error. With any other
  backend each tab saves by itself, and one failure does not stop the others.
- A save marks saved what it sent. An edit typed while the request is out stays
  unsaved, and closing the tab asks about it.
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
announced one, and they refuse the save when it differs. So a host that puts a
draft id in the channel must give the page a backend that reads that draft. A
backend whose writes are based on a version also implements `SavedPeeker`: the
check then reads the file without making its version the base of the next write,
and the backend hears when the session has proven that the editor holds it. A
backend that changes the bytes as it writes them makes every such check fail.

### Comments and suggestions

Suggestions are marks on the text, so co-editors see them as they are made.
Comments are not part of the text and do not reach co-editors. Neither is in
the markdown file: without a `ReviewStore` both are gone when the tab closes.

With a `ReviewStore`, the page loads the state after a markdown file opens and
saves it after a thread changes and after the file is saved. A `.docx` file
carries its own comments and does not use the store. `Save` names the version
the state was edited from, and the store merges. That version moves only when
the editor holds what the store answered with, so a merge never takes another
person's thread for a deleted one.

Nothing is stored yet. The two calls that read and write an editor's review
state wait for glimmer's review API and go in `reviewCodec`
(`docpage/review.go`). Until then a page with a store says so in a message and
never calls `Save`, which could overwrite what is stored.

## No designer packages

`docpage` reaches neither the document model nor the widget catalog.
`TestLeanPackagesReachNoDesignerPackage` (`conformance/lean_closure_test.go`)
lists its whole dependency closure, natively and for the browser, and names the
import chain when a designer package gets in. Add a package to `leanPackages`
there when another application starts to import it.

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
document's relative images. For any other backend the page reads them from the
local disk.

## Comment margin

The margin is a glimmer `inputs.Discussion` (widget: glimmer
`../glimmer/docs/kb/widgets/display/discussion/index.md`) over the editor's own
`editors.CommentStore`, mounted by `Page.bindComments`. It
replaced `cards.CommentPanel`.

- **Rows** come from `app/discussion.EditorSource`: each thread is a root
  comment (its anchor from `CommentStore.Resolve`: attached, orphaned, or
  document-level; resolved when the thread is not `Open`) with its replies as
  children. An orphaned thread still shows its quote and has no Jump.
- **Modes.** Selection opens a thread on the editor's selection
  (`AnchorForRange`); Document opens one on the whole document
  (`AnchorForDoc`).
- **Commands** map onto the store: submit → `Add`, an inline reply → `Reply`,
  Resolve / Reopen → `SetOpen`. Jump moves the caret to the thread's range and
  tints every open attached thread through `SetMarkHighlights` (the panel's old
  `jumpTo` / `syncHighlights`, now `EditorSource.Jump` / `SyncHighlights`).
  Editing the document republishes, so statuses stay honest.
- **Persistence** is session-local unless the host sets a `ReviewStore` (see
  [Comments and suggestions](#comments-and-suggestions)), with DOCX tabs seeded
  from the flavor. A live collab session re-signs the source with the vouched peer id
  (`EditorSource.SetAuthor`).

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
