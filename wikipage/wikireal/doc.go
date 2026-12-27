// Package wikireal finds the real omni server that cmd/wiki-e2e holds for the
// tests built with the tag wikireal, and does for them what a client cannot: stop
// and start the server, sign somebody in again, read the wiki's repository. Without
// a server those tests skip. Another application on wikipage tests itself with it too.
//
// cmd/wiki-e2e writes a handoff file at <user cache dir>/garnish-wiki-e2e/server.json
// once the server is up, holding the path of the file with the server's details in
// "details" and the folder for pictures of the pages in "shots". Open reads it, and
// skips when it is absent; wiki-e2e removes it when it ends.
//
// **invariant:** used by tests only.
package wikireal
