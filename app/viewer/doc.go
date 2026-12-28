// Package viewer performs the single lookup of the signed-in user's id from
// `{ viewer { id } }`, and of their name, shared by every garnish site that attributes a write
// or shows who is signed in.
//
// **invariant:** the returned id is always the server's viewer, never a user
// picked from a list; a null viewer gives an error or an empty id, never
// another user's id.
package viewer
