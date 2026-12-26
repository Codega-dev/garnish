// Package signin has a person sign in to an omni server through one of its sign-in
// connections (app/server/authconn lists them): Start hands the application the key
// that the server made for them, and Prove a signing proof, which says that somebody
// already signed in was there just now.
//
// Natively the system's browser does it and answers to a listener on 127.0.0.1. In
// the browser the server sends the tab, or a window opened for it, back to the
// page with the answer in the address's fragment, which no server sees. The page's
// own script takes it from there before the application starts, and only when this
// tab began the sign-in.
//
// For a key, Start leaves AttemptKey in the tab's sessionStorage. For a proof, Prove
// opens a window with ProofAttemptKey in its sessionStorage. When that window comes
// back, the script takes signing_proof or signing_error from the fragment and gives
// {proof, error} to the BroadcastChannel whose name is the value under that key. The
// waiting page answers once it has it, and the window can close. No answer means that
// nobody waits any more. The name is made for each attempt and only the two windows
// know it.
//
// **invariant:** no key and no proof is ever in an address that a server sees or that
// stays in the browser's history, except the one request to the listener on 127.0.0.1.
//
// **invariant:** a proof is handed to the caller of Prove once and is kept nowhere: it
// is in no storage, message, error or log. One that this Prove did not ask for is not
// taken.
package signin
