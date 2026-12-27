// Package heldedits stores what people had not saved when a web page's sign-in ended, until
// each of them signs in again. The browser's localStorage has it: a value is stored when Set
// returns, so the page can go at once, and all tabs see the same.
//
// **invariant:** what is stored for one person is never given for another.
package heldedits
