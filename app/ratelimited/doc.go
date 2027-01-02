// Package ratelimited records that the server is refusing this person's
// requests (HTTP 429), so the shell can say so. Every client that reads a 429
// calls Refused; the game loop polls Until each frame, as it does
// authstate.Failed.
//
// **invariant:** every 429 is recorded, also one the client waits out and
// sends again. A page that waits without a word looks empty or broken.
package ratelimited
