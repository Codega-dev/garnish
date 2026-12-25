package docpage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

// Options are the hooks a host sets on a Page before Wire. Every field is
// optional.
//
// **invariant:** the zero value adds nothing: one explorer root, only the file
// types docpage opens itself (.md, .docx, .rtxt, everything else as plain
// text), channels named by path, and comments that live as long as their tab.
type Options struct {
	// ExtraRoots returns explorer roots to list after the backend's own root.
	// It runs again on Rebind, with the new root.
	ExtraRoots func(root string) []files.Root
	// Openers builds the tab for a file extension (lower case, with the dot).
	// An entry replaces docpage's own handling of that extension.
	Openers map[string]Opener
	// CollabChannel names the relay channel a document co-edits on. Nil, or an
	// empty answer, means "doc." and the path. When one path can name several
	// documents (a draft and the published page), put what tells them apart in
	// the channel, and give the page a backend that reads that same document.
	CollabChannel func(path string) string
	// Reviews stores the comments and suggestions on markdown documents. Nil
	// keeps them in the tab, and they are gone when it closes.
	Reviews ReviewStore
	// ConfigureMarkdown runs for each markdown file as it opens, before the
	// text is parsed.
	ConfigureMarkdown func(MarkdownSetup)
	// OnActivePath runs when another tab comes to the front, with its path; ""
	// means no tab is open.
	OnActivePath func(path string)
}

// MarkdownSetup is one markdown editor as it opens. The page has already set
// its defaults, so a hook changes only what it wants different.
type MarkdownSetup struct {
	Path string
	// Flavor parses the text once the hook returns. Set Links for link
	// suggestions, FrontMatter to read a metadata block, IconLookup for icons.
	Flavor *editors.MarkdownFlavor
	// Editor holds no document yet. Add validators here, or replace
	// OnInsertImage, which stores pasted images on the local disk.
	Editor *editors.Editor
	// Meta is the front-matter panel above the text, hidden. To use it, set
	// Flavor.FrontMatter, give it a schema and call SetVisible(true); the page
	// binds it to the editor.
	Meta *editors.MetaPanel
}

// Opener builds the tab for one file: the widget the tab shows, and the editor
// in it. id is the tab's widget id, for the pane it builds; src is the file's
// text. It loads src into the editor and then calls p.Adopt. A panic becomes an
// open error.
type Opener func(p *Page, id, path, src string) (core.Widget, *editors.Editor)
