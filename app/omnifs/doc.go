// Package omnifs holds the files.FS backends over omni: UploadsFS (the
// B2-backed `file Files` block) and GitDraftFS (the git plugin's
// versioned drafts). They are transport, not UI — pages/ constructs them,
// widgets/file_browser.go mounts them through FileSource — and neither
// omnifs nor its callers paint with them.
//
// **invariant:** omnifs never imports widgets or cards; it imports the
// server client, glimmer's files abstraction, and the standard library
// only.
package omnifs
