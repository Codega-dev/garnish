package pages

import (
	"path/filepath"

	"example.com/garnish/app/collab/gqlrelay"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/omniblocks"
	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

// Files is garnish's Files page: the document page of package docpage over the
// omni Files store, plus what only garnish has. That is the Go editor and the
// GlimmerDoc editor with its live widgets (Openers), the glimmer checkout as a
// second explorer root in dev mode, live omni-table fences, and the commands
// it shares with the designer (files_commands.go).
//
// **invariant:** docs is the page Build mounted; Files keeps no editor state of
// its own.
type Files struct {
	*core.BaseWidget
	docs   *docpage.Page
	notify notify.Func
	token  string // the sign-in that the store was opened with
}

// newFilesDocs is the document page as files.glimmer.go declares it.
func newFilesDocs() *docpage.Page { return docpage.New() }

// NewFiles builds the Files page layout.
func NewFiles() *Files {
	f := &Files{BaseWidget: core.NewBaseWidget("files")}
	f.Build()
	for _, c := range f.Children() {
		if d, ok := c.(*docpage.Page); ok {
			f.docs = d
		}
	}
	// Table fences in a document open live rather than as code; registering
	// again is harmless (MainPage does it too).
	omniblocks.Register()
	f.docs.Options.ExtraRoots = glimmerFilesRoots
	f.docs.Options.Openers = map[string]docpage.Opener{
		".go":   f.openGoTab,
		".gdoc": openGlimmerDocTab,
	}
	return f
}

// Wire binds the page to the omni Files store of the current project and wires
// it. notifyFn is the shell's toast sink.
func (f *Files) Wire(notifyFn notify.Func) {
	f.notify = notifyFn
	f.docs.UseFS(f.serverFS(), "/")
	f.docs.Wire(notifyFn)
}

// RetargetServer rebinds the explorer to a fresh server Files store for the
// current project binding. Open editor tabs are left alone, so callers close
// them first (docpage.Page.CloseAllEditors) and only then retarget. The collab
// relay follows the new binding (closing editors already tore their sessions
// down).
func (f *Files) RetargetServer() { f.docs.Rebind(f.serverFS(), "/") }

// followSignIn has the page read and write as whoever is signed in now. A tab with unsaved
// text stays, and saves as them.
func (f *Files) followSignIn(token string) {
	if token == "" || token == f.token {
		return
	}
	if f.docs.HasUnsavedChanges() {
		f.RetargetServer()
		return
	}
	open := f.docs.OpenPaths()
	f.docs.CloseAllEditors() // they are live under the sign-in before
	f.RetargetServer()
	for _, path := range open {
		f.docs.OpenPath(path)
	}
}

// serverFS returns the Files store of the current project binding and points
// live sync at the same endpoint. A configured-but-unreachable server degrades
// each session to local-only at open (bounded resolution), never wedging.
func (f *Files) serverFS() files.FS {
	client := gql.ClientFromAppSettings()
	f.token = client.APIKey
	f.docs.UseCollab(&gqlrelay.Relay{Exec: client, Endpoint: client.Endpoint, APIKey: client.APIKey}, client)
	return omnifs.NewFilesFS(client)
}

// glimmerFilesRoots is the glimmer package subtree of the local checkout, shown
// beside the project in dev mode when the backend serves local paths (a real
// root, not the "/" server sentinel), so its .glimmer.go files can be edited
// here too (one layer: the packages, not checkout-over-package).
func glimmerFilesRoots(root string) []files.Root {
	if !cards.DevEditGlimmerVariants || root == "/" {
		return nil
	}
	pkgDir, moduleDir, ok := glimmerExplorerRoot()
	if !ok {
		return nil
	}
	if clean := filepath.Clean(root); pkgDir == clean || moduleDir == clean {
		return nil
	}
	return []files.Root{{Path: pkgDir, Label: "glimmer"}}
}

// openGoTab is the docpage.Opener for .go files: the Go flavor (goFlavor, per
// build) under a toolbar. .glimmer.go documents open here as the Go they are.
func (f *Files) openGoTab(p *docpage.Page, id, path, src string) (core.Widget, *editors.Editor) {
	flavor := f.goFlavor()
	pane := docpage.NewEditorTabPane(id)
	ed := pane.Editor()
	ed.SetFlavor(flavor)
	flavor.RegisterValidators(ed)
	doc := flavor.Parse(src)
	ed.Doc = doc
	if l, ok := ed.OpLog.(*editors.LocalOpLog); ok {
		l.SetDoc(doc)
	}
	first := editors.FirstPosition(doc)
	ed.Selection = editors.Range{Anchor: first, Focus: first}
	p.Adopt(path, ed, pane.Toolbar())
	return pane, ed
}
