// Package issuetracker is a reference screen: a Jira-style issue detail page
// (top app bar, project sidebar, breadcrumbs, editable title, action row, a
// two-column body with description, child issues and activity tabs, and a
// collapsible Details panel) composed only from catalog widgets in a
// designer-owned .glimmer.go. It is the gap-finding exercise for glimmer, not
// routed into the app.
//
// **invariant:** the page's widget tree is declared entirely in
// issue_detail.glimmer.go Build(); this package composes nothing by hand and
// paints nothing (no Draw override, no render.Draw* call).
// **invariant:** every list, table, thread and feed reads from an in-memory
// *Source method on IssueDetail, so the page renders with realistic rows
// headless and offline.
// **invariant:** every button on the page does something: it has a wire in the
// glimmer file's Wires section, or a menu whose rows carry handlers.
package issuetracker
