# garnish / pages / groups

The Groups page is a live CRUD view of the framework `Groups` table, the root
of the permission scope. `Groups` (`pages/groups.go`, laid out by
`pages/groups.glimmer.go`) hosts the group tree, the toolbar name and parent
fields, and the status alert. `NewGroups` builds the layout and `Wire`
attaches the imperative pieces the designer layout does not express: the
Add button's group creation, per-row delete, inline insert/edit mutations and
the initial connection.

<!-- Repo-side source for the server page garnish/pages/groups.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- Add a group from the toolbar name field (`groups-name`), optionally under a
  parent group id (`groups-parent`); an empty name shows "Required" on the
  field and creates nothing (`addGroup`).
- Insert a new row inline in the tree (`insertRow`), edit a name or path cell
  inline (`updateCell`, `updateField`), and delete a row (`deleteGroup`).
- Refresh the tree with the Refresh button or by changing connection
  settings; `connect` reloads the bound source.

## Data it reads and writes

- The omni `groups` table through the gql client: the tree is bound by the
  designer layout's data binding (`gqlsource.Source`, carrying the authored
  name filter) and the mutations run through its `gqlsource.Mutator`.
  `Wire` replaces only the Insert and Update hooks so the generic binding
  keeps Update/Delete; the Insert hook derives the hierarchical `ltree` path
  from the new id (`insertRow`, `updateField`).
- `createGroup` inserts a group and `fetchGroupPath` resolves its parent path;
  the path is derived from parentage, not typed separately.
- The gql client is rebuilt from `appsettings.ServerURL` and
  `appsettings.DataToken()` on every `connect`, so a Settings change takes
  effect on the next Refresh.
- Status messages go to the page's `groups-alert` `NotificationList`
  (`setStatusSuccess`, `setStatusError`); the name field clears its error as
  soon as the user types.

## States

- Loading: `NewGroups` builds the page, `Wire` adopts the bound source and
  `connect` reloads it; no status is shown for the initial load because the
  alert starts closed.
- Empty: a table with no groups leaves the tree empty; adding a root group
  works with an empty parent field.
- Error: a missing name leaves the field in its error state with "Required";
  create, update, delete or path-lookup failures surface through the alert
  with error severity instead of changing the tree silently.
