// Package chatpanel is a chat with the server's assistant as a panel that any
// application can show: Tabbed keeps conversations as tabs, Panel is one conversation
// through omni's omnichat and glimmer's llmchat, and Wiki is the two set up to answer from the wiki. The
// assistant runs in this program as the person signed in, so it reads and does what they
// may and no more.
//
// garnish's own chats are Tabbed around its TicketChatPanel (package cards), which adds
// what only garnish has: the tickets a conversation files, the choice of a model and the
// development harness.
//
// **invariant:** nothing here reaches a package of the designer.
// **invariant:** the server and the key are asked for before every question. After
// another sign-in a conversation goes on with the new key.
package chatpanel
