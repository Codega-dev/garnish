// Package datasetio serialises a models.Dataset to and from the package-level
// `var <Name>Dataset = models.Dataset{…}` declaration that persists it in a
// page's sibling .go file. It is the Dataset analogue of gowrite/goread for
// the widget tree: Emit produces the var source, Parse recovers every Dataset
// var from a file, and the two round-trip identically.
//
// The Dataset.Op is reconstructed through the ops registry (no reflection):
// Emit writes `ops.<TypeName>{}`, Parse looks the type name back up via
// ops.NewListQuery.
//
// **invariant:** Parse(Emit(ds)) reproduces ds — Name, Op (by QueryField),
// Filter (kind/source/field/empty-policy per ref), OrderBy, Refresh, and the
// Aggregate spec all survive the round trip.
package datasetio
