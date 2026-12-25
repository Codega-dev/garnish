// Package chatprofiles declares the chat profiles a page picks at
// development time: which seat the model runs in, the system prompt,
// which of omni's tools are offered, whether the application's own
// actions are offered, and the step limit. A profile is data — a fixed
// table in Go — that the chat panel turns into an omnichat.Service; nothing
// here has user-interface code in it.
//
// Four profiles exist, in this order: "assistant" (today's ordinary
// chat, the default), "planning" (the designer's Chat tab: a strong
// model discusses a change and files a program of plans),
// "design-intake" (the Designs page's new-design chat: a strong model
// helps describe a UI design and files a Designs ticket) and "wiki"
// (the wiki page's chat: the default seat, no application actions, and
// only the wiki tools, so it answers questions about the wiki from the
// pages it found and nothing else).
//
// **invariant:** the table is fixed at compile time — profiles are not
// loaded from a file, a setting or the server, and none can be
// registered at run time.
// **invariant:** a profile names a tier, never a model id; the chat
// plugin's configuration says which model a tier runs.
// **invariant:** Get and All hand out copies, never the table itself,
// so a caller that edits a profile changes only its own copy.
package chatprofiles
