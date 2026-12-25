// Package discussion binds glimmer's inputs.Discussion to garnish's data. This
// package holds the editor-backed source for a document's margin comments; the
// omni-backed source for a ticket's thread is package ticketsource. The widget
// knows neither host; these sources translate.
//
// **invariant:** this package reaches no designer package (the document model,
// the widget catalog); see the closure test in conformance.
package discussion
