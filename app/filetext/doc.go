// Package filetext converts between the bytes of a text file and the text an
// editor holds of it. They differ in how the file ends: a markdown editor's
// text stops at the last word, and the file's final newline is nobody's edit.
//
// **invariant:** this is the only place that knows the difference. Whoever
// reads a file into an editor, writes one from it, or compares the two goes
// through Split, Join or Holds.
package filetext
