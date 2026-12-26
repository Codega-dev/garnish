// Package wikihost keeps a wikipage.Page bound to a server and to the person who is
// signed in there, for the application the page is in: it asks the server who a
// token is, keeps the person's tabs when they get a new token, starts afresh for
// anybody else, and says when the server takes the token no more.
//
// **invariant:** the page is bound to a person only when the server has said who
// the token is, never to a guess.
package wikihost
