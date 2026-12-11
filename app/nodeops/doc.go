// Package nodeops holds pure document-node operations over models.NodeJSON
// (plus the two live-container interfaces) shared by the canvas, the
// inspector, the option collections, the materializer and the pages.
//
// **invariant:** nothing in nodeops holds widget state and nodeops never
// imports widgets or cards — it imports app/models and glimmer only — so
// both widget layers can depend on it without forming an import cycle.
package nodeops
