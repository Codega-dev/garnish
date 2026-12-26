# garnish / pages / plugins

The Plugins page is the operator's roster: which plugins are connected,
what they announced, and what the server lets them do. The Access tab
covers the permission half: the declared manifest and what of it is
granted, the role templates, and enabling the plugin for a group.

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
another, asked in an access request ([access-requests](access-requests.md)).

So "not approved" means press Approve, and "disabled" means tick Enabled. The
verdict wins when both apply.

## Access tab

Each card (and the tab) shows the declared manifest and what of it is
granted: counts plus the pending rules, so the admin sees the grant gap
before approving. The open request links when one exists — the same
approve/deny card the approvals page shows, with the plugin's current
grants beside the asked ones.

`needs-permissions` renders like `needs-schema`: a title-grade state
naming what is missing, never a silent badge. A ready plugin with no
open request and no enable right shows neither button — no dead
controls.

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
