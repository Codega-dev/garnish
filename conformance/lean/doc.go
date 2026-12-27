// Package lean checks that a program or package on garnish's packages does not link
// the designer: one careless import would bring all of it into the binary. garnish's
// conformance tests use it for the packages other applications import, and such an
// application can use it for itself.
//
// **invariant:** used by tests only.
package lean
