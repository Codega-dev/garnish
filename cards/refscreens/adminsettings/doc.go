// Package adminsettings is a reference screen pair: an organisation settings
// page (grouped settings navigation, titled sections with label-plus-help
// rows, a danger zone with a type-to-confirm dialog) and a members page (a
// searchable, filterable, paginated members table with inline role dropdowns,
// a bulk action bar, an invite dialog, an empty state and a toast). Both are
// composed only from catalog widgets in designer-owned .glimmer.go files. It
// is a gap-finding exercise; it is not routed into the app.
//
// **invariant:** each page's widget tree is declared entirely in its
// .glimmer.go Build(); this package composes nothing by hand and paints
// nothing (no Draw override, no render.Draw* call).
// **invariant:** MembersSource is the only data the members table reads — an
// in-memory slice source, so the page renders with realistic rows headless
// and offline.
package adminsettings
