package docpage

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os/user"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/collab"
	"example.com/garnish/app/discussion"
	"example.com/garnish/app/filetext"
	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/imagestore"
	"example.com/garnish/app/localfonts"
	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/clipboard"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/editors/docx"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/slidescript"
	"github.com/ricochet2200/glimmer/theme"
)

// The shell topics the page's messages go out on: the operation, then the path.
// A failure and the success that replaces it share one topic.
const (
	saveTopic   = "save:"
	openTopic   = "open:"
	reviewTopic = "review:"
	undoTopic   = "undo:"
)

// Page is the document page: a file explorer beside a strip of editor tabs,
// with a comment margin on prose tabs and live co-editing when a relay is set.
// It is the root of docpage/page.glimmer.go and owns the open-editor state.
// Set Options, a backend (UseFS) and, for co-editing, a relay (UseCollab),
// then call Wire.
//
// **invariant:** openEditors and editorByPath are always mutually
// consistent: a path present in one is present in both. Dirty tracking
// is delegated to each editor's IsDirty(); no parallel baseline map.
// **invariant:** collabSessions keys and reviews keys are subsets of
// editorByPath keys: a session or a review sync exists only for an open editor,
// and closing the tab ends both.
// **invariant:** an editor's text and its file's bytes are compared and
// converted by HoldsFile, MarkSavedAs and fileBytes only (see app/filetext).
// **invariant:** while editing is off the page writes nothing to the backend,
// and no key or command in it changes a document; co-editors' changes arrive.
type Page struct {
	*core.BaseWidget
	// Options are the host's hooks. Set them before Wire; the zero value is a
	// page with no host additions.
	Options Options
	// commentSrcs holds each open prose tab's comment source by margin id.
	commentSrcs  map[string]*discussion.EditorSource
	openEditors  map[string]int
	editorByPath map[string]*editors.Editor
	// endings is how the file of each open tab ended when it was last read.
	endings     map[string]filetext.Ending
	saving      int      // files whose save has no answer yet
	whenSaved   []func() // to run when that is 0
	editorsTabs *inputs.TabView
	notify      notify.Func
	// fs is the backend the explorer + open/save are expressed against.
	// The host sets it through UseFS or Rebind. fsRoot is the explorer's root
	// path for that backend ("/" for a remote store; the working dir for a
	// local FS).
	fs     files.FS
	fsRoot string
	// alert surfaces file-open failures (read errors, or a panic while
	// building the editor) instead of the open silently doing nothing.
	alert *inputs.NotificationList
	// collabRelay/collabExec transport live sync when set (UseCollab). Nil
	// keeps every editor on its LocalOpLog: fully functional, no sync.
	// collabSessions holds one live session per open path; see the Page
	// invariant.
	collabRelay    collab.Relay
	collabExec     collab.Executor
	collabSessions map[string]*collab.Session
	toldAlone      bool // editingAlone has spoken
	// fonts is the Google Fonts environment. nil when no API key is configured
	// or while the catalog is still loading. The font picker appears in the
	// toolbar only for font-aware flavors (SupportsFonts) when this is set.
	fonts      *fontstore.Env
	localFonts *localfonts.PickerState
	// reviews is the ReviewStore's side of each open markdown tab, keyed by
	// path, and finishing that of closed ones with something still to store.
	reviews   map[string]*reviewSync
	finishing []*reviewSync
	// posted is work for the next frame, the only state another goroutine
	// touches.
	postedMu sync.Mutex
	posted   []func()
	now      func() time.Time
	// commenting is SetCommenting(true).
	commenting bool
	// readOnly is SetEditable(false); edits holds the explorer's editing hooks
	// meanwhile.
	readOnly bool
	edits    *explorerEdits
	// activePath is the path last given to Options.OnActivePath. tabsMoving
	// is set while a tab is added or removed, when tab indices and
	// openEditors disagree.
	activePath string
	tabsMoving bool
	narrow     narrowState
	// single is SetTabs(false), and stripHeight the height of the tabs that show.
	single      bool
	stripHeight int
	// comebacks are the documents on their way back to where they were left.
	comebacks map[string]*comeback
	// opening holds paths OpenPath was given before Wire.
	opening []string
	// images holds each open tab's image cache, for a backend that fetches
	// images. backend counts the backends the page has had: a read that comes
	// back after a switch belongs to none of the tabs.
	images  map[string]*storeImageLoader
	backend int

	// closeTabIdx, closeTabPath and closeTabEd hold the tab confirmCloseEditorTab
	// is prompting about, between opening the dialog and the Cancel / Discard /
	// Save click; cleared when the dialog closes.
	closeTabIdx  int
	closeTabPath string
	closeTabEd   *editors.Editor
}

// UseFS sets the storage backend that opens and saves go through, and the root
// path the explorer lists once Wire runs. It does not repoint an explorer that
// is already wired; Rebind does.
func (p *Page) UseFS(fs files.FS, root string) {
	p.fs = fs
	p.fsRoot = root
	p.backend++
}

// UseCollab enables live sync for subsequently opened editors over relay,
// with exec serving peer-identity resolution. Nil relay keeps editors on
// their LocalOpLog.
func (p *Page) UseCollab(relay collab.Relay, exec collab.Executor) {
	p.collabRelay = relay
	p.collabExec = exec
}

// editingAlone says, once, that co-editing is not allowed here.
// Nothing is wrong: every document works as it does for one person.
func (p *Page) editingAlone() {
	if !p.toldAlone {
		p.toldAlone = true
		p.notify.Info("co-editing", "Others' edits appear when they save.")
	}
}

// SetFonts wires in the font environment after async catalog loading completes.
// Safe to call at any time; editors opened before it arrives won't have the
// picker, but that's acceptable — they're typically opened after startup.
func (p *Page) SetFonts(env *fontstore.Env) {
	p.fonts = env
	if p.localFonts == nil {
		p.localFonts = localfonts.NewPickerState(localfonts.Default, p.notify)
		go p.localFonts.Start()
	}
}

// binaryExts is the blocklist of file extensions the file explorer hides:
// images, fonts, archives, compiled artifacts, media, binary documents, and
// databases — files the text editor can't meaningfully open. Everything not
// listed (source, markdown, config, and extensionless text like README /
// Makefile / LICENSE / .gitignore) stays visible, matching the editor's
// "open anything else as plain text" behaviour. Lowercase, leading dot.
var binaryExts = map[string]bool{
	// images
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true,
	".ico": true, ".webp": true, ".tiff": true, ".tif": true, ".heic": true,
	// fonts
	".ttf": true, ".otf": true, ".woff": true, ".woff2": true, ".eot": true,
	// archives
	".zip": true, ".tar": true, ".gz": true, ".tgz": true, ".bz2": true,
	".7z": true, ".rar": true, ".xz": true, ".zst": true,
	// compiled / executable
	".exe": true, ".dll": true, ".so": true, ".dylib": true, ".a": true,
	".o": true, ".obj": true, ".wasm": true, ".bin": true, ".class": true,
	".pyc": true, ".pyo": true,
	// media
	".mp3": true, ".wav": true, ".flac": true, ".ogg": true, ".m4a": true,
	".mp4": true, ".mov": true, ".avi": true, ".mkv": true, ".webm": true,
	// binary documents
	".pdf": true, ".doc": true, ".xls": true, ".xlsx": true,
	".ppt": true, ".pptx": true,
	// databases / blobs
	".db": true, ".sqlite": true, ".sqlite3": true, ".dat": true,
}

// isBinaryFile reports whether name's extension is on the binary blocklist.
// (SVG is intentionally absent — it's editable XML.)
func isBinaryFile(name string) bool {
	return binaryExts[strings.ToLower(filepath.Ext(name))]
}

// New builds the page: explorer, prompt and an empty tab strip, unwired.
func New() *Page {
	p := &Page{
		BaseWidget:     core.NewBaseWidget("docpage"),
		openEditors:    map[string]int{},
		editorByPath:   map[string]*editors.Editor{},
		endings:        map[string]filetext.Ending{},
		collabSessions: map[string]*collab.Session{},
		now:            time.Now,
	}
	p.Build()
	p.OnUpdate = func() {
		p.pollReviews()
		p.syncMargin()
		p.fetchLateImages()
		p.comeBack()
	}
	return p
}

// Wire wires the files+editors page: file explorer rooted at the backend's
// root, double-click opens the file in a new editor tab in the right-hand
// TabView. Tabs reuse for already-open files. notifyFn carries the page's
// save and open messages; with no backend set the page opens on an empty
// in-memory one.
func (p *Page) Wire(notifyFn notify.Func) {
	p.notify = notifyFn
	feW := core.FindByID(p, "files-page-explorer")
	tabsW := core.FindByID(p, "files-editors-tabs")
	if feW == nil || tabsW == nil {
		return
	}
	fe, ok := feW.(*files.FileExplorer)
	if !ok {
		return
	}
	tabs, ok := tabsW.(*inputs.TabView)
	if !ok {
		return
	}
	p.editorsTabs = tabs
	p.applyLabels()
	p.syncTabs()
	p.alert, _ = core.FindByID(p, "file-browser-alert").(*inputs.NotificationList)
	if p.alert != nil {
		p.alert.Hide()
	}
	// Closable=true reserves the per-tab close-button slot — must be set
	// before any AddTab call or no slot is allocated. OnTabClose owns the
	// path-bookkeeping cleanup; TabView leaves RemoveTab to us when
	// OnTabClose is set.
	tabs.Closable = true
	tabs.SubscribeTabClose(func(idx int) { p.closeEditorTab(idx) })

	// Bind the explorer to the file backend. SetFS wires new / rename /
	// delete / move through fs and drives refresh off fs.Changes(); listing,
	// open, and save all go through the same handle. Connection / list
	// failures surface in the file-browser alert.
	if p.fs == nil {
		p.UseFS(files.NewMemFS(), "/")
	}
	p.bindExplorer(fe)
	// Surface any FS operation failure — a failed create / rename / delete, or
	// a listing / connection error — in the inline alert. Without this the op
	// vanishes silently and the user can't tell why nothing happened. The
	// explorer funnels every async op's error here, so this covers all FS
	// backends (the live B2 store and the test-injected local FS alike).
	if p.alert != nil {
		fe.SubscribeError(func(err error) {
			if p.Options.OnExplorerError != nil && p.Options.OnExplorerError(err) {
				return
			}
			p.alert.ShowError(err.Error())
			p.Repaint()
		})
	}
	// Hide binary files so the tree shows only what the editor can open.
	// Directories always show (glimmer keeps them regardless of Filter).
	fe.Filter = func(e files.FileEntry) bool { return !isBinaryFile(e.Name) }
	fe.NewFileBase = "untitled"
	fe.SetRoots(p.explorerRoots())
	fe.SubscribeOpenFile(p.openRow)
	for _, file := range p.opening {
		p.OpenPath(file)
	}
	p.opening = nil
}

// applyLabels puts the host's words in place of the page's own.
func (p *Page) applyLabels() {
	set := func(id, text string) {
		if l, ok := core.FindByID(p, id).(*inputs.Label); ok && text != "" {
			l.SetText(text)
		}
	}
	set("files-explorer-title", p.Options.Labels.Explorer)
	set("files-editors-title", p.Options.Labels.Prompt)
}

// tabTitle is what the tab of file says.
func (p *Page) tabTitle(file string) string {
	if p.Options.TabTitle != nil {
		if t := p.Options.TabTitle(file); t != "" {
			return t
		}
	}
	return path.Base(file)
}

// RefreshTitles asks Options.TabTitle again for every open tab.
func (p *Page) RefreshTitles() {
	for file, idx := range p.openEditors {
		p.editorsTabs.SetTabLabel(idx, p.tabTitle(file))
	}
}

// OpenPath opens the file at path, as the backend names it, in an editor tab;
// a file that is already open has its tab selected. A read or parse failure
// shows in the page's alert. Before Wire it waits for Wire.
func (p *Page) OpenPath(file string) {
	if p.editorsTabs == nil {
		p.opening = append(p.opening, file)
		return
	}
	p.openFileEntry(files.FileEntry{Path: file, Name: path.Base(file)})
}

// openRow opens the file of the explorer's row e.
func (p *Page) openRow(e files.FileEntry) {
	if p.Options.RowFile != nil {
		file := p.Options.RowFile(e)
		if file == "" {
			return
		}
		e = files.FileEntry{Path: file, Name: path.Base(file)}
	}
	p.openFileEntry(e)
}

// openFileEntry opens the file e in an editor tab: it selects the
// existing tab when e is already open, otherwise reads the file through p.fs,
// builds the editor tab, mounts it in the editors TabView and registers it in
// openEditors / editorByPath. Tests
// call it directly to stage a mounted editor. Wire must have run first
// (it sets editorsTabs).
func (p *Page) openFileEntry(e files.FileEntry) { p.openWith(e, nil) }

// openWith is openFileEntry, and then calls opened, which may be nil, with nil once the
// tab is there. With opened, a file that cannot be read shows no alert.
func (p *Page) openWith(e files.FileEntry, opened func(error)) {
	tabs := p.editorsTabs
	if e.IsDir || tabs == nil {
		return
	}
	p.Show(PartDocument)
	quiet := opened != nil
	if !quiet {
		opened = func(error) {}
	}
	if idx, found := p.openEditors[e.Path]; found {
		tabs.Select(idx)
		p.closeOthers(e.Path)
		opened(nil)
		return
	}
	// Read the file through the FS (async-shaped; inline for diskfs,
	// deferred for a remote FS). The tab materialises in the callback.
	backend := p.backend
	p.readBoth(e.Path, func(data []byte, rerr error, store ReviewStore, st ReviewState, reviewErr error) {
		if p.backend != backend {
			opened(errors.New("the page shows other files by now"))
			return
		}
		if rerr != nil && quiet {
			opened(rerr)
			return
		}
		if rerr != nil {
			if p.Options.OnOpenError == nil || !p.Options.OnOpenError(e.Path, rerr) {
				p.showOpenError(e.Path, "couldn't read file: "+rerr.Error())
			}
			return
		}
		// Opened twice before the first read came back: one tab is enough.
		if idx, found := p.openEditors[e.Path]; found {
			tabs.Select(idx)
			opened(nil)
			return
		}
		// Building the editor parses the document; a malformed file
		// shouldn't silently fail (or crash the app) — recover and
		// surface it so the user sees why the file didn't open.
		// .docx is binary: it enters through the flavor's side
		// channel (OpenDocx), not the string path.
		var view core.Widget
		var ed *editors.Editor
		var perr error
		if strings.EqualFold(filepath.Ext(e.Path), ".docx") {
			view, ed, perr = p.buildDocxEditorTab(e.Path, data)
		} else {
			view, ed, perr = p.buildEditorTab(e.Path, string(data))
		}
		if perr != nil {
			p.showOpenError(e.Path, perr.Error())
			opened(perr)
			return
		}
		p.clearOpenError(e.Path) // a prior failure's alert shouldn't linger
		p.tabsMoving = true
		idx := tabs.Stack().Count()
		tabs.AddTab(p.tabTitle(e.Path), view)
		tabs.Select(idx)
		dot := inputs.NewBadge(tabs.ID() + "_dirty_" + strconv.Itoa(idx))
		dot.SetDot()
		dot.SetColor(theme.Active().Tokens.Primary)
		dot.SetVisible(false)
		tabs.SetTabBadge(idx, dot)
		p.openEditors[e.Path] = idx
		p.editorByPath[e.Path] = ed
		p.FileRead(e.Path, data)
		p.tabsMoving = false
		p.guardUndo(ed)
		p.commentByKey(ed)
		p.signEdits(ed)
		// The review first: peers who go live hold the same tree.
		p.openReview(e.Path, ed, store, st, reviewErr)
		p.attachCollab(e.Path, ed)
		p.applyEditable(e.Path)
		if src := p.CommentSource(e.Path); src != nil {
			src.OnText = func() {
				if v := p.paneOf(e.Path); v != nil {
					v.suggestionsChanged()
				}
				if p.collabSessions[e.Path] == nil { // else the merge log tells
					p.suggestionsTouched(e.Path)
				}
			}
		}
		// Dirty-dot tracking rides the editor's dirtyChanged publisher
		// instead of recomputing Source() != baseline on every keystroke.
		ed.SubscribeDirtyChanged(func(dirty bool) {
			if b := tabs.TabBadge(p.openEditors[e.Path]); b != nil {
				b.SetVisible(dirty)
				tabs.Repaint()
			}
			if p.Options.OnDirty != nil {
				p.Options.OnDirty(e.Path)
			}
		})
		// The "Double-click a file..." prompt is only useful while no
		// editor tab is open; hide it once the first file opens.
		if titleW := core.FindByID(p, "files-editors-title"); titleW != nil {
			titleW.Base().SetVisible(false)
		}
		p.closeOthers(e.Path)
		p.tabChanged()
		opened(nil)
	})
}

// ActivePath returns the path of the tab in front, "" when none is open.
func (p *Page) ActivePath() string {
	if p.editorsTabs == nil {
		return ""
	}
	for file, idx := range p.openEditors {
		if idx == p.editorsTabs.Active() {
			return file
		}
	}
	return ""
}

// tabChanged tells the host when the tab in front is on another path.
func (p *Page) tabChanged() {
	if p.tabsMoving {
		return
	}
	now := p.ActivePath()
	if now == p.activePath {
		return
	}
	p.activePath = now
	p.Show(PartDocument)
	if p.Options.OnActivePath != nil {
		p.Options.OnActivePath(now)
	}
}

// Header is an empty, hidden container above the editor tabs, for the host's
// own widgets (a draft bar): fill it with SetContent and show it with
// SetVisible.
func (p *Page) Header() *inputs.Container {
	c, _ := core.FindByID(p, "docpage-header").(*inputs.Container)
	return c
}

// ExplorerHeader is Header's twin above the list of files, below its title.
func (p *Page) ExplorerHeader() *inputs.Container {
	c, _ := core.FindByID(p, "files-explorer-header").(*inputs.Container)
	return c
}

func (p *Page) newSlides() { p.Options.OnNewSlides() }

// explorerRoots returns the page's top-level folders: the storage root, plus
// whatever Options.ExtraRoots adds. It uses the FileExplorer's multi-root
// support rather than a per-explorer overlay, so there is one file-explorer
// mechanism.
func (p *Page) explorerRoots() []files.Root {
	label := path.Base(p.fsRoot)
	if p.fsRoot == "/" || label == "" {
		label = p.fsRoot
	}
	if p.Options.Labels.Root != "" {
		label = p.Options.Labels.Root
	}
	roots := []files.Root{{Path: p.fsRoot, Label: label}}
	if p.Options.ExtraRoots != nil {
		roots = append(roots, p.Options.ExtraRoots(p.fsRoot)...)
	}
	return roots
}

// openEditorForPath picks an editor flavor based on file extension and
// opens the editor pre-populated with the file's current contents.
// An extension the host registered in Options.Openers goes to that opener.
// Markdown files get an image loader wired through OnLoadImage so ![]()
// embeds resolve against the document's directory.
//
// Returns (display, ed): display is what the tab strip mounts (a pane card,
// or the editor itself for plain text). ed is the underlying *Editor for
// dirty/save tracking.
func (p *Page) openEditorForPath(path, src string) (core.Widget, *editors.Editor) {
	id := "editor-" + path
	ext := strings.ToLower(filepath.Ext(path))
	if open := p.Options.Openers[ext]; open != nil {
		return open(p, id, path, src)
	}
	switch ext {
	case ".md":
		onLoad, prefetch := p.ImageLoader(path)
		fl := editors.MarkdownFlavor{OnLoadImage: onLoad, StrikeCompletedTasks: true}
		pane := NewProseTabPane(id)
		ed := pane.Editor()
		ed.Path = path
		WireImagePaste(ed)
		if open := p.Options.OnLink; open != nil {
			pane.onLink = func(t core.LinkTarget) { open(path, t) }
		}
		if p.Options.ConfigureMarkdown != nil {
			p.Options.ConfigureMarkdown(MarkdownSetup{Path: path, Flavor: &fl, Editor: ed, Meta: pane.Meta(), Toolbar: pane.Toolbar()})
		}
		if ed.Variant() == theme.EditorPage {
			pane.fillWithPage()
		}
		ed.SetFlavor(fl)
		ed.Reload(src)
		if pane.Meta().IsVisible() {
			pane.Meta().Bind(ed)
		}
		// A formatting toolbar (Bold / Italic / headings / lists / image /
		// table) rides above markdown tabs, same as the old standalone
		// editor showed. The comment margin rides beside it.
		p.Adopt(path, ed, pane.Toolbar())
		pane.offerSource(true)
		prefetch(ed, src)
		p.bindComments(pane.Comments(), ed)
		return pane, ed
	case slidescript.Extension:
		return p.openSlides(id, path, src)
	case ".rtxt":
		pane := NewEditorTabPane(id)
		ed := pane.Editor()
		ed.SetFlavor(editors.RichTextFlavor{})
		ed.Reload(src)
		p.Adopt(path, ed, pane.Toolbar())
		return pane, ed
	default:
		ed := editors.NewEditorFromSource(id, src, editors.PlainTextFlavor{})
		p.Adopt(path, ed, nil)
		return ed, ed
	}
}

// Adopt makes ed the page's editor for path: it saves through the page's
// backend and, when tb is not nil, tb drives it (with a font picker first when
// the flavor supports fonts). An Opener calls it once ed holds its document.
// OnSave is set before tb is bound, so the toolbar shows its Save button on
// first Draw.
func (p *Page) Adopt(path string, ed *editors.Editor, tb *editors.EditorToolbar) {
	ed.Path = path
	ed.OnSave = p.persistEditor
	if tb != nil {
		p.bindToolbar(tb, ed)
	}
}

// buildDocxEditorTab constructs the editor view for a .docx file,
// recovering from a panic during parse/construction like buildEditorTab.
// OpenDocx errors (corrupt archives) surface as open failures; images ride
// the returned flavor's own media loader. Pasted-image wiring stays off in
// M1: the writer cannot resolve store URLs back to bytes, so pasting an
// image would insert a reference the next save drops.
//
// A fence opens live rather than as code when the host registered a builder
// for it (editors.RegisterFenceEmbed) before the file opens. A snapshot
// provider renders each live fence to its save-time
// preview image: Word shows the pixels, while reopening drops the drawing
// once the fence goes live again and re-queries.
func (p *Page) buildDocxEditorTab(path string, data []byte) (view core.Widget, ed *editors.Editor, err error) {
	defer func() {
		if r := recover(); r != nil {
			view, ed, err = nil, nil, fmt.Errorf("%v", r)
		}
	}()
	fl, doc, oerr := docx.OpenDocx(data)
	if oerr != nil {
		return nil, nil, oerr
	}
	fl.StrikeCompletedTasks = true
	id := "editor-" + path
	pane := NewProseTabPane(id)
	ed = pane.Editor()
	ed.SetFlavor(fl)
	fl.Snapshot = func(info, body string) image.Image { return docxFenceSnapshot(ed, info, body) }
	ed.Doc = doc
	ed.Comments = fl.Comments
	if l, ok := ed.OpLog.(*editors.LocalOpLog); ok {
		l.SetDoc(doc)
	}
	first := editors.FirstPosition(doc)
	ed.Selection = editors.Range{Anchor: first, Focus: first}
	p.Adopt(path, ed, pane.Toolbar())
	p.bindComments(pane.Comments(), ed)
	return pane, ed, nil
}

// buildEditorTab constructs the editor view for a file, recovering from a
// panic during parse/construction so a malformed document surfaces as an
// error instead of silently failing to open (or crashing the app).
func (p *Page) buildEditorTab(path, src string) (view core.Widget, ed *editors.Editor, err error) {
	defer func() {
		if r := recover(); r != nil {
			view, ed, err = nil, nil, fmt.Errorf("%v", r)
		}
	}()
	view, ed = p.openEditorForPath(path, src)
	return view, ed, nil
}

// showOpenError surfaces a file-open failure in the file-browser alert; the
// shell hears about it only when that alert is missing. msg is the reason;
// the file's base name anchors it.
func (p *Page) showOpenError(file, msg string) {
	if p.alert == nil {
		p.notify.Error(openTopic+file, "Open failed: "+msg)
		return
	}
	// ShowError sets the body through SetBody (the selectable alert renders a
	// child label, not the Body field) and switches to the Error tone — a
	// direct Body write here paints an empty banner.
	p.alert.ShowError("Can't open " + path.Base(file) + " — " + msg)
	p.Repaint()
}

// clearOpenError hides the file-browser alert after a successful open of file
// and takes back the shell toast an earlier failed open of it posted.
func (p *Page) clearOpenError(file string) {
	p.notify.Clear(openTopic + file)
	if p.alert != nil {
		p.alert.Hide()
	}
}

// WireImagePaste connects an image-capable editor (Markdown / GlimmerDoc)
// to clipboard-image paste and local image storage. Pasting an image, or
// adding one via the Insert-Image dialog, writes the bytes to an assets
// folder beside the document (imagestore.Local) and embeds a relative
// path. The clipboard image read is provided by the installed OS adapter
// (cmd/garnish); on platforms / builds without one, GetClipboardImage
// reports no image and paste stays text-only. ed.Path is read lazily so
// images land beside the doc even if it's saved after opening.
func WireImagePaste(ed *editors.Editor) {
	ed.OnClipboardImage = clipboard.GetClipboardImage
	ed.OnInsertImage = imagestore.Local(func() string { return ed.Path })
}

// docxSnapshotWidth / docxSnapshotMaxHeight bound the save-time preview
// image for one live fence: a readable text-column width, and a cap so a
// large diagram pans inside garnish instead of bloating the archive.
const (
	docxSnapshotWidth     = 800
	docxSnapshotMaxHeight = 900
)

// docxFenceSnapshot renders the live fence embed for (info, body) in ed
// to its save-time preview image for Word. It finds the embed by exact
// info+body match, lays its widget out offscreen on the pure-Go CPU
// backend, and returns the pixels. Nil when there is no matching live
// widget, it cannot measure, or rendering panics — the writer then keeps
// the code fallback alone, so a snapshot failure never fails the save.
func docxFenceSnapshot(ed *editors.Editor, info, body string) (img image.Image) {
	if ed == nil || ed.Doc == nil {
		return nil
	}
	defer func() {
		if recover() != nil {
			img = nil
		}
	}()
	for _, leaf := range editors.LeavesInOrder(ed.Doc) {
		eb, ok := leaf.(*editors.EmbedNode)
		if !ok || eb.Kind() != "fence" || eb.Renderer == nil {
			continue
		}
		if got, _ := eb.Attr("info").(string); got != info {
			continue
		}
		if got, _ := eb.Attr("body").(string); got != body {
			continue
		}
		ie, ok := eb.Renderer.(editors.InteractiveEmbed)
		if !ok {
			return nil
		}
		w := ie.Widget()
		if w == nil {
			return nil
		}
		sz := w.Measure(render.Constraints{MaxW: docxSnapshotWidth})
		if sz.W <= 0 || sz.H <= 0 {
			return nil
		}
		if sz.W > docxSnapshotWidth {
			sz.W = docxSnapshotWidth
		}
		if sz.H > docxSnapshotMaxHeight {
			sz.H = docxSnapshotMaxHeight
		}
		w.Layout(render.Rect{X: 0, Y: 0, W: sz.W, H: sz.H})
		surf := canvas.NewCPUSurface(sz.W, sz.H)
		w.Draw(surf)
		return surf.Image()
	}
	return nil
}

// bindToolbar binds the pane's toolbar to ed. When the flavor reports
// SupportsFonts and a font environment is available, a FontPicker is added
// as the first prefix command so the user can set a per-run typeface.
func (p *Page) bindToolbar(tb *editors.EditorToolbar, ed *editors.Editor) {
	tb.SetEditor(ed)
	if ed.Flavor != nil && ed.Flavor.SupportsFonts() && p.fonts != nil {
		picker := inputs.NewFontPicker(ed.ID() + "-font-picker")
		base := fontstore.NewSource(p.fonts.Catalog)
		if p.localFonts != nil {
			picker.SetQuerySource(localfonts.NewCombinedSource(base, p.localFonts))
			p.localFonts.Attach(picker)
		} else {
			picker.SetQuerySource(base) // full Google-Fonts search
		}
		// Previews render at regular weight: the picker shows the
		// typeface, not its marks.
		picker.FaceFor = func(family string, emPx float64) canvas.Face {
			return p.fonts.Registry.Face(canvas.FaceSpec{Family: family, SizePx: emPx, Weight: 400})
		}
		picker.SubscribeSelect(func(ev inputs.FontSelectEvent) {
			family, ready := ev.Family, ev.Ready
			if p.localFonts != nil && localfonts.LoadInstalledFamily(localfonts.Default, p.fonts, family, ready) {
				return
			}
			if p.fonts.Registry.Has(family) {
				// Upright known, but the slanted cut may still be
				// missing: fetch it in the background — synthesis
				// covers slanted runs until it lands.
				if !p.fonts.Registry.HasItalic(family) && p.fonts.Catalog != nil && p.fonts.Cache != nil {
					go func() {
						if ib, err := p.fonts.Catalog.DownloadItalic(context.Background(), family, p.fonts.Cache); err == nil {
							_ = p.fonts.Registry.RegisterItalic(family, ib)
						}
					}()
				}
				ready()
				return
			}
			if p.fonts.Catalog == nil || p.fonts.Cache == nil {
				return
			}
			go func() {
				b, err := p.fonts.Catalog.Download(context.Background(), family, p.fonts.Cache)
				if err != nil {
					return
				}
				if err := p.fonts.Registry.Register(family, b); err != nil {
					return
				}
				ready()
				// Slanted runs need the italic cut too: fetch it in the
				// background without holding up readiness — upright
				// text (and the ready signal) must not wait on it.
				// Skip when already registered.
				if !p.fonts.Registry.HasItalic(family) {
					if ib, err := p.fonts.Catalog.DownloadItalic(context.Background(), family, p.fonts.Cache); err == nil {
						_ = p.fonts.Registry.RegisterItalic(family, ib)
					}
				}
			}()
		})
		picker.SubscribeChanged(func(family string) {
			ed.SetFontFamily(family)
			ed.AcceptFocus()
		})
		tb.PrefixCommands = []editors.Command{
			{Widget: picker, WidgetWidth: theme.Active().Tokens.Space(55)},
			{Separator: true},
		}
		tb.Refresh()
	}
}

// bindComments wires the pane's comment margin d over ed's comment store:
// a Discussion with Selection / Document modes. The source is remembered
// by widget id so a live collab session can re-sign it.
func (p *Page) bindComments(d *inputs.Discussion, ed *editors.Editor) {
	src := discussion.NewEditorSource(nil, ed)
	src.SetAuthor(p.commentAuthor())
	src.NameOf = p.Options.AuthorName
	src.Mentions = p.Options.Mentions
	src.OnRefused = func(why string) { p.notify.Warning(refusedTopic+ed.Path, why) }
	src.Bind(d)
	if p.commentSrcs == nil {
		p.commentSrcs = map[string]*discussion.EditorSource{}
	}
	p.commentSrcs[d.ID()] = src
}

// commentAuthor signs new threads and replies: the host's signed-in person, or
// on a host that names none the OS user, falling back to a stub.
func (p *Page) commentAuthor() string {
	if p.Options.Author != nil {
		return p.Options.Author()
	}
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return "author"
}

// attachCollab swaps a newly opened editor onto a MergeOpLog and opens a
// sync session when collab is enabled (UseCollab). With no relay the editor
// keeps its LocalOpLog and the save path is untouched. Sessions resolve the
// peer ID at Start (bounded); failure degrades to local-only, never to
// half-connected publishing.
func (p *Page) attachCollab(path string, ed *editors.Editor) {
	if p.collabRelay == nil || ed == nil || ed.Doc == nil {
		return
	}
	mlog := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = mlog
	// The log tells of edits made here, and not of those that arrive.
	mlog.OnRemote(func(editors.Op) { p.post(func() { p.suggestionsTouched(path) }) })
	channel := "" // the session's own default, "doc." and the path
	if p.Options.CollabChannel != nil {
		channel = p.Options.CollabChannel(path)
	}
	peer := "" // the session asks the server
	if p.Options.Author != nil {
		peer = p.Options.Author()
	}
	adopt := func() {}
	sess := collab.New(collab.Config{
		DocID: path, Channel: channel, Editor: ed, Log: mlog,
		Relay: p.collabRelay, Exec: p.collabExec, PeerID: peer,
		Flavor: ed.Flavor, ResolveEmbed: collabEmbedFactory(ed.Flavor),
		ReadSaved: func(done func([]byte, error)) {
			if p.fs == nil {
				done(nil, fmt.Errorf("no files backend"))
				return
			}
			if peeker, ok := p.fs.(SavedPeeker); ok {
				peeker.PeekFile(path, func(data []byte, take func(), err error) {
					adopt = take
					done(data, err)
				})
				return
			}
			p.fs.ReadFile(path, "", done)
		},
		SavedBytes: func(text string) []byte { return filetext.Join(ed.Flavor, text, p.endings[path]) },
		OnRefused:  p.editingAlone,
		OnUndoRefused: func() {
			p.notify.Info(undoTopic+path, "This step was skipped: taking it back would have lost what somebody else has written there since.")
		},
		OnAdopted: func(saved []byte) {
			adopt()
			// What is unsaved now is what this editor has beyond the file.
			p.markSavedAs(path, saved)
		},
	})
	if p.collabSessions == nil {
		p.collabSessions = map[string]*collab.Session{}
	}
	p.collabSessions[path] = sess
	sess.Start(context.Background())
	// A session that knows who the person is vouches the author: promote the
	// comment margin from the OS-username default so threads and ops sign one
	// identity. Plain/toolbared tabs have no margin — the lookup simply misses.
	if sess.PeerID() != "" {
		if src := p.commentSrcs["editor-"+path+"-comments"]; src != nil {
			src.SetAuthor(sess.PeerID())
		}
	}
}

// collabEmbedFactory adapts a flavor's embed factory for inbound node
// subtrees. Flavors without one (go, docx, plain text) take nil: the
// codec keeps placeholder shells with attrs intact.
func collabEmbedFactory(fl editors.Flavor) func(string, map[string]any) editors.EmbedRenderer {
	switch f := fl.(type) {
	case editors.MarkdownFlavor:
		return f.EmbedFactory
	case *editors.GlimmerDocFlavor:
		return f.EmbedFactory
	}
	return nil
}

// closeEditorTab is the tab strip's close hook. A dirty tab prompts for
// Save / Discard / Cancel instead of closing; a clean tab closes at once.
func (p *Page) closeEditorTab(idx int) {
	if p.editorsTabs == nil {
		return
	}
	for path, i := range p.openEditors {
		if i == idx {
			if ed := p.editorByPath[path]; p.unsaved(path) {
				p.confirmCloseEditorTab(idx, path, ed)
				return
			}
			break
		}
	}
	p.removeEditorTab(idx)
}

// confirmCloseEditorTab prompts for a dirty file editor tab. The save runs
// through the editor's OnSave so backend semantics (sync local writes,
// async remote uploads) stay with the owner; a still-dirty editor after
// OnSave means the write is in flight or failed, so the tab auto-closes
// when its dirty bit clears instead of closing over an unsent write.
func (p *Page) confirmCloseEditorTab(idx int, path string, ed *editors.Editor) {
	dlg, _ := core.FindByID(p, "editor-close-confirm").(*dialogs.Dialog)
	if dlg == nil {
		return
	}
	body, _ := core.FindByID(p, "editor-close-confirm-body").(*inputs.Label)
	if body != nil {
		body.SetText("\"" + path + "\" has unsaved changes. Save before closing?")
	}
	if save, ok := core.FindByID(p, "editor-close-save").(*inputs.Button); ok {
		save.SetVisible(!p.readOnly)
	}
	if p.readOnly && body != nil {
		body.SetText("\"" + path + "\" has unsaved changes, and editing is off. Discard them?")
	}
	p.closeTabIdx = idx
	p.closeTabPath = path
	p.closeTabEd = ed
	dlg.OpenIn(p)
}

// editorCloseCancel closes the editor-close dialog without closing the tab.
func (p *Page) editorCloseCancel() {
	p.clearCloseTab()
	if dlg, ok := core.FindByID(p, "editor-close-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

// editorCloseDiscard closes the editor-close dialog and drops the prompted tab.
func (p *Page) editorCloseDiscard() {
	idx := p.closeTabIdx
	p.clearCloseTab()
	if dlg, ok := core.FindByID(p, "editor-close-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
	p.removeEditorTab(idx)
}

// editorCloseSave saves the prompted tab through the editor's OnSave, closing
// the dialog and the tab when clean, or waiting for the dirty bit to clear.
func (p *Page) editorCloseSave() {
	path, ed := p.closeTabPath, p.closeTabEd
	if ed == nil {
		return
	}
	if !p.takeSource(path) {
		if body, ok := core.FindByID(p, "editor-close-confirm-body").(*inputs.Label); ok {
			body.SetText(p.paneOf(path).source.why)
		}
		return
	}
	if ed.OnSave != nil {
		ed.OnSave(path, ed.Source())
	}
	if !ed.IsDirty() {
		p.clearCloseTab()
		if dlg, ok := core.FindByID(p, "editor-close-confirm").(*dialogs.Dialog); ok {
			dlg.Close()
		}
		p.removeEditorTabByPath(path)
		return
	}
	if body, ok := core.FindByID(p, "editor-close-confirm-body").(*inputs.Label); ok {
		body.SetText("Saving \"" + path + "\"…")
	}
	var unsub func()
	unsub = ed.SubscribeDirtyChanged(func(dirty bool) {
		if !dirty {
			unsub()
			p.clearCloseTab()
			p.removeEditorTabByPath(path)
			if dlg, ok := core.FindByID(p, "editor-close-confirm").(*dialogs.Dialog); ok {
				dlg.Close()
			}
		}
	})
}

// clearCloseTab drops the tab held for the editor-close dialog.
func (p *Page) clearCloseTab() {
	p.closeTabIdx = 0
	p.closeTabPath = ""
	p.closeTabEd = nil
}

// removeEditorTab drops the editor tab at idx and rebuilds the openEditors
// index around the removal. It is the shared tail of the direct close and
// the confirm dialog's Save / Discard actions.
func (p *Page) removeEditorTab(idx int) {
	if p.editorsTabs == nil {
		return
	}
	var closedPath string
	for path, i := range p.openEditors {
		if i == idx {
			closedPath = path
			break
		}
	}
	p.tabsMoving = true
	p.editorsTabs.RemoveTab(idx)
	if closedPath != "" {
		p.closeReview(closedPath)
		delete(p.openEditors, closedPath)
		delete(p.editorByPath, closedPath)
		delete(p.endings, closedPath)
		delete(p.images, closedPath)
		if s, ok := p.collabSessions[closedPath]; ok {
			s.Close()
			delete(p.collabSessions, closedPath)
		}
	}
	for path, i := range p.openEditors {
		if i > idx {
			p.openEditors[path] = i - 1
		}
	}
	p.tabsMoving = false
	p.syncTabs()
	p.tabChanged()
}

// removeEditorTabByPath drops the tab open on path, if any. The async save
// path uses it because tab indices shift as other tabs close while the
// write is in flight — the path stays stable where the index doesn't.
func (p *Page) removeEditorTabByPath(path string) {
	idx, ok := p.openEditors[path]
	if !ok {
		return
	}
	p.removeEditorTab(idx)
}

// ScrollTo brings the heading that fragment names, or the slide of a deck
// ("slide-2"), to the top of the document open on path. Asked for as a document
// opens, it holds until the document's images are in, which move the text.
func (p *Page) ScrollTo(path, fragment string) {
	ed := p.editorByPath[path]
	if ed == nil || fragment == "" {
		return
	}
	if v := p.slidesPane(path); v != nil {
		v.scrollTo(fragment)
		return
	}
	if p.images[path] != nil && p.images[path].waiting {
		p.images[path].anchor = fragment
	}
	ed.ScrollToAnchor(fragment)
}

// ClosePath closes the tab open on path, without asking about unsaved edits.
func (p *Page) ClosePath(path string) { p.removeEditorTabByPath(path) }

// SavePath saves the tab open on path, as its toolbar's Save button does.
func (p *Page) SavePath(path string) {
	if ed := p.editorByPath[path]; ed != nil && ed.OnSave != nil && p.takeSource(path) {
		ed.OnSave(ed.Path, ed.Source())
	}
}

// Reload reads the file open on path again and puts it in its tab, for a host
// that hears it changed. An editor with unsaved edits is left alone, also when
// they were typed while the read was out. Co-editing starts afresh on the text
// that was read.
func (p *Page) Reload(path string) {
	ed := p.editorByPath[path]
	if ed == nil || p.unsaved(path) {
		return
	}
	if _, binary := ed.Flavor.(*docx.DocxFlavor); binary {
		return
	}
	backend := p.backend
	p.readBoth(path, func(data []byte, err error, store ReviewStore, st ReviewState, reviewErr error) {
		if err != nil || p.backend != backend || p.editorByPath[path] != ed || p.unsaved(path) {
			return
		}
		same := p.HoldsFile(path, data)
		p.FileRead(path, data)
		if same {
			p.RefreshReview(path)
			return
		}
		review := &st
		if store == nil || reviewErr != nil {
			review = nil
			p.RefreshReview(path)
		}
		live := p.collabSessions[path]
		if live != nil {
			live.Close()
			delete(p.collabSessions, path)
		}
		y := ed.ScrollOffset()
		p.reloadWith(path, ed, string(data), review)
		ed.SetScrollOffset(y)
		if l := p.images[path]; l != nil {
			p.prefetchDocImages(ed, path, string(data), l)
		}
		if live != nil {
			p.attachCollab(path, ed)
		}
	})
}

// CoEditors is how many others co-edit the document open on path. The same person in
// another window is one too: their edits come and go like anybody's.
func (p *Page) CoEditors(path string) int {
	if s := p.collabSessions[path]; s != nil {
		return s.Others()
	}
	return 0
}

// persistEditor is the editor.OnSave callback: write src to disk under path,
// then record what was sent as saved, so the tab's dirty dot clears unless
// something was typed meanwhile. Toast reporting matches the file.save command
// behavior. While editing is off it writes nothing.
func (p *Page) persistEditor(path, src string) {
	if p.fs == nil {
		return
	}
	if p.readOnly {
		p.notify.Warning(saveTopic+path, "Editing is off, so "+path+" was not saved")
		return
	}
	ed := p.editorByPath[path]
	if ed != nil && p.Options.BeforeSave != nil && src == ed.Source() {
		p.Options.BeforeSave(path, ed)
		src = ed.Source()
	}
	data, err := p.fileBytes(path, src)
	if err != nil {
		p.saveFailed(path, err)
		return
	}
	var sent editors.SavePoint
	if ed != nil {
		sent = ed.SavePoint()
	}
	if s := p.reviewStore(); s != nil && ed != nil {
		points := map[string]editors.SavePoint{path: sent}
		reviews := p.reviewsToSave(points)
		p.saving++
		s.WriteReviewed([]files.BatchOp{{Kind: files.BatchWrite, Path: path, Data: data}}, reviews, func(r files.BatchResult, states map[string]ReviewState, reviewErr error) {
			defer p.savesEnded(1)
			err := r.Err
			if one := r.PathErrs[path]; one != nil {
				err = one
			}
			p.afterWrite(path, data, ed, sent, err)
			if err == nil {
				p.reviewsSaved(points, reviews, states, reviewErr)
			}
		})
		return
	}
	p.saving++
	p.fs.WriteFile(path, data, func(err error) {
		defer p.savesEnded(1)
		p.afterWrite(path, data, ed, sent, err)
	})
}

// WhenSaved runs fn once every save that is on its way has an answer: at once when none is.
// What is still unsaved then has failed, or was typed meanwhile.
func (p *Page) WhenSaved(fn func()) {
	p.whenSaved = append(p.whenSaved, fn)
	p.savesEnded(0)
}

func (p *Page) savesEnded(n int) {
	if p.saving -= n; p.saving > 0 {
		return
	}
	fns := p.whenSaved
	p.whenSaved = nil
	for _, fn := range fns {
		fn()
	}
}

// FileRead notes that the file open on path is data now, for a host that read
// it by itself and leaves the editor's text as it is. The next save ends the
// file as data does.
func (p *Page) FileRead(path string, data []byte) {
	if ed := p.editorByPath[path]; ed != nil {
		_, p.endings[path] = filetext.Split(ed.Flavor, data)
	}
}

// HoldsFile reports whether the editor open on path holds the text of data, a
// version of its file.
func (p *Page) HoldsFile(path string, data []byte) bool {
	ed := p.editorByPath[path]
	return ed != nil && filetext.Holds(ed.Flavor, ed.Source(), data)
}

// MarkSavedAs notes that the file open on path is data now, by somebody else's
// save, and that what the editor has beyond it is what is unsaved. Co-editors hear
// that this text goes with that file.
func (p *Page) MarkSavedAs(path string, data []byte) {
	p.markSavedAs(path, data)
	if s := p.collabSessions[path]; s != nil {
		s.BaselineMoved()
	}
}

func (p *Page) markSavedAs(path string, data []byte) {
	ed := p.editorByPath[path]
	if ed == nil {
		return
	}
	if _, binary := ed.Flavor.(*docx.DocxFlavor); binary {
		return
	}
	text, end := filetext.Split(ed.Flavor, data)
	if p.HoldsFile(path, data) {
		text = ed.Source()
	}
	p.endings[path] = end
	ed.MarkSavedAs(text)
}

// fileBytes is what a save of src writes to path: src, and the end the file had.
// .docx tabs save through the flavor's binary channel (SaveDocx); dirty tracking
// still rides the markdown Source proxy, which is deterministic for a given tree.
func (p *Page) fileBytes(path, src string) ([]byte, error) {
	if ed, ok := p.editorByPath[path]; ok {
		if df, ok := ed.Flavor.(*docx.DocxFlavor); ok {
			return df.SaveDocx(ed.Doc)
		}
		return filetext.Join(ed.Flavor, src, p.endings[path]), nil
	}
	return []byte(src), nil
}

// afterWrite follows up one file's save: sent is what ed held when the write
// was made, and is what counts as saved. An edit typed since stays unsaved.
func (p *Page) afterWrite(path string, data []byte, ed *editors.Editor, sent editors.SavePoint, err error) {
	if err != nil {
		p.saveFailed(path, err)
		return
	}
	if ed != nil {
		ed.MarkSavedAt(sent)
	}
	p.wasSaved(path, data)
}

func (p *Page) saveFailed(path string, err error) {
	p.notify.Error(saveTopic+path, "Save failed: "+err.Error())
}

// wasSaved follows up a save whose tab is already marked clean. data is the
// saved byte content, used to prove the new epoch to collab peers.
func (p *Page) wasSaved(path string, data []byte) {
	// A successful save compacts the session into a new epoch (announced to
	// peers).
	if s, ok := p.collabSessions[path]; ok {
		s.OnSaved(data)
	}
	p.notify.Success(saveTopic+path, "Saved "+path)
}

// FocusedEditor walks up from the dispatcher's focused widget looking for
// an Editor registered in editorByPath. Returns the file path and editor
// when found, or "" + nil otherwise.
func (p *Page) FocusedEditor() (string, *editors.Editor) {
	for w := dispatch.Focused(); w != nil; w = w.Parent() {
		ed, ok := w.(*editors.Editor)
		if !ok {
			continue
		}
		for path, registered := range p.editorByPath {
			if registered == ed {
				return path, ed
			}
		}
	}
	return "", nil
}

// SaveAll saves every dirty open editor tab and returns (succeeded, failed). A save that is
// still on its way when SaveAll returns is neither, see WhenSaved.
// When the backend is a files.Batcher one batch carries them all, and either
// every tab is saved or none is; otherwise each tab saves through its OnSave
// callback, and one failure does not stop the others. Success is determined
// by re-checking IsDirty afterwards: only a successful write marks an editor
// saved, so one that is still dirty is a save that failed (the failure already
// surfaced through its toast). Clean editors are skipped to avoid spurious
// writes.
func (p *Page) SaveAll() (succeeded, failed int) {
	if b, ok := p.fs.(files.Batcher); ok && !p.readOnly {
		return p.saveAllBatch(b)
	}
	for path, ed := range p.editorByPath {
		if !p.unsaved(path) || ed.OnSave == nil {
			continue
		}
		if !p.takeSource(path) {
			failed++
			continue
		}
		out := p.saving
		ed.OnSave(ed.Path, ed.Source())
		switch {
		case !ed.IsDirty():
			succeeded++
		case p.saving == out:
			failed++
		}
	}
	return succeeded, failed
}

// saveAllBatch is SaveAll over a backend that writes several files as one
// change. A tab whose document cannot be encoded reports that and stays out of
// the batch.
func (p *Page) saveAllBatch(b files.Batcher) (succeeded, failed int) {
	type sent struct {
		ed *editors.Editor
		at editors.SavePoint
	}
	var ops []files.BatchOp
	tabs := map[string]sent{}
	var dirty []*editors.Editor
	out := p.saving
	for _, path := range p.DirtyEditorPaths() {
		ed := p.editorByPath[path]
		if ed.OnSave == nil {
			continue
		}
		if !p.takeSource(path) {
			failed++
			continue
		}
		dirty = append(dirty, ed)
		if p.Options.BeforeSave != nil {
			p.Options.BeforeSave(path, ed)
		}
		at := ed.SavePoint()
		data, err := p.fileBytes(path, at.Source)
		if err != nil {
			p.saveFailed(path, err)
			continue
		}
		ops = append(ops, files.BatchOp{Kind: files.BatchWrite, Path: path, Data: data})
		tabs[path] = sent{ed, at}
	}
	if len(ops) > 0 {
		points := map[string]editors.SavePoint{}
		for path, t := range tabs {
			points[path] = t.at
		}
		p.saving += len(ops)
		finish := func(r files.BatchResult) {
			for _, op := range ops {
				if r.Err != nil {
					err := r.PathErrs[op.Path]
					if err == nil {
						err = fmt.Errorf("no file was saved: %w", r.Err)
					}
					p.saveFailed(op.Path, err)
					continue
				}
				// The text that was sent, not what the editor holds now: an
				// edit typed while the batch was out stays unsaved.
				tabs[op.Path].ed.MarkSavedAt(tabs[op.Path].at)
				p.wasSaved(op.Path, op.Data)
			}
		}
		if s := p.reviewStore(); s != nil {
			reviews := p.reviewsToSave(points)
			s.WriteReviewed(ops, reviews, func(r files.BatchResult, states map[string]ReviewState, reviewErr error) {
				defer p.savesEnded(len(ops))
				finish(r)
				if r.Err == nil {
					p.reviewsSaved(points, reviews, states, reviewErr)
				}
			})
		} else {
			b.WriteBatch(ops, func(r files.BatchResult) {
				defer p.savesEnded(len(ops))
				finish(r)
			})
		}
	}
	for _, ed := range dirty {
		switch _, sent := tabs[ed.Path]; {
		case !ed.IsDirty():
			succeeded++
		case !sent || p.saving == out:
			failed++
		}
	}
	return succeeded, failed
}

// CloseAllEditors drops every editor tab without prompting. Callers check
// HasUnsavedChanges first and prompt (Save / Discard / Cancel).
func (p *Page) CloseAllEditors() {
	if p.editorsTabs == nil {
		return
	}
	for len(p.openEditors) > 0 {
		p.removeEditorTab(0)
	}
}

// Rebind points a wired page at another backend and explorer root. Open editor
// tabs are left alone — they keep their in-memory content but would save
// through the new backend — so callers close them first (CloseAllEditors) and
// only then rebind. Call UseCollab first when the relay changes with it.
func (p *Page) Rebind(fs files.FS, root string) {
	p.UseFS(fs, root)
	fe := p.explorer()
	if fe == nil {
		return
	}
	p.bindExplorer(fe)
	fe.SetRoots(p.explorerRoots())
}

// OpenPaths returns the paths open in tabs, in tab order.
func (p *Page) OpenPaths() []string {
	out := make([]string, 0, len(p.openEditors))
	for path := range p.openEditors {
		out = append(out, path)
	}
	sort.Slice(out, func(i, j int) bool { return p.openEditors[out[i]] < p.openEditors[out[j]] })
	return out
}

// CommentSource is what the comment margin of the document open on path shows,
// nil when it has none.
func (p *Page) CommentSource(path string) *discussion.EditorSource {
	if p.editorByPath[path] == nil {
		return nil
	}
	return p.commentSrcs["editor-"+path+"-comments"]
}

// EditorAt returns the editor open on path, or nil.
func (p *Page) EditorAt(path string) *editors.Editor { return p.editorByPath[path] }
