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
- The "Add people" button (the primary action on the people composite) opens
  a dialog titled "Add people to <group path>" for the selected group. Its
  body has a ChipInput for email addresses or `@domain` entries (validator
  `access.ParseEntry`), the group's roles as a radio list (exception roles
  left out, each role with deny rules wearing a "Has deny rules" warning
  chip), a "What happens" area, and a status label.
- The "What happens" area lists the `Line` of every planned step in order,
  followed by `access.ReachSentence` for the group, then, when the chosen
  role carries deny rules, "<Role> has deny rules. They override every other
  role these people hold." The plan is recomputed whenever the entries or
  the role change. A group with no roles shows "This group has no roles yet."
  in place of the role list.
- The dialog's actions are "Cancel" and "Add people". Confirming with no
  entry, no role, or an invalid entry shows the reason on the status label
  and writes nothing. On success the dialog closes and the people list
  reloads; on a server refusal the dialog stays open showing the server's
  reason, and any steps already written stay written.
- Every member row (both sections) has an "Open" action opening the
  person dialog (`AccessPerson`, `pages/access_person.go` laid out by
  `pages/access_person.glimmer.go`) titled with the person's name. The
  dialog shows the header (name, email, kind chip "Person" /
  "Service account" / "Plugin", "Active" or "Disabled"), an "Access"
  section with one row per membership across all groups (group path
  names joined by " / ", role chip with the exception and "Has deny
  rules" marks, `access.SourceWords`; "Holds no role in any group."
  when there are none), a "Sign-in" section with linked identities,
  API keys (row action "Revoke") and AI client grants, and an
  "Account" section with one button: "Disable account" for an active
  account, "Enable account" for a disabled one. A list that is not
  available is hidden, and when all three are hidden the whole
  "Sign-in" section is hidden. The "Account" button is shown only when
  the API keys list was available (the same root grant gates both).
  Disable asks "Disable <name>? They can no longer sign in, and their
  sessions and API keys stop working."; revoke asks "Revoke the key
  <key name>? Anything using it stops working." A refusal shows the
  server's reason in the dialog and changes nothing; success reloads
  the view. Closing the dialog reloads the people list.
- A planned step is one per entry: an address with an account gets a
  membership now (their open sessions end and they sign in again), an
  account already holding that role here changes nothing, an address with no
  account gets an allow sign-up rule for the exact address, and `@domain`
  gets an allow sign-up rule for the domain (people who already have an
  account are not changed). A deny sign-up rule matching the address or its
  domain (or `*`) at the target group, an ancestor, or with no group blocks
  an entry with no account. An existing allow rule for the same group and
  address or domain is updated to the chosen role instead of creating a
  second rule, and its line says "(replaces <old role>)" when the role
  differs.

## Data it reads and writes

- The omni `groups`, `memberships`, `users`, `groupRoles`,
  `rolePermissions` and `signupRules` tables through the `app/access`
  GraphQL client (`ListGroups`, `ListMemberships`, `DeleteMembership`,
  `FindAccounts`, `ListSignupRules`, `CreateMembership`,
  `CreateSignupRule`, `UpdateSignupRuleRole`, `Apply`), built from
  `appsettings.ServerURL` and `appsettings.DataToken()`. The Add people
  dialog also reads the group's roles with `accessrequests.Client.ListRoles`.
- `ListGroups` leaves out `kind = personal` groups. `ListMemberships`
  resolves each membership's user (name, email, kind, disabled), role
  (name, origin, and whether any `deny` rule exists) and group.
  `RoleException` is true when the role's origin is set; `RoleDenies` is
  true when a deny rule exists. `Origin` is the membership origin, empty for
  a person-granted membership and `connection:<name>` for a sync-managed one.
- `FindAccounts` matches user rows by a list of email addresses.
  `ListSignupRules` reads rules for the given groups plus the global rules
  with no group and resolves each rule's role name.
  `CreateMembership` writes one `memberships` row; `CreateSignupRule` writes
  `signupRules` with `groupId`, `domain` (the exact address or bare domain),
  `effect: "allow"` and `roleId`; `UpdateSignupRuleRole` changes the role of
  an existing rule. `Apply` runs planned steps in order, skips
  `StepAlreadyMember` and `StepBlocked`, returns the steps it wrote, and
  stops at the first server refusal naming the entry it belongs to.
- `DeleteMembership` deletes only the confirmed membership id. A server
  refusal returns its reason and the page shows it on the alert without
  reloading the rows.
- `Person` loads one account (name, email, kind, disabled, created),
  its memberships across all groups as `[]Member`, its linked
  identities (`oAuthIdentities`: provider, created), its API keys
  (`apiKeys`: id, name, last used, expires; never a key or hash) and
  its non-revoked AI client grants (`oAuthGrants` with the client's
  registered name from `oAuthClients`, created, expires). Each of the
  four lists is fetched separately, and a server refusal of one list
  marks that list as not available without failing the others.
  `SetDisabled` writes `updateUsers`; `RevokeKey` writes
  `deleteApiKeys`.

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
- Add people dialog: loading its roles, memberships and sign-up rules leaves
  the "What happens" area at the reach sentence until the role list arrives;
  a group with no roles hides the radio list and shows "This group has no
  roles yet." Confirm refusals stay in the dialog's status label; a server
  refusal during Apply leaves already-written steps written and keeps the
  dialog open with the server's reason.
