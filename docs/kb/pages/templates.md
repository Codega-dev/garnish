# garnish / pages / templates

The Templates page is a local-file browser and editor for process template
seeds (`template-seeds/<slug>/seed.json`). `Templates`
(`pages/templates.go`, laid out by `pages/templates.glimmer.go`) shows a
template picker, a tree of the selected template's epic/ticket hierarchy, and
a detail form for the selected seed ticket. Saving writes the seed file;
instantiate creates live tickets on the server.

<!-- Repo-side source for the server page garnish/pages/templates.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- Pick a template from `templates-picker` (`selectTemplate`, `openSlug`);
  `refreshPicker` lists the seeds and keeps the selection when it still
  exists, otherwise opens the first template. A rejected seed file is reported
  through `noteRejected` instead of silently disappearing.
- Select a tree row (`selectSeedRow`) to fill the detail form
  (`fillDetail`), edit its fields, and save (`saveDetail`), which validates and
  re-saves the seed through `templateseeds.Save`.
- Add a task under the selected ticket (`addTask`, `uniqueKey`), or delete the
  selected ticket and its subtree (`deleteSelected`, `removeSubtree`).
- Type a template name in `templates-new-name` and a target group in
  `templates-group`, then use the toolbar/palette verbs `template.new`,
  `template.duplicate` and `template.instantiate` (`RegisterTemplateCommands`,
  `runCommand`). The name is slugified (`slugify`, `promptSlug`); instantiate
  creates one base ticket row per seed ticket through `createLiveTicket`.

## Data it reads and writes

- Local template seed files under the project directory's
  `template-seeds/<slug>/seed.json`, read and written through
  `app/templateseeds` (`List`, `Save`); every mutation path re-saves through
  `Save`, which rejects invalid seeds so the tree and file cannot disagree.
- A live gql client (`gql.ClientFromAppSettings`) used only by instantiate:
  `createLiveTicket` runs `ops.CreateTicket` with the title, group id and
  remapped parent id. It requires a non-empty group and rejects an assignee
  override rather than dropping it.
- Shell notifications through `notify.Func` for status and errors.

## States

- Loading: `Wire` attaches the project root, toast sink and server client,
  then `refreshPicker` loads the template list; selecting a template rebuilds
  the tree from the seed.
- Empty: a missing `template-seeds` folder, or the browser build, which has no
  file system, means no templates and no message. With no templates the picker
  is empty and no tree rows show; with no row selected the detail form is
  cleared (`clearDetail`); an empty template name reports "Type a template
  name first.".
- Error: rejected seed files are named in the alert (`noteRejected`); an
  invalid save is rejected by `templateseeds.Save` and reported; instantiate
  reports "not connected", a missing group, an assignee override or a server
  error in the alert instead of creating a partial ticket.
