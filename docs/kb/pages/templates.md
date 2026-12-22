# garnish / pages / templates

The Templates page manages reusable page templates (seeds): a picker of
templates, a tree of their tasks, and a detail form for the selected task.
Templates can be applied to create live tickets.

<!-- Repo-side source for the server page garnish/pages/templates.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- Pick a template from the combo box; its task tree loads.
- Select a task row to view and edit its detail.
- Add a task (`addTask`) or delete the selected one (`deleteSelected`).
- Save the edited detail (`saveDetail`).
- Create a live ticket from a template (`createLiveTicket`).

## Data it reads and writes

- Template seeds (`templateseeds`), keyed by slug; the picker lists them.
- The selected template's task tree and per-task detail.
- Writes changes back to the seed store and creates tickets through the
  omni client.

## States

- Loading: template list and task tree load on selection.
- Empty: no templates shows an empty picker; no selection clears the detail.
- Error: rejected templates are reported through the alert (`noteRejected`).
EOF
echo done