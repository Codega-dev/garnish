# garnish / pages / access-requests

One list, both origins, one approve/deny card: a plugin asking for
`read tickets` and a person asking to join `accounting_user` at Acme
file the same AccessRequests ticket and meet the same admin card. The
human entry point is "Request access" on the Groups page; the approvals
page serves the admins; the tickets kind filter and the plugins page
both reach it.

<!-- Repo-side source for the server page garnish/pages/access-requests.md.
     Edit HERE and push with kbupload. -->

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

One table for both origins (human and plugin), scoped by what the caller
can see. The columns are Request (the plugin, or the person asking), Asks
for ("6 permissions", "Join editor") and State, then the row's actions. The
state picker starts on Open; Approved, Denied and All are a pick away. The
plugins page opens the table in a dialog it declares.

A plugin's row has **Review**, and clicking the row does the same: it opens
that plugin's permissions, each decided on its own — the dialog the plugin's
Access tab opens ([plugins](plugins.md)). The request closes when none of its
permissions waits.

A person's open row has **Approve** and a `⋮` menu with **Deny…** and **Details**. A
finished row has Details only, where its comments are. Every action opens
the approval card in a dialog (`AccessRequestCard.Ask`); nothing is granted
by the click in the row. The card lists what is asked and offers only that
decision:

- role request: Approve, which adds the membership;
- plugin request (from the tickets detail): Approve, which grants every
  waiting permission to the plugin's own role, `plugin:<name>`. Nobody picks a role: the server accepts no other,
  and `Client.ApprovePlugin` finds it;
- a person's request for permissions: Add to role (a picker of that group's
  roles, exception roles excluded, then the card says who else holds the
  role before the admin confirms) or Create exception role;
- Deny asks for a reason, written as a ticket comment. Denied writes
  nothing for a person: no membership, no grant, no role. For a plugin it
  denies each waiting permission, so the plugin does not ask again.

The buttons appear once the request's comments have loaded, so a deny-rule
warning is on screen before anyone can approve. After a decision the dialog
closes and the table reads the list again. A refusal stays in the dialog, in
the server's words, with the button still there.

The tickets detail shows the same card with every decision the request
allows. The card never offers a mode the server would reject for that
request's shape and origin, and a finished request offers none.

## Roles and exceptions (Settings roles tree, Groups page)

Roles show their `template` origin; exception roles (`origin` set) list
separately under the group with the request they came from and their
single member. "Fold into…" extends a chosen role with the exception's
rules, moves the membership, and deletes the exception role — confirmed
against the target role's member count. A Fold button with no target
roles is hidden, not disabled.
