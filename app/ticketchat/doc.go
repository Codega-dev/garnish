// Package ticketchat binds a glimmer Chat to an omni ticket thread: the
// ticket's title and description render as the opening message and its
// ticketComments rows stream in as the conversation, live over the same
// GraphQL subscription plumbing the tables use. Each comment's role, tool
// and approval facts come from TicketCommentTurns when it has a row there,
// else from commentDetails (which always carries action, brief and filed);
// a streaming turn's draftBody is the live text until the body is written.
//
// **invariant:** every message a TicketChatSource serves carries the
// server row's id (or the synthetic ticket header id) — ChatMessage.ID is
// always populated, never minted locally, so a bound Chat tracks rows
// across re-pages by ID.
// **invariant:** a comment with an empty body and no live draft text is not
// served and not marked delivered, so it appears once its turn streams.
package ticketchat
