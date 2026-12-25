# garnish / pages / files

The Files page is the explorer plus editor tabs over the omni Files store.
Prose tabs (Markdown, DOCX) carry a comment margin beside the sheet.

<!-- Repo-side source for the server page garnish/pages/files.md.
     Edit HERE and push with kbupload. -->

## Comment margin

The margin is a glimmer `inputs.Discussion` (widget: glimmer
`../glimmer/docs/kb/widgets/display/discussion/index.md`) over the editor's own
`editors.CommentStore`, mounted by `Files.bindComments`. It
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

## Editor toolbar font picker

When a flavor reports `SupportsFonts` and a font environment is available,
`Files.bindToolbar` adds a `FontPicker` as the first toolbar command. It reads
the design families from a `fontstore.Source` and, when the browser offers
`queryLocalFonts`, merges the computer's installed fonts through
`pages/localfonts.go`'s combined source: design fonts first, then installed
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
