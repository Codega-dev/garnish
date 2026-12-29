# garnish / pages / plugins

The Plugins page is the operator's roster: which plugins are connected,
what they announced, and what the server lets them do. The Access tab
covers the permission half: what the plugin asks for and what of it is
granted, the role templates, and enabling the plugin for a group.

A head row above both columns holds **Access requests (n)**: every open
request, from plugins and people alike ([access-requests](access-requests.md)).
It is on the page and not on a plugin's tab because it is about all of them.

The roster and the detail column fill the page, one inset in from its
edges: the rail hosts the page in a chrome-free container and the page root
stretches, so the roster's frame runs the full height beside the detail.

The roster's Connected column shows an icon for each value instead of
text, from the column's `ValueIcons` list. It reads as a status light:
`true` is a solid dot in the theme's success colour, `false` an empty ring of
the same size in the neutral outline grey. Not connected is how a stopped
plugin rests, not a fault, so it takes no error colour.

The Approved column does the same for the trust verdict: `approved` is a
green check, `pending` an amber clock, `rejected` a red cross (rejected rows
stay hidden until the admin lifts the rejected filter). The verdict word is
still the column's value, so the filter bar, the rejected-row rule and the
hover text all read `approved` / `pending` / `rejected`.

The roster has no header strip, so its filter bar sits directly above the
rows; the Tree rules the two apart with a line a step stronger than the
row dividers.

<!-- Repo-side source for the server page garnish/pages/plugins.md.
     Edit HERE and push with kbupload. -->

## Verdict and switch

A plugin is attached only when it is both approved and enabled. The roster
title and status line say `pending` or `rejected` for the verdict and
`disabled` for the switch; an approved-but-disabled card banners "Disabled by
the operator — approved, but receiving no work until enabled."

The server's refusal in the plugin's own log uses the same two words:

- `plugin is not approved; subscriptions are refused until an administrator approves it`
- `plugin is disabled; subscriptions are refused until an administrator enables it`

The detail header says `trusted` for an approved plugin, beside the Enabled
switch: whether it may connect is one question, and its permissions are
another, decided one by one on the Access tab.

So "not approved" means press Approve, and "disabled" means tick Enabled. The
verdict wins when both apply.

## Access tab

The tab counts the selected plugin's permissions ("5 waiting, 1 granted")
under a title-grade status line when the plugin needs something. The server's
own `needs-permissions` message is a request id, so the line reads "Waiting
for permissions" instead. A plugin that declares nothing has no
**Permissions** button, and one with no role templates no **Enable for
group…** — no dead controls.

**Permissions** opens `PluginPermissionsCard` for that plugin and no other:
every permission it declares, with its state and what can be decided.

| State | Meaning | Buttons |
| --- | --- | --- |
| Waiting | nobody decided it | Approve, Deny |
| Granted | the plugin's role allows it | none |
| Denied | the plugin's role denies it | Approve |

A button decides that one permission (`POST /plugins/permissions/decide`);
**Approve all n** decides every waiting one. The server remembers a denial, so
the plugin does not ask again when it reconnects. It keeps running, and what
needs the permission is refused. Waiting rows come first when the dialog
opens, and rows then keep their places and height, so a decision never moves
the next button. Other rows stay usable while one is being decided; a refusal
shows the server's words and puts the row back.

The filter button above the list narrows it by resource, action or state. While a
filter is on, the bulk button reads **Approve n shown** and decides only the
waiting rows in the list, never one the filter hides. A row decided under a
State filter stays until the filter changes, so the next button does not move.
Opening a plugin starts with no filter.

## Enable for group

"Enable for group…" picks a group the caller can administer and calls
`/plugins/enable`, instantiating the plugin's role templates there
(name as given, template tagged `<plugin>/<name>`, memberships never
touched). A re-enable re-syncs the rows to the current templates: the
preview shows what the sync would add and remove before confirming,
and the result reports the synced roles and grants.

## Review schema

A plugin that announces a schema proposal reports `needs-schema` until an
operator applies it. The detail header shows **Review schema…** for exactly
that state — a `needs-schema` plugin — and hides it for every other status.

The proposal is not part of the roster query (one unknown field fails the
whole roster on an older server, and the text is kilobytes per row). Pressing
the button fetches `proposedSchema` for the selected plugin only, then plans
it in the plugin's own fragment (the fragment is the plugin's `name`, e.g.
`chat`) through `/schema/plan`. A missing or empty proposal, a failed fetch
and a failed plan all raise the page alert strip and apply nothing.

The dialog lists the planned steps, with destructive ones marked
`(destructive)`. A no-op plan is still offered: the plugin stays
`needs-schema` until the fragment text is recorded, so applying a plan with
no steps is what clears the state. The confirm button reads **Apply** for a
clean plan and **Apply anyway** for a destructive one; "Apply anyway" is the
destructive confirmation and the only path that sends `allowDestructive`.
Today it is needed on every plan, because omni's check-constraint bug adds a
phantom destructive step to each one.

The DSL goes to `/schema/plan` and `/schema/apply` byte for byte: the decoded
GraphQL string, with no trimming, newline normalisation or re-formatting, and
the same value for both calls. The server compares the applied fragment text
with the proposal, so any changed byte leaves the plugin `needs-schema`. After
a successful apply the roster re-pages so the status updates without waiting
for the live event.

See omni's `../omni/docs/kb/plugin-schema.md`, "Proposal flow", for the server side.
