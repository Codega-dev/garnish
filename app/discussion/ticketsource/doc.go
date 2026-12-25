// Package ticketsource is the omni-backed inputs.DiscussionSource for one
// ticket's thread: notes, customer email and anchored design comments. It sits
// apart from package discussion because it reads through app/server/gqlsource,
// which brings in the document model and the widget catalog; a document editor
// that only wants margin comments must not pull those in.
//
// **invariant:** the thread shown is always one read of the server; nothing
// here edits a comment.
package ticketsource
