// Package chatbackend adapts garnish's GraphQL client to omni's
// omnichat package: it makes the shared *gql.Client (and the existing
// upload to the files folder "chat") an omnichat.Transport, and it
// keeps the chat-plugin read that belongs to garnish rather than omni
// — the plugin registration row (FetchPluginStatus). The turn loop
// itself lives in glimmer's llmchat and omni's omnichat; nothing here
// runs a turn.
//
// **invariant:** every effect runs as the signed-in person — the
// Transport carries the *gql.Client's credential, and nothing here
// escalates.
package chatbackend
