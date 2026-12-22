# garnish / pages / settings

The Settings page is an app-settings form, persisted through the
`appsettings` store. It holds connection config (server URL, per-user API
key, codegen schema path), the signed-in state with sign-out, and the
ask-before-fetching-feature-suggestions switch. Schema preview/apply lives on
the UML page instead.

<!-- Repo-side source for the server page garnish/pages/settings.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Tabs

- **General (connection):** data server URL, API key (password field), signed-in
  state label, sign-out button (visible only when a key is stored), codegen
  schema path, and the ask-first switch. In the browser build the server URL
  and schema path fields are hidden because the server is the page's own origin.
- **Users:** a tree over `users` joined to `memberships` and `groupRoles`,
  showing email, kind and name.
- **Groups:** a tree over `groups` (name, path).
- **Permissions:** a tree over `rolePermissions` (resource, conditions, action,
  effect).
- **Roles:** a tree over `groupRoles` (name, template, origin).

## What it reads and writes

- Reads and writes `appsettings.Settings` (server URL, API key, schema path,
  expert ask-first). Every shown field saves the whole settings file on edit.
- The API key field is never seeded (it would echo); typing replaces it
  wholesale and clearing it removes the credential. Sign-out clears the stored
  per-user key from memory, disk and the field.
- The Users/Groups/Permissions/Roles tabs read omni tables through gql
  sources, activating on appear and polling for updates.

## States

- Loading: table sources activate on appear; trees populate when data arrives.
- Empty: a table with no rows leaves an empty tree.
- Error: a failed source surfaces through the auth-fail handler and the
  signed-in state label reflects whether a per-user key is stored.
- Signed-out: with no API key stored the label reads "Not signed in" and the
  sign-out button is hidden.
EOF
echo done