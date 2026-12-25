// Package wstest is the server side of graphql-transport-ws for tests: it
// accepts subscriptions, answers pings, sends events when told to, and drops
// its connections on demand. It shares no code with the client in
// app/server/gqlws, so a mistake there is not mirrored here.
//
// **invariant:** used by tests only.
package wstest
