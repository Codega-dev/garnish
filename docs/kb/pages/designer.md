# garnish / pages / designer

The Designer page is the canvas workspace. `Designer`
(`pages/designer.go`, laid out by `pages/designer.glimmer.go`) hosts the
project file explorer, a tabbed canvas per open `.glimmer.go` file, the widget
palette, the properties inspector, the variants and data-binding panels, and
the project-scoped Chat tab. `NewDesigner` builds the layout; `Wire` fills its
slots and subscribes the canvas, explorer, palette, inspector and connector.

The left pane is a TabView (`designer-left-tabs`): Files, the file
explorer, and Designs, the `cards.DesignsList` card. The centre strip
holds two kinds of tab: file tabs, whose page is a `*widgets.Canvas`, and
design tabs, whose page is a `*cards.DesignTicketPanel` opened with
`OpenDesignTab(id, row)`; `ActiveDesign()` reports the active design
tab's panel, nil on a file tab or with no tab open. A design tab behaves
as "no canvas open" for file commands, and its page design view's
`OnOpenCanvas` opens the approved source as a file tab. Every open
design tab is pumped each frame; only the active one is polled, at most
every 3 s while its round runs. The right-hand strip follows the active
tab: on a design tab the Inspector, Widgets, Connect and Variants tabs
are hidden, the Notes tab (`design-notes`, the `cards.NotesList` index of
the active design's open notes with a count badge of them) is shown, and
Chat is selected if a hidden tab was selected; on a file tab or with no
tab the four show again and Notes hides (selecting Chat if Notes was
active). Activating a Notes row selects that board or alternative and
opens the note box on its mark in the active design tab. The strip's last
tab, `New design`, holds the design-intake chat (`designs-chat`); it is
hidden until the list's New design button shows and selects it.

<!-- Repo-side source for the server page garnish/pages/designer.md.
     Edit HERE and push with kbupload. -->

## What the user can do

- Browse the project (and, in dev mode, the local glimmer checkout) in the
  explorer and open `.glimmer.go` files on the canvas in tabs
  (`OpenCanvasTab`); close or rename a tab from its context menu, and start a
  blank document with `file.new`.
- Drag widgets from the palette onto the canvas, select a node, and edit its
  props, variants, data bindings and conditions in the inspector
  (`refreshInspector`, `populateVariants`).
- Undo and redo edits on the active canvas through `edit.undo`/`edit.redo`
  (`Undo`, `Redo`).
- Save the active canvas (`file.save` → `Save`), save as another file
  (`file.saveAs` → `SaveAs`), save every open canvas
  (`SaveAllCanvases`), open an existing file (`file.open`), create a page
  (`page.new`), open or create a project (`PromptOpenProject`,
  `showNewProjectDialog`), export the active document as a standalone Go
  program (`file.exportGo` → `Export`) and preview it (`view.preview` through
  `PreviewPath`).
- Use the Chat tab (`Chat1`, a `ChatTabsPanel`) scoped to the open project;
  its tabs persist under the project's designer scope.
- Browse the designs list in the left pane's Designs tab and open a design
  as a centre tab (`OpenDesignTab`); start a new design from the list's
  New design button, which opens the strip's New design tab.
- See the file↔design link bar (`designer-link`) under the tab view: a
  linkable file names its open design or offers Start design, and a
  design names its file (see "A file and its design").

## Data it reads and writes

- In memory: the open `models.Document` node trees (one per canvas tab), the
  active selection and inspector scratch state.
- On disk: the project's `.glimmer.go` files (read, saved and renamed through
  the layout writer) and created project folders; the explorer roots come from
  the project directory, plugin view folders, and the glimmer checkout in dev
  mode.
- The shell's toast sink (`notify.Func`) for save/open/export outcomes and
  errors, through the Designer's publishers; the shared `catalog.Registry` for
  building widgets in the palette and canvas.
- App settings for the explorer's configured view directories and the session
  restore path.

## States

- Loading: opening a project fills the explorer and opens its entry tab; each
  canvas tab parses its document from disk. Save/open/export work runs off the
  UI thread and reports through the status toast.
- Empty: with no canvas tab open, `canvas` is nil and the declared
  `canvasPlaceholder` label shows; Save, Save As, Undo, Redo and Export report
  "Nothing to save.", "Nothing to undo." and similar instead of failing. A
  design tab active is the same state for file commands: `canvas` is nil,
  the active-document event is empty, and the inspector, connector and
  variants panels show their no-selection state.
- Error: a file that cannot be parsed or read leaves the tab unopened and
  surfaces the reason in the designer alert banner (`openAlert`) and status
  note; a failed save or export reports the error without marking the canvas
  clean; a cancelled file picker is a no-op.

## A file and its design

A file tab is linkable when its canvas has a path inside the open project
directory (`gql.ProjectDir()`): its repo is the lower-cased base name of
that directory and its file is the path relative to it, with forward
slashes. An untitled tab, a file outside the project, or no open project
is not linkable, and the link bar (`designer-link`, a row of the centre
pane under the tab view, not part of a tab page) is hidden, taking no
space.

On a linkable file the Designer looks the file up (`ForFile`) off the UI
thread and names the newest design whose state is not `done` or `dropped`:
"Design: <name> · <state>" with an "Open design" button (`OpenDesignTab`),
or, with no such design, "No design for this file" with a "Start design"
button. A lookup failure shows "Could not look up this file's design:
<error>" and no button. The lookup runs when the tab becomes active, after
a design is started, and again every 3 s while the open design's state is
`designing` or `building`.

On a design tab the Designer looks the design up (`ByID`) when the tab
becomes active and again after each bundle load (the panel's
notes-changed signal). When the design's `File` is non-empty, its `Repo`
equals the open project's repo name, and the file exists under the project
directory, the bar reads "File: <file>" with an "Open file" button
(`OpenCanvasTab` on the absolute path); otherwise the row is hidden.

Start design opens a dialog titled "Start a design for <base name>" with a
Name field prefilled with the file's base name without `.glimmer.go`, a
multi-line Brief field, and Cancel and Start. Start saves a dirty canvas
first (through the Designer's own save path); a failed save shows the
error in the dialog and nothing is filed. Then it files (`mci.design.file`)
with the name, brief, repo and file, the saved file's text as the source,
the project as the page-design calls pass it, and the kind from the path
(`pages` → `page`, `cards` → `card`, anything else `widget`). On success
the dialog closes and the lookup runs again, so the bar names the new
design. On a refusal or transport error the dialog stays open, showing
the error text with what was typed. An empty Name shows "Name is required"
and makes no call.
