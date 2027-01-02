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
slashes. In the browser the directory means nothing to anybody else, so
there the repo is the project's folder in the repository, `.` for its root
(`linkRepo`). An untitled tab, a file outside the project, or no open project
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
error in the dialog and nothing is filed. In the browser a save that
clashes closes the dialog, and the one about the clash opens. Then it files (`mci.design.file`)
with the name, brief, repo and file, the saved file's text as the source,
the project as the page-design calls pass it (in the browser the repo), and the kind from the path
(`pages` → `page`, `cards` → `card`, anything else `widget`). On success
the dialog closes and the lookup runs again, so the bar names the new
design. On a refusal or transport error the dialog stays open, showing
the error text with what was typed. An empty Name shows "Name is required"
and makes no call.

### The draft of a design

A design whose executor is `draft` has a glimmer file of its own, its draft, which the
server keeps with the design. The link bar of the page it is for says **Edit draft**
instead of offering the send row: sending the page would start the design over. Edit draft
opens the draft in a tab of its own (`pages/designer_draft.go`), on a copy in a temporary
folder, so the project's page stays as it is until the design is approved and built.

- **Save** stores the draft with the design (`mci.design.draft.save`). It is refused when
  the draft changed on the server since it was opened, and when it does not draw.
- **Send for a round** saves first. The model goes on from the saved draft and is told
  which lines the person changed.
- While the round runs the canvas is locked and the bar's button is **Stop**
  (`mci.design.draft.stop`), which gives the draft back as it was, with the message.
- **Undo round** brings back the draft from before the last round, and a second time the
  round's.
- When the round changed lines that the person had edited, the bar names the widgets
  ("The round overrode …") until the draft is saved again. The design's comments have the
  lines.
- A draft that was approved, or whose round failed, is there to look at. **Edit again**
  (`mci.design.draft.reopen`) takes the design back to review. No model runs.
- Open notes that were drawn on the draft's picture show on its canvas, at the widget they
  are about, after the numbers of the file's own.
- The design's sample rows show in the page's Trees, Tables and Lists. They are never in
  the document.

### A page at its full width

A tab's page is a `widgets.CanvasFrame`, a glimmer `inputs.FitWidth`, around the `*widgets.Canvas` (`widgets.CanvasIn`
gets it back). For a file below `pages/` the frame lays the canvas out 1200 wide, which is
also the width of a draft's picture, and shows it smaller when the tab is narrower. The
canvas works in the page's own pixels throughout. Cards and widgets have the tab's width.

### One part at a time

A page with dialogs as direct children of its root shows either the page or one of its
dialogs: the choice `designer-parts-choice`, in the link bar, picks which, and selecting a widget brings
its part into view. This is the canvas's alone; nothing is written to the document.

### File notes and the send row

The canvas hosts its
document root inside an `inputs.DrawOverlay` around the root, so a drawn
mark is placed relative to the document root and stays on the same place
of the document when the canvas scrolls, the pane resizes, or another
tab is shown and shown again. The overlay is ReadOnly unless the file's
open design is in `review`; in `review` it is the Overlay variant with
tool `ToolSelect` until the person picks another. With `ToolSelect` the
canvas edits exactly as before — select, drag from the palette, move,
drop, context menu, keyboard, undo — because the overlay passes every
press that is not on a mark through to its content. With Pen, Arrow or
Box picked the pointer draws and the canvas neither selects nor drags;
with Erase picked a click on a mark erases it.

File notes are `cards.FileNotes` (`cards.NewFileNotes`), the file-tab
use of the shared annotator (`docs/kb/pages/designs.md`, "Shared
implementation"), driving the overlay for one file and one design
ticket. A stroke resolves to the ids of the document nodes under it
(Pen and Arrow: the widgets under the stroke's points; Box: the widgets
inside or crossing the box), as the page design view resolves a stroke
to anatomy ids. Exactly one id gives the anchor `{kind: "widget",
alt: <file>, target: <node id>}`; anything else gives `{kind:
"preview", alt: <file>, target: <file>}`, with `widget_ids` holding
the ids, space separated, and `<file>` the file path the link bar
computed. The note box's caption is "Note N · <node id>" or "Note N ·
whole file", and a `NoteRow` has `Alt` equal to the file and `Where`
equal to the node id or "Whole file". A note is written on its mark,
exactly as on a board: the same note box in a popover at the mark's
badge, the same close rule (a click outside saves a non-empty text,
Escape discards, an empty new mark is discarded), the same staging,
posting, updating and removing, and the same status list. Notes are
stored on the linked design through the existing `AnnotationPoster`
(one ticket comment and one `TicketCommentAnchors` row each; edit
updates the body; Remove and Erase resolve). When a file tab with an
open design becomes active, the design's bundle is loaded off the UI
thread and the open annotations whose scope `alt` equals the file are
put back as marks; annotations with another `alt` (boards) are not
shown on the canvas.

A mark stays with one node: the smallest at an arrow's tip, or the one whose rectangle is
most like the box or the pen line (`cards/file_notes_attach.go`). The anchor's `stroke` has
that node and its rectangle at the time behind the points, `;x y w h id` in 0…1 of the
page, and the mark is drawn where the node is now. It does not show while the node does
not, as in a dialog that is not open; picking the note in the Notes tab shows that part. When the
node is deleted the mark goes back to where it was drawn. Its note stays open.

The send row (`designer-send`, in `canvas-slot` directly above
`designer-link`) is present only while the active tab is a linkable
file whose open design is in `review`; otherwise it is hidden, taking
no space, and no note box opens. The tool group is the first thing in
it (`designer-tools`, icons for Pen, Arrow, Box and Erase; no tool
selected means `ToolSelect`, pressing the selected tool again returns to
`ToolSelect`). Then come a text field (`designer-send-text`, placeholder "What should change?")
and the Send button (`designer-send-btn`, reading "Send for a round",
or "Send with N notes" while the file has N open notes). On a
file tab whose file has an open design (in any state) the strip's Notes
tab is shown and lists the file's open notes from
`FileNotes.OpenNotes()`, with its count badge; activating a row opens
that mark's note box. On a file tab with no open design the Notes tab
stays hidden.

A tab's notes belong to its canvas and go with it, whichever tabs are
closed before it.

Send (`sendForRound`) waits off the UI thread and lands through the
queue drained in the Designer's update, with stale results (another
tab active, another design) dropped. An open note box closes first by
the close rule and Send waits for that save. A dirty canvas is saved
on the UI thread through the Designer's own save path, so what is
edited from then on is neither sent nor counted as saved; when the save fails the status
says "saving the file failed: <error>" and nothing is sent. The picture
is the document as the canvas shows it with the marks and their numbered
badges painted over it, rendered on the CPU rasteriser in the active
theme on a fresh materialisation (the page-design thumbnail path;
never a subprocess and never a grab of the screen), at the document's
laid-out size scaled down so its longer side is at most 1600 px, encoded
as PNG. `ReviseFile` runs off the UI thread with the text, the saved
file's text and the picture; garnish makes no check of its own for
"nothing to send" — mci's refusal text is shown. On success the text
field is cleared, the overlay becomes ReadOnly with the marks still
painted, and the link lookup runs again, so the bar shows `designing`
and the send row goes. When the lookup later reports `review` the
bundle is loaded again: the notes mci settled are gone and their marks
with them. On a refusal or transport error the status says "sending
failed: <error>" and the text, the marks and the notes stay.
