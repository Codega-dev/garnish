// Package mailinbox is a reference screen: a dense webmail inbox with a
// folder and label rail whose rows filter the list, a toolbar with select-all
// and bulk actions, category tabs, a message list beside an open reading pane,
// and a compose window that replies, forwards and sends, composed only from
// catalog widgets in a
// designer-owned .glimmer.go. It is a gap-finding exercise, not routed into
// the app.
//
// **invariant:** the page's widget tree is declared entirely in
// mailinbox.glimmer.go Build(); this package composes nothing by hand and
// paints nothing (no Draw override, no render.Draw* call).
// **invariant:** the message list, the navigation lists and the open message
// read only the in-memory sample slices in mailinbox.go, so the page renders
// with realistic rows headless and offline.
package mailinbox
