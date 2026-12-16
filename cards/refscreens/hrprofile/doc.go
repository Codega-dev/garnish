// Package hrprofile is a reference screen: an employee profile page (top nav
// bar with a search box that filters the direct reports, a coloured header band
// with a large avatar and the name, a tab strip, a left info rail, a Job tab of
// sectioned history tables and a Time Off tab of balance, upcoming and history
// tables) composed only from
// catalog widgets in a designer-owned .glimmer.go. It exists to find gaps in
// glimmer; it is not routed into the app.
//
// **invariant:** the page's widget tree is declared entirely in
// hrprofile.glimmer.go Build(); this package composes nothing by hand and
// paints nothing (no Draw override, no render.Draw* call).
// **invariant:** every list and table reads in-memory rows
// through a func() inputs.DataSource (or data.PagedSource) on the receiver, so
// the page renders with realistic data headless and offline.
package hrprofile
