// Package signin has a person sign in to an omni server through one of its sign-in
// connections (app/server/authconn lists them) and hands the application the key
// that the server made for them.
//
// Natively the system's browser does it and answers to a listener on 127.0.0.1. In
// the browser the server sends the tab, or a window opened for it, back to the
// page with the key in the address's fragment, which no server sees. The page's own
// script takes it from there before the application starts, and only when this tab
// began the sign-in: Start leaves AttemptKey in its sessionStorage.
//
// **invariant:** no key is ever in an address that a server sees or that stays in
// the browser's history, except the one request to the listener on 127.0.0.1.
package signin
