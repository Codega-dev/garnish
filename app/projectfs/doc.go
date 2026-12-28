// Package projectfs is the Go side of the browser build's file system,
// web/projectfs.js: the page's script that makes the os package work there, over a
// tree in memory that IndexedDB keeps.
//
//   - /home is HOME: session and settings files. It is there when main starts.
//   - [Root] is a person's copy of the server's repository. It is empty and refuses
//     changes (EROFS) until [Mount].
//   - /tmp is memory only, and so is the user's cache folder.
//
// Nothing else can be written. Files in these folders are read and written with os and
// path/filepath, in js.FuncOf callbacks and on the UI goroutine too, for no os call
// waits there. There are no links, permissions are kept but not enforced, and names
// are case-sensitive.
//
// A change is in memory at once, and in IndexedDB a moment later ([Pending], [Flush]).
// A page that goes away in between may lose it. What is
// stored is always the files as they were at one moment, so a file never gets ahead of
// another one that was written before it. Every change to a file gives it a later
// modification time.
//
// On native builds, and in a page without the script, [Supported] is false and there
// is no [Root].
//
// **invariant:** only one tab has a person's repository ([ErrOtherTab]).
//
// **invariant:** a change that the browser would not store is not forgotten: [Pending]
// stays true and [LastError] says why, until trying again succeeds.
package projectfs
