// Package access holds the Access page's model logic: the group-tree
// reach rules (a role held in a group reaches that group and every group
// beneath it), the membership split into people here and people reaching
// from above, and the GraphQL client that reads groups, memberships,
// users, group roles and deny rules and removes one membership, and
// the /access/add-people client that asks the server to add people.
//
// **invariant:** the reach rules are pure path arithmetic over the groups
// list — no caller mutation, no server state — and the client is the only
// part that talks to omni; a refusal comes back as an error whose text is
// the server's own reason.
package access
