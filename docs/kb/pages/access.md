# garnish / pages / access

The Access page is the group tree and the people of a group. `Access`
(`pages/access.go`, laid out by `pages/access.glimmer.go`) hosts the alert
strip, the group tree on the leading side, and the selected group's path
title, reach sentence and a `TabView` ("People" / "Roles") on the other
side. `AccessPeople` (`pages/access_people.go`, laid out by
`pages/access_people.glimmer.go`) shows the direct members holding a role
here and the indirect members reaching this group from above;
`AccessRoles` (`pages/access_roles.go`)
lists the group's roles and opens `AccessRoleEditor`
(`pages/access_role_editor.go`) for one. The reach rules, ancestor split,
source words and the role grid (catalog, grid resolution, diff, summary)
live in `app/access` so the pages only wire them.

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
- Read the selected group's members in two sections: "Direct members (n)"
  and, when non-empty, "Indirect members (n)". A direct member holds a role
  in the group itself; an indirect member holds a role in an ancestor and
  reaches the group through it. A member row shows the
  person (email as secondary text; a service or plugin account shows its
  kind instead), a neutral "Disabled" status chip beside the name when the
  account is disabled, the role as a small chip (warning tone for an
  exception role, with a second "Has deny rules" chip when the role
  carries deny rules), and the source ("Added by hand", `<name> sync`, or
  "Held at <group name>" for an indirect member). The group tree, the
  people list and the roles list scroll inside their own box under a pinned
  header.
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
- The "What happens" area lists one `access.StepLine` per server step from
  a dry run of `POST /access/add-people`, followed by `access.ReachSentence`
  for the group, then, when the chosen role carries deny rules, "<Role> has
  deny rules. They override every other role these people hold." The dry run
  is asked again when the entries or the role change, at most once per
  settled change, and the previous lines stay shown while it is pending. A
  group with no roles shows "This group has no roles yet." in place of the
  role list.
- The dialog's actions are "Cancel" and "Add people". Confirming with no
  entry, no role, or an invalid entry shows the reason on the status label
  and writes nothing. Otherwise the real `AddPeople` call (dry run false)
  goes out; when the answer has `written` true the dialog closes and the
  people list reloads. On any error, including a 400 or 403 refusal, the
  dialog stays open showing the server's sentence.
- Every member row (both sections) has an "Open" action opening the
  person dialog (`AccessPerson`, `pages/access_person.go` laid out by
  `pages/access_person.glimmer.go`) titled with the person's name. The
  name appears once, in the dialog title; the body starts with the
  email and the two chips (kind "Person" / "Service account" /
  "Plugin", "Active" or "Disabled"), then an Outlined "Check access"
  button, then an "Access" section with one row per membership across
  all groups (group display text: names joined by " / ", the root
  `system` left out unless it is the group itself, the path's last
  segment for a group the page does not know; role chip with the
  exception and "Has deny rules" marks, `access.SourceWords`; "Holds
  no role in any group." when there are none), then a "Sign-in"
  section and an "Account" section with one Outlined button:
  "Disable account" for an active account, "Enable account" for a
  disabled one. The "Sign-in" table has three labelled parts through
  subheader rows, in order: "Sign-in methods", "API keys" and "AI
  clients". A part whose list could not be read is left out; a part
  read and empty shows its subheader and one disabled "None" row. A
  middle column carries the dates as calendar dates (`timefmt`):
  "Linked <date>" for a sign-in method, "Last used <date>" (or
  "Never used") and "Expires <date>" for an API key, "Granted <date>"
  and "Expires <date>" for an AI client; a timestamp `timefmt` does
  not recognise is shown as it came. Revoke is offered on API keys
  only. A list that is not available is hidden, and when all three
  are hidden the whole "Sign-in" section is hidden. The "Account"
  button is shown only when the API keys list was available (the
  same root grant gates both). Disable asks "Disable <name>? They
  can no longer sign in, and their sessions and API keys stop
  working."; revoke asks "Revoke the key <key name>? Anything using
  it stops working." A refusal shows the server's reason in the
  dialog and changes nothing; success reloads the view. Closing the
  dialog reloads the people list.
- The person dialog's "Check access" button opens a dialog titled
  "Check access for <name>" whose body (`AccessCheck`,
  `pages/access_check.go`, laid out by `pages/access_check.glimmer.go`)
  has a compact form: a "Wants to" `ComboBox` with the eight verbs
  (view, edit, delete, get live updates for, run, move, assign,
  change the owner of), a "What" combo box (free-solo text, suggesting
  the distinct `resource` values of the `rolePermissions` rows the
  caller can read) and an "In group" choice of the groups the caller
  can see, shown as display text ("Acme / Sales" style, never a
  dotted path; two groups that would read the same carry their dotted
  path in parentheses). The group is preselected to the first group
  in the person's memberships and "Wants to" to view; "Close" is the
  only action. The dialog has one fixed width (`FullWidth` at the
  `DialogMaxWidthMD` cap) whatever the content, so it does not resize
  or move when an answer arrives. The verdict and the three numbered steps are asked
  again whenever one of the three inputs changes. The steps are
  hidden until an answer supplies them; they appear with the answer.
  With "What" empty
  the area reads "Choose what to check." The verdict label uses the
  Title text style, with success tone for yes, error tone for no,
  warning tone for depends (reason `depends_on_row`), and a refusal
  shows the server's sentence in place of the verdict (steps cleared).
  The steps are `access.ExplainLines` over the `POST /access/explain`
  answer: `verdict` (`yes`/`no`/`depends`), `reason` (`allowed`,
  `deny_rule`, `no_rule`, `rows_out_of_reach`, `account_disabled`,
  `depends_on_row`), `anchored_at`, `roles` (`role_id`, `role_name`,
  `group_id`, `group_path`, `origin`, `reaches`), `rules` (`role_id`,
  `role_name`, `group_path`, `effect`, `conditional`) and nested
  `rows` (`scoped`, `visible`, `through_role`, `through_group_path`).
  Group paths are ltree paths rendered as group names.
- A server step is one per entry: `membership` for an address with an
  account (their open sessions end and they sign in again), `already_member`
  for an account already holding that role here, `invite` for an address
  with no account (an allow sign-up rule for the exact address), and
  `domain_rule` for `@domain` (an allow sign-up rule for the domain;
  people who already have an account are not changed). A `blocked` step
  with reason `deny_rule` is stopped by a deny sign-up rule, and with
  reason `cannot_add` the address belongs to a service or plugin account.
  An invite or domain rule that replaces an existing allow rule's role
  ends with "(replaces <old role>)". Steps carry no display name; the
  dialog always uses the entered address.
- The "Roles" tab lists the selected group's roles in two sections,
  "Roles" and "Exceptions" (origin set; omitted when empty): name, a
  "Template <template>" chip when set, the member count and a "Has deny
  rules" chip. "Open" opens the role editor in place; "Delete" is offered
  only for a role nobody holds that omni does not manage (name starting
  `plugin:` or `request:`), after confirmation. "New role" asks for a
  name; an empty name, `system_admin`, or a `plugin:`/`request:` name is
  refused beside the field.
- The role editor shows the role name, chips "Role in <group names
  joined by " / ">" (as the Access page title shows the group, a path
  segment standing in when a name is unknown), "Held by <n> people" and
  "From template <template>", and the template reset line for template
  roles. The header is one horizontal row holding the Back button
  (`editor-back`), the role name (`editor-title`) and the chips
  (`editor-chips`), vertically centred; the template note
  (`editor-template`) and the read-only line (`editor-readonly`) stay
  below that row. The header, chips, body, grid, side panel, condition
  area and footer are padding-free `Plain` containers, so the editor
  height goes to the body. While the editor is open the Access page
  hides its group tree (`access-tree`) so the editor body has the full
  width, and shows it again on Back. Under the header the editor body
  holds, on the leading side, `editor-grid` (a scrolling container,
  `OverflowAuto`) and, on the trailing side, the `editor-side` panel
  (fixed at `Space(110)`, 440 px, itself scrolling). The grid holds one
  `inputs.Tree` per catalog section — `editor-data` (Data, View / Edit /
  Delete / Live updates / Move / Assign / Owner), `editor-handlers`
  (Handlers, Run), `editor-channels` (Channels, Publish / Listen),
  `editor-special` (Special, Allow) — each sizing to its rows so the
  outer container scrolls, with the column titles as the header. Every
   action column is fixed at the shared 84 px width in every table, with
  the name column of `editor-data` growing and floored at 160 px and
  "Live updates" wrapping its header onto two lines. In narrow windows
  `editor-data` scrolls sideways (`OverflowAuto`) with its first column
  pinned (`SetFrozenCols(1)`), so the name column stays put and the
  Owner column stays reachable; vertical scrolling stays with
  `editor-grid`. Rows are grouped by `Row.Group` in first-seen order
  with one subheader row per group; a table with no rows is hidden.
  Rules outside the catalog appear as `editor-other` (resource, action,
  effect) under a caption note, hidden when there are none. Each cell is
  an icon button: horizontal rule for no rule, check for allow, close
  for deny (the cell filled with the theme's error container colour), a
  caption "if" for a conditional rule and "several" when several rules
  back the cell; a cell the row does not offer shows nothing. The
  selected cell's button is checked and the cell takes a state-layer
  fill over the surface (distinct from no fill and from the deny fill; a
  selected deny cell keeps the selected fill while its X still says
  deny); clicking a cell selects it and never leaves it unchecked. The side panel holds, in
  order, the detail line ("Select a cell to change it." when nothing is
  selected), the No rule / Allow / Deny segmented switch, the
  condition area, and the "What this role can do" summary — one wrapping
  label joining `access.Summary` lines. For a Data cell whose action
  accepts a condition (`write`, `delete`, `transition`, `assign`,
  `change_owner`) and whose effect is Allow or Deny, a "Only when" area
  shows a `RuleEditor` at Panel density over the table's
  `ConditionSchema` (row columns, `actor.id` as "the person doing it",
  `actor.kind` as "their kind of account"); with no condition it reads
  "Always allowed." / "Always denied. Add a condition to narrow it." An
  incomplete condition blocks Save with a reason beside the editor. A
  cell holding several stored rules shows "This cell has several rules.
  Choose its effect to replace them with one." instead; a cell where a
  condition is not allowed shows no condition area, and a conditional
  one keeps its rule with "This rule has a condition. It is kept as it
  is." Read-only roles show the condition in plain words and no editor.
  Editing a condition marks the role dirty and updates the summary at
  once. Summary sentences restate a condition in plain words ("Can edit
  invoices when amount is at most 50000 and owner user id is the person
  doing it."). A pinned footer holds the status line ("No unsaved
  changes." / "Unsaved changes. Saving ends the open sessions of the <n>
  people who hold this role; they sign in again."), an error label,
  "Discard" and the primary "Save", which apply `DiffRules`
  (condition-only changes write an update; emptying a condition stores
  null); a refusal shows the server's reason, how many changes landed
  first, and reloads the role. `system_admin` and `plugin:`/`request:`
  roles open read-only with a line saying why. The Special rows are
  labelled "Schema changes" and "Shared filters".

## Data it reads and writes

- The omni `groups`, `memberships`, `users`, `groupRoles` and
  `rolePermissions` tables through the `app/access` GraphQL client
  (`ListGroups`, `ListMemberships`, `DeleteMembership`), built from
  `appsettings.ServerURL` and `appsettings.DataToken()`. The Add people
  dialog also reads the group's roles with `accessrequests.Client.ListRoles`
  and adds people through `access.Client.AddPeople` — `POST
  /access/add-people` with `group_id`, `role_id`, `entries` and `dry_run` —
  which returns `written` and the server's steps. A 400 or 403 refusal
  comes back as an error whose text is the server's sentence.
- `ListGroups` leaves out `kind = personal` groups. `ListMemberships`
  resolves each membership's user (name, email, kind, disabled), role
  (name, origin, and whether any `deny` rule exists) and group.
  `RoleException` is true when the role's origin is set; `RoleDenies` is
  true when a deny rule exists. `Origin` is the membership origin, empty for
  a person-granted membership and `connection:<name>` for a sync-managed one.
- The role model (`app/access/roles.go`) is pure: `BuildCatalog` over
  schema tables (fragment-grouped; ticket kinds get the seven actions),
  plugin handlers, declared non-open channels and `schema` /
  `sharedfilters`; `GridFromRules` resolves deny-over-allow and puts
  out-of-catalog rules in "Other rules"; `DiffRules` turns an edited grid
  into creates / effect updates / deletes, carrying the condition on
  condition-only changes and storing null when one is cleared;
  `ConditionsAllowed` and `ConditionSchema` govern which cells take a
  condition and what refs it may name; `Summary` renders the allow and
  deny sentences, restating conditions in plain words.
  The client (`app/access/roles_client.go`) loads the catalog inputs
  (schema fragments via `schemaadmin`, plugins), a role with its rules
  and member count, applies changes in order stopping at the first
  refusal, and creates/deletes roles.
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
- `Explain` POSTs `{user_id, resource, action, group_id}` to
  `/access/explain` and returns the typed `Explanation`; a 403 or 404
  comes back as an error carrying the server's sentence.
  `ListResources` returns the distinct `resource` values of
  `rolePermissions` rows the caller can read.

## States

- Loading: `NewAccess` loads the group list; a failed load shows the
  server's reason on the closed-until-needed alert strip. The detail side
  starts hidden until there are groups.
- Empty: an empty server leaves the tree empty and hides the people area.
  A group with no direct members shows "Direct members (0)" and "Nobody
  holds a role here yet."; its indirect section appears only when someone
  is an indirect member, holding a role in an ancestor.
- Error: load and removal failures surface on the page's `access-alert`
  `NotificationList`; a removed membership reloads the selected group, and
  a refusal changes nothing.
- Add people dialog: loading its roles leaves the "What happens" area at
  the reach sentence until the role list arrives; a group with no roles
  hides the radio list and shows "This group has no roles yet." A pending
  dry run keeps the previous lines. Confirm refusals stay in the dialog's
  status label; a 400 or 403 refusal from the real call keeps the dialog
  open with the server's sentence.
