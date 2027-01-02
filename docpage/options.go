package docpage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// Options are the hooks a host sets on a Page before Wire. Every field is
// optional.
//
// **invariant:** the zero value adds nothing: one explorer root, only the file
// types docpage opens itself (.md, .docx, .rtxt, .ss, everything else as
// plain text), channels named by path, and comments that live as long as their tab.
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
	// the channel, and give the page a backend that reads that same document. The
	// protocol's version goes behind the name (collab.ChannelName), so a grant must be
	// for what a name starts with.
	CollabChannel func(path string) string
	// OnReviewStatus runs when Page.ReviewStatus may have changed: a comment or
	// suggestion waits to be stored, is stored, or could not be.
	OnReviewStatus func()
	// ConfigureMarkdown runs for each markdown file as it opens, before the
	// text is parsed.
	ConfigureMarkdown func(MarkdownSetup)
	// OnLink opens a link that is clicked in the text of the markdown file at path. Nil
	// leaves links alone. A deck has a hook of its own (DeckSetup.OnLink).
	OnLink func(path string, t core.LinkTarget)
	// ConfigureDeck runs for each deck of slides (.ss) as it opens, before its text is
	// read.
	ConfigureDeck func(*DeckSetup)
	// OnNewSlides starts a new deck of slides. With it the explorer has a button for that
	// while the page may be edited; without it there is none.
	OnNewSlides func()
	// OnActivePath runs when another tab comes to the front, with its path; ""
	// means no tab is open.
	OnActivePath func(path string)
	// OnDirty runs when the text of path starts or stops differing from what is
	// saved.
	OnDirty func(path string)
	// BeforeSave runs on the UI goroutine just before the text of path is taken to be
	// saved, by one save or by a save of all. It may change the text.
	BeforeSave func(path string, ed *editors.Editor)
	// RowFile is the file that a row of the explorer opens, for a backend whose rows are
	// not the files they open; "" for none. Nil means the row's own path.
	RowFile func(e files.FileEntry) string
	// OnOpenError hears that a file could not be opened. True means the host
	// shows it; false, or nil, leaves it to the page's alert.
	OnOpenError func(path string, err error) bool
	// OnExplorerError hears that the explorer could not list a folder, or could not make,
	// move or delete a file. The error is the backend's. True means the host shows it;
	// false, or nil, leaves it to the page's alert.
	OnExplorerError func(err error) bool
	// Author answers the id of the signed-in person, who signs new comments and
	// co-edits under that id. While it answers "", nobody is known and comments
	// cannot be written; AuthorChanged tells the page to ask again. Nil signs
	// with the operating system's user, which is right only for local files.
	Author func() string
	// AuthorName is the name shown beside a comment for its author's id. Nil,
	// or an empty answer, shows the id.
	AuthorName func(id string) string
	// Mentions offers the people for an "@" in a comment (inputs.Discussion's
	// SetMentionSupplier). One who is picked is in the comment as "[@Name](user:<id>)".
	// Nil offers nobody, and an "@" is text.
	Mentions func(query string, deliver func([]inputs.MentionCandidate))
	// ConfigureExplorer runs each time the explorer is bound to a backend, after
	// its editing hooks are set, so a host can replace or clear them.
	ConfigureExplorer func(*files.FileExplorer)
	// TabTitle names a tab. Nil, or an empty answer, is the file's name.
	TabTitle func(path string) string
	// Labels replaces the page's own words.
	Labels Labels
}

// Labels are words of the page a host may replace. An empty one keeps the
// page's own.
type Labels struct {
	Explorer string // the heading above the explorer ("Files")
	Root     string // the explorer's root row (the root path)
	Prompt   string // what shows while no tab is open
}

// SavedPeeker is what a backend with save versions implements, so that checking
// a co-editor's save does not by itself make the saved version the base of the
// next write. adopt does that; the page calls it once the editor is known to
// hold what was read.
//
// **invariant:** done and adopt run on the UI goroutine; done runs once.
type SavedPeeker interface {
	PeekFile(path string, done func(data []byte, adopt func(), err error))
}

// MarkdownSetup is one markdown editor as it opens. The page has already set
// its defaults, so a hook changes only what it wants different.
type MarkdownSetup struct {
	Path string
	// Flavor parses the text once the hook returns. Set Links for link
	// suggestions, FrontMatter to read a metadata block, IconLookup for icons.
	Flavor *editors.MarkdownFlavor
	// Editor holds no document yet. Add validators here, or replace
	// OnInsertImage, which stores pasted images on the local disk. Its look is the
	// host's too: with the theme.EditorPage variant the document fills the pane,
	// which draws no mat and no frame around it then.
	Editor *editors.Editor
	// Meta is the front-matter panel above the text, hidden. To use it, set
	// Flavor.FrontMatter, give it a schema and call SetVisible(true); the page
	// binds it to the editor.
	Meta *editors.MetaPanel
	// Toolbar is the one above the text. Add commands of the host to its
	// PrefixCommands, and call Refresh when they change after the hook.
	Toolbar *editors.EditorToolbar
}

// Opener builds the tab for one file: the widget the tab shows, and the editor
// in it. id is the tab's widget id, for the pane it builds; src is the file's
// text. It loads src into the editor and then calls p.Adopt. A panic becomes an
// open error.
type Opener func(p *Page, id, path, src string) (core.Widget, *editors.Editor)
