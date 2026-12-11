// Package labelfeed reads label-adjudication tickets from the ticket store
// and sends decisions back, so a misfit filed by mci shows up on the
// designer's labels queue with everything needed to judge it.
//
// It is the bridge for the Labels kind the way bugfeed is the bridge for
// Bugs: mci files Labels tickets and drives them through an adjudication
// workflow, and garnish shows the queue. Without this package a label
// reaches a person only through the deprecated claimlet-review server.
//
// # Why Labels are not Bugs
//
// A Bug names a component, and garnish badges it on the widget that
// component names. A text pair (premise, hypothesis) names no component, so
// a Bug ticket for one is honestly unplaceable — no badge, no error, and
// the review reads as broken. Labels carry the pair as typed columns, so
// the ticket IS the evidence and needs no badge.
//
// # Visuals hierarchy: question first, context after
//
// A label is text-tier evidence by nature: no live widget can stage a
// premise, and no png captures one. Per the visuals rule (live widget >
// png > text), the text tier must ask the adjudicating question BEFORE
// quoting the context that answers it. Question() builds that question
// from the two rival labels; the premise and hypothesis below are the
// context, shown verbatim and in full. A view that shows the pair without
// the question, or the metadata without the pair, is not this queue.
//
// **invariant:** a write either reaches the ticket store or reports that it
// did not — this package never accepts a decision it cannot record.
package labelfeed
