package docpage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

// Options are the hooks a host sets on a Page before Wire. Every field is
// optional.
//
// **invariant:** the zero value adds nothing: one explorer root, and only the
// file types docpage opens itself (.md, .docx, .rtxt, everything else as plain
// text).
type Options struct {
	// ExtraRoots returns explorer roots to list after the backend's own root.
	// It runs again on Rebind, with the new root.
	ExtraRoots func(root string) []files.Root
	// Openers builds the tab for a file extension (lower case, with the dot).
	// An entry replaces docpage's own handling of that extension.
	Openers map[string]Opener
}

// Opener builds the tab for one file: the widget the tab shows, and the editor
// in it. id is the tab's widget id, for the pane it builds; src is the file's
// text. It loads src into the editor and then calls p.Adopt. A panic becomes an
// open error.
type Opener func(p *Page, id, path, src string) (core.Widget, *editors.Editor)
