// Package pages holds garnish's routed full views and dialogs. Every
// .glimmer.go file in this directory defines a `func (recv *<Name>) Build()`
// method that installs the page's widget tree onto the receiver; a sibling
// .go file holds the struct and its New<Name>() constructor. Slot widgets
// are populated at runtime.
//
// A page owns its viewport, fetching, and commands. A page's helpers
// (*_helpers.go, wizard shells, pickers) live beside it. *_shot.go files
// are harness fixtures under the shots tag; bugs_shot.go is the runtime
// bug-shot embed.
//
// **invariant:** every exported page type is nil-tolerated on its
// designer-resolved controls — Build is designer-editable, so a renamed
// or deleted control degrades to a page that lacks that piece rather
// than panicking on a hot path.
package pages
