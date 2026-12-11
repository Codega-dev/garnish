# garnish / pages / notifications

The notification feed: how notices flow from omni's Notifications table
into a NotificationList widget, what the binding dialog authors, and who
sees what. A feed is rows with a fixed vocabulary — the source is one
known table, the Filter speaks audience on top of conditions, Bind is a
field mapping prefilled by name — and every step reuses the one binding
dialog (`ConfigureBinding`), never a wizard of its own.

<!-- Repo-side source for the server page garnish/pages/notifications.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## The table

`core-notifications` owns the `Notifications` table: one row per
recipient's copy. A plugin or the server produces the notice; creation
fans it out into one copy per recipient sharing a `broadcast_id`.
Server-wide notices cross tenants by design — the recipient is the scope,
so the table is not `@scoped` — and a user created after a broadcast does
not receive it.

Visibility is enforced by omni (`@personal(recipient_id)`): a recipient
only ever reads their own copies. The dialog's audience clauses are
presentation, not security — they choose which of your notices to show,
never whose. The kb must keep saying so wherever the audience card is
described.

Columns the feed cares about: `scope` (`server` / `group` / `user`, who
the notice was addressed to), `severity`, `title`, `body`, `icon` (empty
means the severity's icon), `action_label` / `action_url` (empty means no
button; the URL is an app URL — `#/<page>/<widget>` — the row's button
opens via `nav.Open`), `read_at` and `dismissed_at` (null until the
recipient reads / dismisses), `created_at` (feed order, newest first),
plus `source`, `resource_type` and `resource_id` naming what the notice
is about.

## The dialog

Dropping a NotificationList on the canvas and pressing its gear opens
`ConfigureBinding` with the feed rail — the catalog's
`DataShapeNotifications` declaration routes it, not a list of type names:

- **Source (Notifications table).** The feed reads one known table, so
  the card names it, greyed out, with the reason (notices are addressed
  by the server) instead of a table picker. Standalone unbinds; Function
  is absent — a function cannot be addressed to the caller. The dataset's
  refresh defaults to `RefreshOnEvent("notificationsEvents")` so the feed
  is live without a setting.
- **Filter (Audience & conditions).** Who the notices are for, on top of
  ordinary conditions. The audience card offers: *All* / *Server-wide* /
  *My group* / *Addressed to me* (clauses on `scope`: none, `= server`,
  `= group`, `= user`); a *Hide dismissed* switch (default on →
  `dismissed_at is null`); an *Unread only* switch (`read_at is null`).
  They are ordinary conditions in the dataset, shown as cards; the
  conditions list beneath still lists everything else. A reopened dialog
  recognises its own clauses and re-checks the cards instead of
  duplicating them.
- **Bind (Notice fields).** The widget's ten mapping fields as rows —
  field name plus a combo of the source's columns, prefilled by exact
  name; `Title` is required (Done stays disabled until mapped, with the
  status line saying why) and the rest are optional — an unmapped field
  leaves the widget default. Mapping writes the node's props
  (`TitleField` …) and the dataset carries only the projection (the
  mapped columns, for the feed emitter). Variant knobs (Default /
  Compact) ride here like Grid/Outline do for rows.
- **Actions (Notice actions).** The shared behaviour panel with the
  notice signals (`ActionTapped`, `Dismissed`, `MarkedRead`, plus
  `RowClicked`) in place of the row-action column list. The per-notice
  button is not authored here — its label and URL come from the row.

Done emits a `.glimmer.go` + sibling `.go` that round-trip through
goread/gowrite unchanged.

## The widget and the badge

The feed renders a glimmer `NotificationList` (Display palette): severity
icon, unread dot, headline plus supporting line, scope chip and relative
time, trailing action and dismiss buttons. Dismiss hides the row until
reload; the action button publishes `ActionTapped`, marks the notice read,
and navigates to the row's URL.

The unread badge beside a page title is a value sink, not a second feed:
a Badge bound to the Notifications table with a count aggregate and a
`read_at is null` condition (plus the audience's scope clause when the
badge should mirror the feed). It is the ordinary value-sink flow —
Source (Omni · aggregate) · Filter (Conditions) — pointed at the same
table.

## Requirements

```omni-table
query: table
table: requirements
columns: [title, origin, coverageState]
hierarchy: parentId
insertDefaults: {"component": "garnish/pages/notifications"}
filter: {"component": {"_in": ["garnish", "garnish/pages", "garnish/pages/notifications"]}}
```
