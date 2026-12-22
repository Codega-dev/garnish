# garnish / pages / groups

The Groups page edits the group tree: names, paths and parentage, persisted
to omni's `groups` table.

<!-- Repo-side source for the server page garnish/pages/groups.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- Add a group (`addGroup`), optionally under a parent path.
- Edit a cell (name or path) inline.
- Delete a group.
- Refresh the tree on changes.

## Data it reads and writes

- Reads and writes omni's `groups` table through the gql client.
- Group path is derived from parentage; `fetchGroupPath` resolves it.

## States

- Loading: the group tree loads on connect.
- Empty: no groups shows an empty tree.
- Error: create/update/delete failures surface through the status line.
EOF
echo done