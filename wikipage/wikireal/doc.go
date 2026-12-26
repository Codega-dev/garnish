// Package wikireal finds the real omni server that cmd/wiki-e2e holds for the
// tests built with the tag wikireal, and does for them what a client cannot: stop
// and start the server, sign somebody in again, read the wiki's repository. Without
// a server those tests skip. Another application on wikipage tests itself with it too.
//
// **invariant:** used by tests only.
package wikireal
