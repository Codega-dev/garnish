// Package orders is a reference screen: a small sales-orders page (toolbar
// row, a data-bound orders table, a side card of order fields and an activity
// list) composed only from catalog widgets in a designer-owned .glimmer.go. It is the exemplar the
// gap-finding reference screens copy; it is not routed into the app.
//
// **invariant:** the page's widget tree is declared entirely in
// orders.glimmer.go Build(); this package composes nothing by hand and paints
// nothing (no Draw override, no render.Draw* call).
// **invariant:** OrdersSource and ActivitySource are the only data the page
// reads — in-memory slice sources, so the page renders with realistic rows
// headless and offline. Neither builds a widget: rows carry text, and the
// widgets that show them are the ones Build declares.
package orders
