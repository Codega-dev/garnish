# garnish / pages / designer

The Designer page is the canvas: arrange widgets, edit properties in the
inspector, and export Go.

<!-- Repo-side source for the server page garnish/pages/designer.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- Drag palette entries onto the canvas; select and edit widgets.
- Undo/redo, save, open projects, export Go.
- Open live preview.

## Data it reads and writes

- The in-memory document (`models.Document`) and its node tree.
- Project files on disk.

## States

- Loading: project and document load on open.
- Empty: a blank canvas with no root.
- Error: parse/save failures surface to the user.
