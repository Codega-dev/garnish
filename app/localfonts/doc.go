// Package localfonts reads the user's installed fonts through the
// browser's Local Font Access API (window.queryLocalFonts), when the
// browser offers it. Font bytes and family names never leave the
// client: they are not sent to a server, logged or written to storage.
//
// The browser calls sit behind the Backend interface so the loading
// rules are tested natively with a fake. Nothing blocks the UI
// goroutine: every method runs on the calling goroutine and callers
// invoke it from a background goroutine.
//
// **invariant:** font bytes and installed family names are held only in
// memory for the session; they are never sent to a server, logged or
// written to storage.
package localfonts
