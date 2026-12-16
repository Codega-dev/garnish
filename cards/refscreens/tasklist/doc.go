// Package tasklist is a reference screen: a project-management task LIST view
// (collapsible workspace sidebar tree, toolbar, four collapsible
// status groups of dense task rows with subtasks, and a bulk-action bar)
// composed only from catalog widgets in a designer-owned .glimmer.go. It is a
// gap-finding exercise; it is not routed into the app.
//
// **invariant:** the page's widget tree is declared entirely in
// tasklist.glimmer.go Build(); this package composes nothing by hand and paints
// nothing (no Draw override, no render.Draw* call).
// **invariant:** every task row and every sidebar row comes from an in-memory
// slice source, so the page renders with realistic rows headless and offline.
// **invariant:** every button on the page does something: it has a wire in the
// glimmer file's Wires section, or it is a checkable toggle.
package tasklist
