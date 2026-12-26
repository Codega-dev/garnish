package cards

import (
	"path"
	"strings"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/filetext"
	"example.com/garnish/app/omnifs"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/editors/docx"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// FileBrowser is a project file_explorer_alert browser: a glimmer FileExplorer beside a
// TabView of editors, bound to a files.FS. Activating a file_explorer_alert in the tree
// reads it through the FS and opens it in a tab; Ctrl+S in an editor writes
// back through the FS. The widget is backend-agnostic — the same layout
// drives an in-memory MemFS (the designer-preview default), a local OSFS, or
// a server-backed HTTPFS — because every backend speaks the one files.FS
// protocol. Selecting which view (master vs. a draft overlay) means binding a
// different FS via SetFS; draft selection and publishing live outside this
// widget.
//
// Build() (in file_browser.glimmer.go) lays out the explorer | tabs split;
// NewFileBrowser locates those children and wires open/save behaviour.
//
// **invariant:** tabPaths is parallel to the TabView's destination tabs in
// order, so tabPaths[i] is the FS path backing tab i; both stay in lockstep
// across open (append) and close (OnTabClose removes the same index).
type FileBrowser struct {
	*core.BaseWidget

	explorer      *files.FileExplorer
	tabs          *inputs.TabView
	alert         *inputs.NotificationList
	fs            files.FS
	currentSource string
	tabPaths      []string
}

// NewFileBrowser builds the FileBrowser, wires its explorer/editor behaviour,
// and binds an in-memory demo project so the widget is usable standalone
// (notably in the designer preview). Real apps call SetFS to swap in a
// server- or disk-backed FS.
func NewFileBrowser() *FileBrowser {
	fb := newFileBrowser()
	fb.ConnectServer()
	return fb
}

// nameExplorerTooltips moves the FileExplorer toolbar's hover text onto the
// buttons' Tooltip field: glimmer attaches it as a child tip, which the
// button-rules sweep does not read, so an icon-only toolbar button would
// report no tooltip. The muted child keeps its (now empty) text — an empty
// tip paints nothing — while the Tooltip field owns the shown text, so only
// one tooltip ever shows.
//
// It walks Children, not FindByID: the explorer embeds a Tree whose
// AllChildren omits the toolbar buttons, and FindByID prefers AllChildren.
func nameExplorerTooltips(explorer *files.FileExplorer) {
	if explorer == nil {
		return
	}
	for _, ch := range explorer.Children() {
		b, ok := ch.(*inputs.Button)
		if !ok || b == nil {
			continue
		}
		var tip string
		switch b.ID() {
		case explorer.ID() + ".addFile":
			tip = "New file"
		case explorer.ID() + ".addFolder":
			tip = "New folder"
		default:
			continue
		}
		for _, gc := range b.Children() {
			if tt, ok := gc.(*inputs.ToolTip); ok {
				tt.Text = ""
			}
		}
		b.SetTooltip(tip)
	}
}

// newFileBrowser builds the widget and wires its children but binds no FS, so
// tests (and offline construction) can install their own backend without the
// network call ConnectServer makes.
func newFileBrowser() *FileBrowser {
	fb := &FileBrowser{BaseWidget: core.NewBaseWidget("fileBrowser")}
	fb.Build()
	fb.explorer, _ = firstDescendant[*files.FileExplorer](fb)
	fb.tabs, _ = firstDescendant[*inputs.TabView](fb)
	fb.alert, _ = firstDescendant[*inputs.NotificationList](fb)
	nameExplorerTooltips(fb.explorer)
	if fb.alert != nil {
		// No dead controls: the error banner only appears on an FS failure.
		fb.alert.Hide()
	}
	fb.wire()
	return fb
}

// ConnectServer binds the browser to the configured omni Files store (B2). When
// no server URL is set it falls back to the in-memory demo. Equivalent to
// SetSource(SourceOmniFiles); kept as the zero-config entry NewFileBrowser calls.
func (fb *FileBrowser) ConnectServer() {
	if appsettings.Load().ServerURL == "" {
		fb.SetSource(SourceDemo)
		return
	}
	fb.SetSource(SourceOmniFiles)
}

// SetSource is the exported "swap the source / repo" handler: it rebinds the
// browser to a registered file source by name (see SourceNames /
// FileSourceNames). Wire it to a dropdown so the user can switch between the
// omni Files store, the git repo, local disk, etc.
func (fb *FileBrowser) SetSource(name string) {
	fsys, root, ok := NewFileSource(name)
	if !ok {
		return
	}
	fb.currentSource = name
	fb.bindFS(fsys, root)
}

// SourceNames returns the selectable source names, for populating a dropdown.
func (fb *FileBrowser) SourceNames() []string { return FileSourceNames() }

// CurrentSource returns the name of the bound source ("" before any bind).
func (fb *FileBrowser) CurrentSource() string { return fb.currentSource }

// SetFS rebinds the browser to an explicit fsys rooted at "/". Open tabs are
// left as-is. Used by tests and callers with a backend the registry doesn't own.
func (fb *FileBrowser) SetFS(fsys files.FS) { fb.bindFS(fsys, "/") }

// SetRef points the browser at a ref (a git worktree / branch) on the current
// source: the explorer lists that ref and, for a git source, writes target it.
func (fb *FileBrowser) SetRef(ref files.Ref) {
	if fb.explorer != nil {
		fb.explorer.SetRef(ref)
	}
	if g, ok := fb.fs.(*omnifs.GitPluginFS); ok {
		g.SetWorktree(ref)
	}
}

// Refs lists the refs (worktrees/branches) the current source offers, for a ref
// dropdown. Non-versioned sources return just the default ref.
func (fb *FileBrowser) Refs(done func([]files.Ref, error)) {
	if r, ok := fb.fs.(files.Refser); ok {
		r.Refs("/", done)
		return
	}
	done([]files.Ref{""}, nil)
}

// errorSubscriber is implemented by FS backends that surface async failures.
type errorSubscriber interface {
	SubscribeError(func(error)) func()
}

// bindFS points the explorer at fsys rooted at root, wiring any error publisher
// to the browser's banner.
func (fb *FileBrowser) bindFS(fsys files.FS, root string) {
	fb.fs = fsys
	if es, ok := fsys.(errorSubscriber); ok && fb.alert != nil {
		es.SubscribeError(func(err error) {
			fb.alert.SetBody("File source: " + err.Error())
			fb.alert.Show()
		})
	}
	if fb.explorer == nil {
		return
	}
	fb.explorer.SetFS(fsys)
	fb.explorer.SetRoot(root)
}

func (fb *FileBrowser) wire() {
	if fb.explorer != nil {
		fb.explorer.SubscribeOpenFile(func(e files.FileEntry) { fb.openFile(e, "") })
	}
	if fb.tabs != nil {
		fb.tabs.Closable = true
		fb.tabs.SubscribeTabClose(func(idx int) {
			fb.tabs.RemoveTab(idx)
			if idx >= 0 && idx < len(fb.tabPaths) {
				fb.tabPaths = append(fb.tabPaths[:idx], fb.tabPaths[idx+1:]...)
			}
		})
	}
}

// openFile opens (or re-focuses) the editor tab for an activated file_explorer_alert. The
// read is async; the tab materialises when the FS delivers the bytes. anchor,
// when non-empty, is a heading fragment the opened or focused tab scrolls to
// once its content is laid out; one that names no heading is a no-op.
func (fb *FileBrowser) openFile(e files.FileEntry, anchor string) {
	if e.IsDir || fb.fs == nil || fb.tabs == nil {
		return
	}
	if i := indexOfString(fb.tabPaths, e.Path); i >= 0 {
		fb.tabs.Select(i)
		if anchor != "" {
			// The tab's content is already in: scroll it to the heading
			// now (or remember the request until its next layout).
			if ed, ok := fb.tabs.Stack().PageAt(i).(*editors.Editor); ok {
				ed.ScrollToAnchor(anchor)
			}
		}
		return
	}
	fb.fs.ReadFile(e.Path, "", func(data []byte, err error) {
		if err != nil {
			return
		}
		fl := flavorFor(e.Path)
		// .docx is binary: it enters through OpenDocx, not the string path.
		if _, ok := fl.(*docx.DocxFlavor); ok {
			fb.openDocxFile(e, data)
			return
		}
		ed := editors.NewEditorFromSource("fileBrowser.ed."+e.Path, string(data), fl)
		// Prose (markdown) caps its line length at a readable measure; code /
		// plain text keeps the full pane width.
		if _, isMarkdown := fl.(editors.MarkdownFlavor); isMarkdown {
			ed.MaxContentWidth = proseMeasureWidth
		}
		ed.Path = e.Path
		_, end := filetext.Split(fl, data)
		ed.OnSave = func(p, src string) {
			fb.fs.WriteFile(p, filetext.Join(fl, src, end), func(werr error) {
				if werr == nil {
					ed.MarkSaved()
				}
			})
		}
		// Links inside the doc resolve relative to this file: a relative path
		// opens the sibling through the same FS, a web link opens the browser.
		ed.SubscribeLinkActivated(func(t core.LinkTarget) { fb.followLink(e.Path, t) })
		fb.tabs.AddTab(e.Name, ed)
		fb.tabPaths = append(fb.tabPaths, e.Path)
		fb.tabs.Select(len(fb.tabPaths) - 1)
		if anchor != "" {
			// The tab has no layout yet: the scroll is remembered and
			// applied by the first Layout.
			ed.ScrollToAnchor(anchor)
		}
	})
}

// openDocxFile opens (or re-focuses) the editor tab for a .docx file entry
// from its raw archive bytes: OpenDocx parses and wires the flavor's own
// media loader. Corrupt archives fail silently here (the Files page
// surfaces open errors with an alert; this widget has no alert surface).
func (fb *FileBrowser) openDocxFile(e files.FileEntry, data []byte) {
	fl, doc, err := docx.OpenDocx(data)
	if err != nil {
		return
	}
	fl.StrikeCompletedTasks = true
	ed := editors.NewEditor("fileBrowser.ed."+e.Path, fl)
	ed.Doc = doc
	if l, ok := ed.OpLog.(*editors.LocalOpLog); ok {
		l.SetDoc(doc)
	}
	first := editors.FirstPosition(doc)
	ed.Selection = editors.Range{Anchor: first, Focus: first}
	ed.MaxContentWidth = proseMeasureWidth
	ed.Path = e.Path
	ed.OnSave = func(p string, _ string) {
		data, serr := fl.SaveDocx(ed.Doc)
		if serr != nil {
			return
		}
		fb.fs.WriteFile(p, data, func(werr error) {
			if werr == nil {
				ed.MarkSaved()
			}
		})
	}
	ed.SubscribeLinkActivated(func(t core.LinkTarget) { fb.followLink(e.Path, t) })
	fb.tabs.AddTab(e.Name, ed)
	fb.tabPaths = append(fb.tabPaths, e.Path)
	fb.tabs.Select(len(fb.tabPaths) - 1)
}

// followLink resolves a link activated inside the editor for the doc at
// fromPath. A well-known web link (http/https/mailto/tel) opens in the browser;
// a scheme-less relative or root-absolute path is resolved against the current
// document's directory and opened through the SAME FS — so links navigate
// within whatever backend the doc came from (local, omni, git), with no path
// scheme baked into the markdown. Internal links carrying a custom scheme
// (e.g. omni://) are left for a dedicated cross-backend resolver and ignored
// here. An app URL ("#/tickets/…", core.LinkApp) is opened by the editor
// itself through the installed router, so it is neither a file nor a
// browser link here. A bare in-document anchor ("#heading") never reaches
// this — the editor scrolls to those itself. An internal href carrying a
// fragment ("sibling.md#heading") does: the target tab opens or focuses as
// usual and then shows the heading — for markdown files; any other flavor
// ignores the fragment.
func (fb *FileBrowser) followLink(fromPath string, t core.LinkTarget) {
	switch t.Kind {
	case core.LinkExternal:
		_ = browser.OpenURL(t.Href)
	case core.LinkInternal:
		target := resolveDocPath(fromPath, t.Href)
		if target == "" {
			return
		}
		anchor := ""
		if _, isMarkdown := flavorFor(target).(editors.MarkdownFlavor); isMarkdown {
			anchor = linkFragment(t.Href)
		}
		fb.openFile(files.FileEntry{Path: target, Name: path.Base(target)}, anchor)
	case core.LinkApp:
		// The editor already handed it to nav.Open.
	}
}

// resolveDocPath resolves link href against the directory of fromPath, both
// forward-slash FS paths. A root-absolute href ("/a/b.md") resolves against the
// source root; anything else is relative to fromPath's directory ("../x.md",
// "sibling.md"). A href carrying a scheme ("omni://x") returns "" — it is not a
// same-backend path. Any #fragment / ?query is dropped so navigation lands on
// the file itself.
func resolveDocPath(fromPath, href string) string {
	if i := strings.IndexAny(href, "#?"); i >= 0 {
		href = href[:i]
	}
	href = strings.TrimSpace(href)
	if href == "" || strings.Contains(href, "://") {
		return ""
	}
	if strings.HasPrefix(href, "/") {
		return path.Clean(href)
	}
	return path.Clean(path.Join(path.Dir(fromPath), href))
}

// linkFragment returns the fragment of a link href — the part after the first
// "#" — or "" when the href carries none. It is handed to the editor's
// ScrollToAnchor as-is; the heading slug rule is glimmer's, never recomputed
// here.
func linkFragment(href string) string {
	if i := strings.IndexByte(href, '#'); i >= 0 {
		return strings.TrimSpace(href[i+1:])
	}
	return ""
}

// proseMeasureWidth is the max line-wrap width (in px) applied to prose
// editors so long lines stay readable in a wide pane instead of spanning the
// whole width. Code / plain-text editors leave wrapping unbounded.
const proseMeasureWidth = 750

// flavorFor picks an editor Flavor from a path's extension. Markdown files get
// the markdown flavor, Word files the docx flavor; everything else opens as
// plain text.
func flavorFor(p string) editors.Flavor {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown":
		return editors.MarkdownFlavor{}
	case ".docx":
		return &docx.DocxFlavor{}
	default:
		return editors.PlainTextFlavor{}
	}
}

// firstDescendant returns the first widget of type T in w's subtree
// (depth-first), used to recover the children Build() created without
// coupling to their IDs.
func firstDescendant[T any](w core.Widget) (T, bool) {
	for _, c := range w.Children() {
		if t, ok := c.(T); ok {
			return t, true
		}
		if t, ok := firstDescendant[T](c); ok {
			return t, true
		}
	}
	var zero T
	return zero, false
}

// demoProjectFS is the in-memory project the FileBrowser shows by default so
// the widget renders something meaningful in the designer without a server.
func demoProjectFS() files.FS {
	m := files.NewMemFS()
	m.Seed(map[string]string{
		"/README.md":            "# Demo Project\n\nThis FileBrowser is backed by an in-memory MemFS.\nSwap in an HTTPFS to read and write a real server.\n",
		"/src/main.go":          "package main\n\nfunc main() {}\n",
		"/src/util/strings.go":  "package util\n\n// TrimAll is a stub.\n",
		"/docs/getting-started": "Open a file_explorer_alert from the tree to edit it. Ctrl+S writes back through the FS.\n",
	})
	return m
}
