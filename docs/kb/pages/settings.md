# garnish / pages / settings

The Settings page is an app-settings form, persisted through the
`appsettings` store. It holds connection config (server URL, per-user API
key, codegen schema path), the signed-in state with sign-out, and the
ask-before-fetching-feature-suggestions switch. Schema preview/apply lives on
the UML page instead.

<!-- Repo-side source for the server page garnish/pages/settings.md.
     Edit HERE and push with kbupload. -->

## Tabs

- **General (connection):** data server URL, API key (password field), signed-in
  state label, sign-out button (visible only when a key is stored), codegen
  schema path, and the ask-first switch. In the browser build the server URL
  and schema path fields are hidden because the server is the page's own origin,
  and so is the API key field: a key typed there would replace the sign-in at its
  first character, which [ends the page](server-projects.md). Signing in is the
  provider's there.
- **Users:** a tree over `users` joined to `memberships` and `groupRoles`,
  showing email, kind and name.
- **Groups:** a tree over `groups` (name, path).
- **Permissions:** a tree over `rolePermissions` (resource, conditions, action,
  effect).
- **Roles:** a tree over `groupRoles` (name, template, origin).

Every edit writes the whole settings file immediately, so the form and
the on-disk file agree. Because the file holds the API key, the native
build writes it with mode `0600` inside its `garnish` configuration
directory created with mode `0700`; an existing file or directory with
wider permissions is tightened on the next save. Windows restricts access
through the per-user profile directory rather than mode bits.

## What it reads and writes

- Reads and writes `appsettings.Settings` (server URL, API key, schema path,
  expert ask-first). Every shown field saves the whole settings file on edit.
- The API key field (desktop only) is never seeded (it would echo); typing replaces it
  wholesale and clearing it removes the credential. Sign-out clears the stored
  per-user key from memory, disk and the field — all or nothing: the field and
  the signed-in line give up the key only once the write succeeds (see
  [When a save fails](#when-a-save-fails)).
- The Users/Groups/Permissions/Roles tabs read omni tables through gql
  sources, activating on appear and polling for updates.

## When a save fails

A write that fails (read-only profile, full disk, a locked file) is never
silent. The page raises an error toast on the topic `settings: save`
saying which setting could not be saved and the underlying reason; it
never prints the key or any token. A later failure replaces the toast, and
the next successful save clears it. Where the control can show what is
persisted, it does: the ask-first switch snaps back to the stored value. The
text fields, the API key field included, keep what was typed and the
configuration keeps it too, so the next successful save writes it.

Sign-out is all or nothing. The key is cleared from the configuration, the
field and the signed-in line only once the file has been written; if the
write fails the key stays everywhere, the page still reads "Signed in", the
sign-out action stays offered, and the failure is reported — so the page
never claims signed-out while the key is on disk and would be used at the
next start.

## States

- Loading: table sources activate on appear; trees populate when data arrives.
- Empty: a table with no rows leaves an empty tree.
- Error: a failed source surfaces through the auth-fail handler and the
  signed-in state label reflects whether a per-user key is stored.
- Signed-out: with no API key stored the label reads "Not signed in" and the
  sign-out button is hidden.
