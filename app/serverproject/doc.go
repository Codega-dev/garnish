// Package serverproject lets the browser build open a project that is kept in the git
// repository of the server that served the page. It joins app/projectfs, the browser's
// file system, and app/projectsync, which keeps a folder level with a draft on the
// server: a [Host] holds the copy of the person who is signed in and the one project of
// it that is open. Its pages (pages/server_project.go) show what [Host.State] says.
//
// In the browser's folder [projectfs.Root], which is one person's:
//
//	projects.json      the projects this browser has had open, and the last one
//	<key>/<folder>     a project; <key> stands for the server and the project's folder
//	<key>.json         its state, app/projectsync's
//
// Each project has a <key> folder of its own, which stands for the repository's root,
// because files above the project's folder belong to it too and may be of another draft
// than those of the next project.
//
// Everything here is plain Go on seams ([Config]), so that the rules are tested on a
// disk; the browser itself is in browser_js.go.
//
// **invariant:** a person's copy is erased only when it holds nothing that the server
// lacks, or when the person said that it may go.
// **invariant:** no method that says it returns at once waits for the server or for the
// browser, so the UI may call it.
package serverproject
