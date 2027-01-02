package wikipage

import (
	"example.com/garnish/app/collab"
	"example.com/garnish/app/notify"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/nav"
)

// Binding is the server a Page shows and who is signed in to it.
type Binding struct {
	// Endpoint is the server's GraphQL URL ("https://omni.example/query").
	Endpoint string
	Token    string
	Viewer   Viewer
	// Relay carries co-editing. Nil means drafts are edited alone. In a wiki of several
	// repositories it has to be a collab.GroupRelay, as gqlrelay's is: any other would
	// send in no repository's group, so there drafts are edited alone too.
	Relay collab.Relay
}

// Viewer is the signed-in person, as the server knows them (app/viewer). An
// empty ID means nobody is known yet: comments then cannot be written, and
// nothing is attributed to anyone else instead.
type Viewer struct {
	ID   string
	Name string
}

// Options are what a host sets once, before Wire. Every field is optional.
type Options struct {
	// Notify shows the page's passing messages.
	Notify notify.Func
	// ChatPanel builds the panel of the "Ask the wiki" drawer, the first time it
	// is opened, and again after another person signed in. Nil hides the button.
	// OfferChat changes it later.
	ChatPanel func() core.Widget
	// OwnChatButton says that the host has a button of its own for the drawer, which
	// calls ToggleChat: the page shows none.
	OwnChatButton bool
	// Routes gives every page an address. Nil means pages have none.
	Routes *Routes
	// ServedView draws the plugin's screen of a draft's signatures (kind "signatures")
	// from its glimmer source. Nil, or an error, shows wikipage's own, which has the same
	// fields and buttons. The plugin's other screens are pages that wikipage shows itself.
	ServedView func(kind, source string, commands map[string]func()) (ServedView, error)
	// SigningProof has the person sign in again and answers the proof
	// (POST /auth/sign/... on the server; signin.Prove does it). It is called each
	// time they press Sign, and the proof is used for that one call. The error is
	// for the person: it follows "Nothing was signed: ". cancel gives up waiting,
	// for the button that lets them. Nil leaves Sign disabled.
	SigningProof func(done func(proof string, err error)) (cancel func())
	// App names the application, in lower case: what a person chose is kept under it
	// (app/userstore). "" is "garnish".
	App string
	// SaveFile stores a file the person asked for. Nil asks for the folder on the
	// desktop and downloads it in the browser (app/savefile).
	SaveFile func(name string, data []byte, done func(error))
	// AsSite has published pages read as on a web site, for an application whose people
	// read more than they write: one page at a time, without tabs, and above it buttons
	// for its PDF, its history and Edit, with the page's owner (from its settings) for
	// people who may edit. What belongs to a draft, its name, its state and the problems
	// of a page, shows once a draft is open, and so do the tabs. Set it before Wire.
	AsSite bool
	// ConfigureExplorer and ConfigureMarkdown are docpage's hooks. They run after the
	// page's own, for the look of the list of pages and of a page's editor: a host
	// applies a variant there (catalog.ApplyVariant). What the page has set to work with
	// the wiki must stay.
	ConfigureExplorer func(*files.FileExplorer)
	ConfigureMarkdown func(docpage.MarkdownSetup)
	// Labels are words of the page, as docpage has them. An empty one keeps the wiki's.
	Labels docpage.Labels
}

// ServedView is a mounted screen: its widget, which SetRow fills.
type ServedView interface {
	core.Widget
	SetRow(row map[string]any)
}

// Routes says where the wiki's pages are among the application's addresses.
type Routes struct {
	// Prefix is the first part of every page's address: with "wiki" the page
	// /guides/setup.md is "#/wiki/guides/setup/". With "" the wiki owns every
	// address ("#/guides/setup/"), which is for an application that is only a
	// wiki; Router is not used then.
	Prefix string
	// Router is the application's router. The page registers Prefix on it and
	// leaves every other address alone. Required with a Prefix. The page must be
	// in one of the router's pages to have its address shown.
	Router *nav.Router
	// Raise brings the wiki to the front when an address opens a page of it.
	Raise func()
}
