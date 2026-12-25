// Package docpage is a page for editing a tree of documents: a file explorer
// beside editor tabs, a comment margin on prose tabs, and live co-editing. It
// needs a files.FS and nothing else from its host. garnish's Files page mounts
// it (pages/files.go), and another application can import it as it is.
//
// **invariant:** docpage reaches no designer package (pages, cards, widgets, the
// document model, the widget catalog and what reads or writes them); what
// belongs to one host arrives through Options. The closure test in conformance
// holds this.
package docpage
