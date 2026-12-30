// Package pickfile has a person choose a file of theirs, and reads it: with the browser's own
// dialog, or on the desktop with glimmer's over the disk.
//
// **invariant:** nothing is read but the one file that the person chose in the dialog of this
// Read, and nothing of one that is larger than Ask.Most.
// **invariant:** done runs at most once for a Read, on the UI goroutine, and not when the
// person chooses nothing.
package pickfile
