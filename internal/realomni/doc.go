// Package realomni runs a real omni server for garnish's end-to-end commands
// (cmd/wiki-e2e, cmd/project-e2e). One of omni's own end-to-end tests sets a server up
// from nothing, with its plugins, a repository and people of every role, and holds it;
// this package builds that test, starts it, says where its details are, and ends it.
//
// **invariant:** nothing is left behind, whatever happens. omni's test ends when it is
// told to, or when this program is gone, and its janitor then removes its processes,
// databases and files.
// **invariant:** omni's checkout is only read. A test that omni does not have is laid
// over it for the build (Test.Overlay).
package realomni
