# garnish / pages / files

The Files page is the explorer plus editor tabs over the omni Files store.
Prose tabs (Markdown, DOCX) carry a comment margin beside the sheet. The page
itself is package `docpage` ([its page](docpage.md) has the comment margin, the
font picker and the hooks); `pages/files.go` mounts it and adds what only
garnish has.

<!-- Repo-side source for the server page garnish/pages/files.md.
     Edit HERE and push with kbupload. -->

## What garnish adds

- **Backend.** `Files.Wire` binds the omni Files store of the current project
  and live sync over the same endpoint. `Files.RetargetServer` does it again
  after a project switch.
- **Go files** open in the Go editor (`openGoTab`): vet passes and a Build
  command on the desktop, highlighting and parse errors in the browser.
- **GlimmerDoc files** (`.gdoc`) open with an Insert Widget command that drops
  a live catalog widget into the document (`pages/files_gdoc.go`).
- **Table fences** in a document open live (`omniblocks.Register`).
- **The glimmer checkout** is a second explorer root in dev mode, when the
  backend is a local folder.
- **Commands.** Save, Save All, Undo and Redo are shared with the designer
  (`pages/files_commands.go`): a focused file editor takes them first, and the
  canvas gets them otherwise. The window-close and project-switch prompts
  count unsaved file tabs along with unsaved canvases (`pages/unsaved.go`).
