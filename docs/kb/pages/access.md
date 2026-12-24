# garnish / pages / access

The Access page is the group tree and the people of a group. `Access`
(`pages/access.go`, laid out by `pages/access.glimmer.go`) hosts the alert
strip, the group tree on the leading side, and the selected group's path
title, reach sentence and `AccessPeople` composite on the other side.
`AccessPeople` (`pages/access_people.go`, laid out by
`pages/access_people.glimmer.go`) shows who holds a role here and who
reaches this group from above. The reach rules, ancestor split and source
words live in `app/access` so the page only wires them.

<!-- Repo-side source for the server page garnish/pages/access.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- Browse the group hierarchy by path, names only, with the Tree's filter
  box; personal groups are left out.
- Select a group to see its path as a title (names joined by " / ", leaving
  out `system` unless `system` itself is selected), what a role held there
  reaches, and its people. The first group is selected when nothing is
  selected yet.
- Read the selected group's members in two sections: "Members here (n)" and,
  when non-empty, "Reach this group from above (n)". A member row shows the
  person (email as secondary text; a service or plugin account shows its
  kind instead), the role as a small chip (warning tone for an exception
  role, with a second "Has deny rules" chip when the role carries deny
  rules), and the source ("Added by hand", `<name> sync`, or "Held at
  <group name>" for someone reaching from above).
- Remove a hand-added member here after confirming the exact consequence
  ("Remove <role> from <name> in <group>? Their open sessions end and they
  sign in again."); the membership is deleted and the group reloads.
- A connection-managed member here has no remove action and shows a lock
  icon whose tooltip names the sync connection and says to remove it in the
  identity provider. Members from above are read-only and have no action.

## Data it reads and writes

- The omni `groups`, `memberships`, `users`, `groupRoles` and
  `rolePermissions` tables through the `app/access` GraphQL client
  (`ListGroups`, `ListMemberships`, `DeleteMembership`), built from
  `appsettings.ServerURL` and `appsettings.DataToken()`.
- `ListGroups` leaves out `kind = personal` groups. `ListMemberships`
  resolves each membership's user (name, email, kind, disabled), role
  (name, origin, and whether any `deny` rule exists) and group.
  `RoleException` is true when the role's origin is set; `RoleDenies` is
  true when a deny rule exists. `Origin` is the membership origin, empty for
  a person-granted membership and `connection:<name>` for a sync-managed one.
- `DeleteMembership` deletes only the confirmed membership id. A server
  refusal returns its reason and the page shows it on the alert without
  reloading the rows.

## States

- Loading: `NewAccess` loads the group list; a failed load shows the
  server's reason on the closed-until-needed alert strip. The detail side
  starts hidden until there are groups.
- Empty: an empty server leaves the tree empty and hides the people area.
  A group with no members here shows "Members here (0)" and "Nobody holds a
  role here yet."; its above section appears only when someone reaches it
  from an ancestor.
- Error: load and removal failures surface on the page's `access-alert`
  `NotificationList`; a removed membership reloads the selected group, and
  a refusal changes nothing.
