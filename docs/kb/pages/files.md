# garnish / pages / files

The Files page is the explorer plus editor tabs over the omni Files store.
Prose tabs (Markdown, DOCX) carry a comment margin beside the sheet.

<!-- Repo-side source for the server page garnish/pages/files.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Comment margin

The margin is a glimmer `inputs.Discussion` (widget: glimmer
`../glimmer/docs/kb/widgets/display/discussion/index.md`) over the editor's own
`editors.CommentStore`, mounted by `Files.mountComments` (and by
`FilesEditor.bindComments`). It
replaces the old `cards.CommentPanel`, which is deleted.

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
- **Persistence** is unchanged: session-local, with DOCX tabs seeded from the
  flavor. A live collab session re-signs the source with the vouched peer id
  (`EditorSource.SetAuthor`).
