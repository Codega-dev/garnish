# garnish / pages / uml

The UML page draws the active project document as a class diagram and edits
its omni schema. `Uml` (`pages/uml.go`, laid out by `pages/uml.glimmer.go`)
owns the `UMLBinder` that connects the `uml-canvas` diagram widget to the
active `models.Document`, imports the schema the omni server currently serves,
and patches the user's diagram edits into the draft the server receives.
`NewUml` builds the page, pads the toolbar, wires Preview/Apply/Auto-arrange
and imports the schema on appear.

<!-- Repo-side source for the server page garnish/pages/uml.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- Rearrange tables and associations on the canvas; activate a table to show
  its panel; drag waypoints and Alt+click to add, double-click to delete them
  (`Wire` binds the binder and document save command).
- Filter the diagram by table groups or individual tables; the shown groups
  and tables are saved on the document (`doc.ShownGroups`, `doc.ShownTables`).
- Preview the server migration plan for the current diagram
  (`uml-preview` → `previewSchema`, calling `/schema/plan`) and inspect the
  migration list in a dialog.
- Apply the diagram to the server (`uml-apply` → `applySchema`, calling
  `/schema/apply`); a destructive plan asks for confirmation in a dialog
  before applying (`confirmDialog`, `doApply`).
- Auto-arrange unpinned tables with the layered layout
  (`uml-auto-arrange` → `autoArrange`) and fit the diagram in view
  (`frameDiagram`).
- Choose alterable schema fragments; the first-open default is fetched with
  the signed-in person's schema-admin permissions (`listAlterableFragments`).

## Data it reads and writes

- The active project `models.Document` tables, references and known tables;
  `SetDocument` re-binds on tab changes and clears when the last canvas
  closes. Diagram edits persist the local schema delta and run the project
  save command.
- The omni server schema through `app/server/schemaadmin`: the canonical DSL
  is fetched on import (`importServerSchema`, `pollImport`), overlaid with
  the local `schema/*.dsl` delta into `draftDSL`; Preview and Apply push
  `desiredDSL()` with the user's diagram edits patched in. The client is
  built from `appsettings.ServerURL` and `appsettings.DataToken()`.
- Schema changes notify data-binding caches through `SubscribeSchemaApplied`
  after a successful apply.

## States

- Loading: `OnAppear` re-imports the server schema, the import resolves
  asynchronously and is applied on a later `Update`; newly imported diagrams
  are framed after layout, with edges deferred until the next frame so nodes
  paint first.
- Empty: with no canvas open the status line says "No canvas open — open or
  create a page to edit its schema." and the diagram clears; an empty or
  fully filtered diagram shows the "nothing shown" label; Auto-arrange with
  no tables reports "Nothing to arrange."
- Error: a missing diagram canvas reports that the page cannot draw a schema;
  a failed import or plan/apply failure is written to the status line; if the
  imported draft cannot be reproduced byte-for-byte by the splitter,
  `driftReason` disables Preview/Apply and explains why instead of pushing a
  destructive draft. Missing or invalid server settings report through the
  same status line without opening a dialog.
