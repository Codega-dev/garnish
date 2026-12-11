//go:build js

package main

// initClipboard is a no-op in the browser build; glimmer falls back to its
// in-process clipboard stub, which is sufficient for single-tab use.
// A future enhancement could wire navigator.clipboard via syscall/js.
func initClipboard() {}
