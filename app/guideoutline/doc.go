// Package guideoutline reads the text of a guide file into an outline that can
// be edited and written back.
//
// A guide line is a section ("#" to "######", then a space and a name), a page
// path, "$" and the path of a section's intro page, a path ending in .manifest
// that names another guide, a "//" comment or blank. Spaces around a line do
// not count.
//
// Text that parses is written back byte for byte: a node keeps its own line
// until an edit changes it, comment and blank lines stay with the node below
// them, and the line ending and any missing final newline are remembered.
//
// The text format decides two rules that every edit keeps. Pages and guides
// come before sub-sections, since a line after a sub-section belongs to it. A
// section placed somewhere new takes the level below its parent.
//
// **invariant:** an outline always writes text that reads back as the same
// outline, and text that was not edited is written as it was read.
package guideoutline
