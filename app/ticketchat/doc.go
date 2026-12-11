// Package ticketchat binds a glimmer Chat to an omni ticket thread: the
// ticket's title and description render as the opening message and its
// ticketComments rows stream in as the conversation, live over the same
// GraphQL subscription plumbing the tables use.
//
// **invariant:** every message a TicketChatSource serves carries the
// server row's id (or the synthetic ticket header id) — ChatMessage.ID is
// always populated, never minted locally, so a bound Chat tracks rows
// across re-pages by ID.
package ticketchat
