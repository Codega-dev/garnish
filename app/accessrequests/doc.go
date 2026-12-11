// Package accessrequests is the typed client for the human access-request
// flow: a user with no role in a group asks to join one of its roles (or
// names the grants they need when no role fits), and an admin approves or
// denies through the same card that serves plugin requests.
//
// The GraphQL half reads and files AccessRequests tickets (the
// accessrequests kind: exactly one of group_role_id and grants is set,
// origin human or plugin); the REST half drives the approval endpoints
// POST /accessrequests/approve|deny and the module endpoint
// POST /plugins/enable. Folding an exception role back into a regular
// role is client-side GraphQL (copy the rules, move the membership,
// delete the exception) since the server exposes no fold endpoint.
//
// **invariant:** every approval goes through ModesFor/ValidateTransition
// first, so the UI can never offer a mode the server would reject for
// that request's shape and origin.
package accessrequests
