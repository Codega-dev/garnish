// Package checkout locates the garnish and glimmer checkouts by the module
// path each go.mod declares.
//
// **invariant:** Roots only returns directories whose go.mod declares the
// expected module path — a directory is never accepted as a checkout merely
// because it is the nearest go.mod.
package checkout
