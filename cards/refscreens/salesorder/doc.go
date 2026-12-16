// Package salesorder is a reference screen: a dense ERP sales-order
// transaction form in edit mode (global header, mega-menu bar, record title
// with status chip, action rows, field groups, a summary box, and subtabs
// whose Items tab is an editable line-item grid). It is composed only from
// catalog widgets in a designer-owned .glimmer.go and is not routed into the
// app; it exists to find what glimmer cannot yet express.
//
// **invariant:** the page's widget tree is declared entirely in
// sales_order.glimmer.go Build(); this package composes nothing by hand and
// paints nothing (no Draw override, no render.Draw* call).
// **invariant:** the line-item grid reads and writes one in-memory slice
// (lineBook); every total on the page is recomputed from that slice after each
// edit, so the Summary box and the grid footer never disagree with the rows.
package salesorder
