// Package crmrecord is a reference screen: a CRM opportunity record page
// (global header, record highlights, a sales path, a tabbed details form, an
// activity feed and related-list cards), composed only from catalog widgets in
// a designer-owned .glimmer.go file. It exists to find what glimmer cannot yet
// express; it is not routed into the app. The calendar week view that used to
// sit beside it was removed: it can only be built from hand-sized blocks until
// glimmer has a time-grid widget, and that is not an idiomatic page.
//
// **invariant:** the page's widget tree is declared entirely in its
// .glimmer.go Build(); this package composes nothing by hand and paints
// nothing (no Draw override, no render.Draw* call).
// **invariant:** every list, feed and rail reads an in-memory slice source
// served by a func() DataSource method, so the page renders with realistic
// rows headless and offline.
package crmrecord
