// Package paydash is a reference screen: a payments dashboard home (account
// top bar with a test-mode switch, a "Today" block with a gross-volume chart,
// and a grid of metric cards with a comparison box) plus a Payments list page
// (status cards that filter the table, a Create payment button, a data-bound
// payments table and a paging footer). Both pages are composed only from catalog widgets in
// designer-owned .glimmer.go files; the package is not routed into the app.
//
// **invariant:** each page's widget tree is declared entirely in its
// .glimmer.go Build(); this package composes nothing by hand and paints
// nothing (no Draw override, no render.Draw* call).
// **invariant:** every list, table and chart reads in-memory sample data
// (series generated deterministically, rows from slices), so both pages
// render with realistic volume headless and offline.
package paydash
