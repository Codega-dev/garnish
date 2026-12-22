# garnish / pages / designer

The Designer page is the canvas workspace. `Designer`
(`pages/designer.go`, laid out by `pages/designer.glimmer.go`) hosts the
project file explorer, a tabbed canvas per open `.glimmer.go` file, the widget
palette, the properties inspector, the variants and data-binding panels, and
the project-scoped Chat tab. `NewDesigner` builds the layout; `Wire` fills its
slots and subscribes the canvas, explorer, palette, inspector and connector.

<!-- Repo-side source for the server page garnish/pages/designer.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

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
  "Nothing to save.", "Nothing to undo." and similar instead of failing.
- Error: a file that cannot be parsed or read leaves the tab unopened and
  surfaces the reason in the designer alert banner (`openAlert`) and status
  note; a failed save or export reports the error without marking the canvas
  clean; a cancelled file picker is a no-op.
