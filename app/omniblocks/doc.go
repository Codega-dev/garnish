// Package omniblocks renders "omni-table" fenced code blocks as live widget
// embeds inside garnish editors: a generic Dataset-bound table (the standard
// data-connect table), flat by default and nested when the block carries a
// `hierarchy: <parentField>` key (a self-referential tree — this is how the
// requirements table is rendered). Register() installs the fence-embed builder;
// everything else hangs off the parsed omnitable.Block.
//
// **invariant:** every async server response is marshalled onto the UI
// goroutine through pluginClient's pending queue before it touches a widget.
package omniblocks
