# garnish / pages / access-requests

One list, both origins, one approve/deny card: a plugin asking for
`read tickets` and a person asking to join `accounting_user` at Acme
file the same AccessRequests ticket and meet the same admin card. The
human entry point is "Request access" on the Groups page; the approvals
page serves the admins; the tickets kind filter and the plugins page
both reach it.

<!-- Repo-side source for the server page garnish/pages/access-requests.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Request access (Groups page)

A group the caller can see but holds no role in offers "Request access"
— and nothing else that would be a dead control. A member sees the
normal toolbar only. The dialog lists the roles defined in that group:

- the role name, the plugin template it came from, and a warning badge
  when the role carries deny rules (approving the membership would put
  the principal under those denies);
- a "none of these fit" branch that collects a wanted resource and
  action list instead of a role.

Submitting files an AccessRequests ticket in that group: exactly one of
the role and the grants list is set — both or neither is a caller bug,
rejected before the round trip. The logic lives in
`app/accessrequests/` (list roles with their deny flag and template,
file a request, read the create warning); the page only wires it. The
deny warning the server files as a ticket comment reads on the approval
card, so the admin sees what else an approval changes.

## Approvals (Access requests page)

One list for both origins (human and plugin), scoped by what the caller
can see, with an All/Human/Plugin filter. Each row opens the approval
card: who, which group, what is asked (the role, or the grants list),
the request's comments, and the mode choice:

- role request: Approve (membership) or Deny;
- grants request: Add to an existing role (a picker of that group's
  roles — exception roles excluded — then the card shows "adds <rules>
  to <role>, held by <n> users" from the server's count before the
  admin confirms), Create exception role, or Deny;
- plugin request: Approve (extends `plugin:<name>`) or Deny, with the
  plugin's current grants listed beside the asked ones.

The card never offers a mode the server would reject for that request's
shape and origin, and the blast-radius line appears before confirmation
on every extend-role action. Deny asks for a reason, written as a
ticket comment. Denied writes nothing — no membership, no grant, no
role.

## Roles and exceptions (Settings roles tree, Groups page)

Roles show their `template` origin; exception roles (`origin` set) list
separately under the group with the request they came from and their
single member. "Fold into…" extends a chosen role with the exception's
rules, moves the membership, and deletes the exception role — confirmed
against the target role's member count. A Fold button with no target
roles is hidden, not disabled.
