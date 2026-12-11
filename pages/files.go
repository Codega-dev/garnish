package pages

import (
	"context"
	"fmt"
	"image"
	"os/user"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"example.com/garnish/app/collab"
	"example.com/garnish/app/discussion"
	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/imagestore"
	"example.com/garnish/app/omniblocks"
	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/widgetembed"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/clipboard"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/editors/docx"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Files is the root of pages/files.glimmer.go and owns the open-editor
// state for the file-browser tab.
//
// **invariant:** openEditors and editorByPath are always mutually
// consistent: a path present in one is present in both. Dirty tracking
// is delegated to each editor's IsDirty(); no parallel baseline map.
// **invariant:** collabSessions keys are a subset of editorByPath keys:
// a session exists only for an open editor, and closing the tab closes
// the session.
type Files struct {
	*core.BaseWidget
	// commentSrcs holds each open prose tab's comment source by margin id.
	commentSrcs  map[string]*discussion.EditorSource
	openEditors  map[string]int
	editorByPath map[string]*editors.Editor
	editorsTabs  *inputs.TabView
	setStatus    func(string)
	// fs is the backend the explorer + open/save are expressed against.
	// Production binds the B2-backed omni Files store in Wire; tests inject a
	// local/in-memory files.FS via UseFS. fsRoot is the explorer's root path
	// for that backend ("/" for the Files store; the working dir for a local
	// FS).
	fs     files.FS
	fsRoot string
	// alert surfaces file-open failures (read errors, or a panic while
	// building the editor) instead of the open silently doing nothing.
	alert *inputs.NotificationList
	// collabRelay/collabExec transport live sync when set (server backend
	// in Wire, or an explicit UseCollab in tests). Nil keeps every editor
	// on its LocalOpLog: fully functional, no sync. collabSessions holds
	// one live session per open path; see the Files invariant.
	collabRelay    collab.Relay
	collabExec     collab.Executor
	collabSessions map[string]*collab.Session
	// fonts is the Google Fonts environment. nil when no API key is configured
	// or while the catalog is still loading. The font picker appears in the
	// toolbar only for font-aware flavors (SupportsFonts) when this is set.
	fonts *fontstore.Env
}

// UseFS overrides the storage backend and explorer root before Wire. Tests
// inject a local or in-memory files.FS so editor/tab behaviour can be
// exercised without a server; production lets Wire default to the B2 store.
func (f *Files) UseFS(fs files.FS, root string) {
	f.fs = fs
	f.fsRoot = root
}

// UseCollab enables live sync for subsequently opened editors over relay,
// with exec serving peer-identity resolution. Tests inject a fake relay
// (and a stub exec or none with local-only expectations); production Wire
// builds the GQL relay when it defaults to the server backend. Nil relay
// keeps editors on their LocalOpLog.
func (f *Files) UseCollab(relay collab.Relay, exec collab.Executor) {
	f.collabRelay = relay
	f.collabExec = exec
}

// SetFonts wires in the font environment after async catalog loading completes.
// Safe to call at any time; editors opened before it arrives won't have the
// picker, but that's acceptable — they're typically opened after startup.
func (f *Files) SetFonts(env *fontstore.Env) {
	f.fonts = env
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

// NewFiles builds the Files page layout.
func NewFiles() *Files {
	f := &Files{
		BaseWidget:     core.NewBaseWidget("files"),
		openEditors:    map[string]int{},
		editorByPath:   map[string]*editors.Editor{},
		collabSessions: map[string]*collab.Session{},
	}
	f.Build()
	return f
}

// Wire wires the files+editors page: file explorer rooted at the working
// directory, double-click opens the file in a new editor tab in the right-hand
// TabView. Tabs reuse for already-open files.
func (f *Files) Wire(setStatus func(string)) {
	f.setStatus = setStatus
	feW := core.FindByID(f, "files-page-explorer")
	tabsW := core.FindByID(f, "files-editors-tabs")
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
	f.editorsTabs = tabs
	f.alert, _ = core.FindByID(f, "file-browser-alert").(*inputs.NotificationList)
	if f.alert != nil {
		f.alert.Hide()
	}
	// Closable=true reserves the per-tab close-button slot — must be set
	// before any AddTab call or no slot is allocated. OnTabClose owns the
	// path-bookkeeping cleanup; TabView leaves RemoveTab to us when
	// OnTabClose is set.
	tabs.Closable = true
	tabs.SubscribeTabClose(func(idx int) { f.closeEditorTab(idx) })

	// "Double-click a file..." prompt label — only useful when no editor
	// tabs are open. Detach from its parent the moment the first file
	// opens so it doesn't keep occupying space above the tab strip.
	titleW := core.FindByID(f, "files-editors-title")
	titleParent := core.FindByID(f, "files-editors-slot")
	// Bind the explorer to the file backend. SetFS wires new / rename /
	// delete / move through fs and drives refresh off fs.Changes(); listing,
	// open, and save all go through the same handle. Production defaults to
	// the B2-backed omni Files store; tests inject a local FS via UseFS.
	// Connection / list failures surface in the file-browser alert.
	if f.fs == nil {
		client := gql.ClientFromAppSettings()
		f.fs = omnifs.NewFilesFS(client)
		f.fsRoot = "/"
		if f.collabRelay == nil {
			// Server backend: live sync rides the same endpoint. A
			// configured-but-unreachable server degrades each session to
			// local-only at open (bounded resolution), never wedging.
			f.collabRelay = &collab.GQLRelay{Exec: client, Endpoint: client.Endpoint, APIKey: client.APIKey}
			f.collabExec = client
		}
	}
	fe.SetFS(f.fs)
	// Surface any FS operation failure — a failed create / rename / delete, or
	// a listing / connection error — in the inline alert. Without this the op
	// vanishes silently and the user can't tell why nothing happened. The
	// explorer funnels every async op's error here, so this covers all FS
	// backends (the live B2 store and the test-injected local FS alike).
	if f.alert != nil {
		fe.SubscribeError(func(err error) {
			f.alert.ShowError(err.Error())
			f.Repaint()
		})
	}
	// Hide binary files so the tree shows only what the editor can open.
	// Directories always show (glimmer keeps them regardless of Filter).
	fe.Filter = func(e files.FileEntry) bool { return !isBinaryFile(e.Name) }
	fe.NewFileBase = "untitled"
	fe.SetRoots(f.explorerRoots())
	fe.SubscribeOpenFile(func(e files.FileEntry) {
		if e.IsDir {
			return
		}
		if idx, found := f.openEditors[e.Path]; found {
			tabs.Select(idx)
			return
		}
		// Read the file through the FS (async-shaped; inline for localfs,
		// deferred for a remote FS). The tab materialises in the callback.
		f.fs.ReadFile(e.Path, "", func(data []byte, rerr error) {
			if rerr != nil {
				f.showOpenError(e.Path, "couldn't read file: "+rerr.Error())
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
				view, ed, perr = f.buildDocxEditorTab(e.Path, data)
			} else {
				view, ed, perr = f.buildEditorTab(e.Path, string(data))
			}
			if perr != nil {
				f.showOpenError(e.Path, perr.Error())
				return
			}
			f.clearOpenError() // a prior failure's alert shouldn't linger
			idx := tabs.Stack().Count()
			tabs.AddTab(path.Base(e.Path), view)
			tabs.Select(idx)
			dot := inputs.NewBadge(tabs.ID() + "_dirty_" + strconv.Itoa(idx))
			dot.SetDot()
			dot.SetColor(theme.Active().Tokens.Primary)
			dot.SetVisible(false)
			tabs.SetTabBadge(idx, dot)
			f.openEditors[e.Path] = idx
			f.editorByPath[e.Path] = ed
			f.attachCollab(e.Path, ed)
			p := e.Path
			// Dirty-dot tracking rides the editor's dirtyChanged publisher
			// instead of recomputing Source() != baseline on every keystroke.
			ed.SubscribeDirtyChanged(func(dirty bool) {
				if b := tabs.TabBadge(f.openEditors[p]); b != nil {
					b.SetVisible(dirty)
					tabs.Repaint()
				}
			})
			if titleW != nil && titleParent != nil {
				titleParent.RemoveChild(titleW)
				titleW = nil
				titleParent.Repaint()
			}
		})
	})
}

// explorerRoots returns the file page's top-level folders: the storage root,
// plus — in dev mode when the backend serves local paths (a real fsRoot, not the
// "/" server sentinel) — the glimmer package subtree of the local checkout,
// so its .glimmer.go files can be edited here too (one layer: the packages,
// not checkout-over-package). It uses the FileExplorer's multi-root support rather than a
// per-explorer overlay, so there is one file-explorer mechanism.
func (f *Files) explorerRoots() []files.Root {
	label := path.Base(f.fsRoot)
	if f.fsRoot == "/" || label == "" {
		label = f.fsRoot
	}
	roots := []files.Root{{Path: f.fsRoot, Label: label}}
	if cards.DevEditGlimmerVariants && f.fsRoot != "/" {
		if pkgDir, moduleDir, ok := glimmerExplorerRoot(); ok {
			if fsClean := filepath.Clean(f.fsRoot); pkgDir != fsClean && moduleDir != fsClean {
				roots = append(roots, files.Root{Path: pkgDir, Label: "glimmer"})
			}
		}
	}
	return roots
}

// openEditorForPath picks an editor flavor based on file extension and
// opens the editor pre-populated with the file's current contents.
// Markdown and glimmerdoc files get a host image loader wired through
// OnLoadImage so ![]() embeds resolve against the document's directory.
//
// Returns (display, ed): display is what the tab strip mounts (a Go file
// gets wrapped in a toolbar+editor pane; other types display the editor
// directly). ed is the underlying *Editor for dirty/save tracking.
//
// OnSave is wired here (rather than at the call site) so the EditorToolbar
// already sees a non-nil OnSave at construction time and surfaces the
// Save button on first Draw.
func (f *Files) openEditorForPath(path, src string) (core.Widget, *editors.Editor) {
	id := "editor-" + path
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		flavor := f.goFlavor()
		ed := editors.NewEditor(id, flavor)
		flavor.RegisterValidators(ed)
		doc := flavor.Parse(src)
		ed.Doc = doc
		if l, ok := ed.OpLog.(*editors.LocalOpLog); ok {
			l.SetDoc(doc)
		}
		first := editors.FirstPosition(doc)
		ed.Selection = editors.Range{Anchor: first, Focus: first}
		ed.Path = path
		ed.OnSave = f.persistEditor
		return f.wrapWithToolbar(id, ed), ed
	case ".md":
		onLoad, store := f.markdownImageLoader(path)
		fl := editors.MarkdownFlavor{OnLoadImage: onLoad, StrikeCompletedTasks: true}
		ed := editors.NewEditorFromSource(id, src, fl)
		ed.Path = path
		ed.OnSave = f.persistEditor
		wireImagePaste(ed)
		// Store-backed images load from the Files store and appear on reload; a
		// local-FS loader resolves synchronously so store is nil there.
		if store != nil {
			f.prefetchDocImages(ed, path, src, store)
		}
		// A formatting toolbar (Bold / Italic / headings / lists / image /
		// table) rides above markdown tabs, same as the old standalone
		// editor showed. The comment margin rides beside it.
		return f.wrapWithToolbarAndComments(id, ed), ed
	case ".rtxt":
		ed := editors.NewEditorFromSource(id, src, editors.RichTextFlavor{})
		ed.Path = path
		ed.OnSave = f.persistEditor
		return f.wrapWithToolbar(id, ed), ed
	case ".gdoc":
		onLoad, store := f.markdownImageLoader(path)
		fl := editors.NewGlimmerDocFlavor()
		fl.OnLoadImage = onLoad
		fl.StrikeCompletedTasks = true
		// "widget" kind materialises any catalog widget from
		// attrs[typeName,props]. Hosts seed attrs via
		// fl.SeedEmbedAttrs(id, ...) before Parse so the sentinel
		// `{{widget:id}}` resolves to the right widget. V1 has no
		// source-format round-trip for widget attrs — persistence is
		// host-managed.
		fl.EmbedRegistry["widget"] = func(id string, attrs map[string]any) editors.EmbedRenderer {
			return widgetembed.New(id, attrs)
		}
		ed := editors.NewEditorFromSource(id, src, fl)
		ed.Path = path
		ed.OnSave = f.persistEditor
		wireImagePaste(ed)
		if store != nil {
			f.prefetchDocImages(ed, path, src, store)
		}
		// GlimmerDoc tabs get the formatting toolbar plus an Insert-Widget
		// affordance (drops a live widget into the document) — the
		// widget-authoring experience the old EditorPage carried.
		return wrapGDocWithToolbar(id, ed, fl), ed
	default:
		ed := editors.NewEditorFromSource(id, src, editors.PlainTextFlavor{})
		ed.Path = path
		ed.OnSave = f.persistEditor
		return ed, ed
	}
}

// buildDocxEditorTab constructs the editor view for a .docx file,
// recovering from a panic during parse/construction like buildEditorTab.
// OpenDocx errors (corrupt archives) surface as open failures; images ride
// the returned flavor's own media loader. Pasted-image wiring stays off in
// M1: the writer cannot resolve store URLs back to bytes, so pasting an
// image would insert a reference the next save drops.
//
// The omni-table fence builder is registered before parsing (idempotent —
// MainPage registers it too) so table fences open live rather than as
// code. A snapshot provider renders each live fence to its save-time
// preview image: Word shows the pixels, while reopening drops the drawing
// once the fence goes live again and re-queries.
func (f *Files) buildDocxEditorTab(p string, data []byte) (view core.Widget, ed *editors.Editor, err error) {
	defer func() {
		if r := recover(); r != nil {
			view, ed, err = nil, nil, fmt.Errorf("%v", r)
		}
	}()
	omniblocks.Register()
	fl, doc, oerr := docx.OpenDocx(data)
	if oerr != nil {
		return nil, nil, oerr
	}
	fl.StrikeCompletedTasks = true
	id := "editor-" + p
	ed = editors.NewEditor(id, fl)
	fl.Snapshot = func(info, body string) image.Image { return docxFenceSnapshot(ed, info, body) }
	ed.Doc = doc
	ed.Comments = fl.Comments
	if l, ok := ed.OpLog.(*editors.LocalOpLog); ok {
		l.SetDoc(doc)
	}
	first := editors.FirstPosition(doc)
	ed.Selection = editors.Range{Anchor: first, Focus: first}
	ed.Path = p
	ed.OnSave = f.persistEditor
	return f.wrapWithToolbarAndComments(id, ed), ed, nil
}

// buildEditorTab constructs the editor view for a file, recovering from a
// panic during parse/construction so a malformed document surfaces as an
// error instead of silently failing to open (or crashing the app).
func (f *Files) buildEditorTab(p, src string) (view core.Widget, ed *editors.Editor, err error) {
	defer func() {
		if r := recover(); r != nil {
			view, ed, err = nil, nil, fmt.Errorf("%v", r)
		}
	}()
	view, ed = f.openEditorForPath(p, src)
	return view, ed, nil
}

// showOpenError surfaces a file-open failure in the file-browser alert (and
// the status bar). msg is the reason; the file's base name anchors it.
func (f *Files) showOpenError(p, msg string) {
	if f.setStatus != nil {
		f.setStatus("Open failed: " + msg)
	}
	if f.alert == nil {
		return
	}
	// ShowError sets the body through SetBody (the selectable alert renders a
	// child label, not the Body field) and switches to the Error tone — a
	// direct Body write here paints an empty banner.
	f.alert.ShowError("Can't open " + path.Base(p) + " — " + msg)
	f.Repaint()
}

// clearOpenError hides the file-browser alert after a successful open.
func (f *Files) clearOpenError() {
	if f.alert != nil {
		f.alert.Hide()
	}
}

// wireImagePaste connects an image-capable editor (Markdown / GlimmerDoc)
// to clipboard-image paste and local image storage. Pasting an image, or
// adding one via the Insert-Image dialog, writes the bytes to an assets
// folder beside the document (imagestore.Local) and embeds a relative
// path. The clipboard image read is provided by the installed OS adapter
// (cmd/garnish); on platforms / builds without one, GetClipboardImage
// reports no image and paste stays text-only. ed.Path is read lazily so
// images land beside the doc even if it's saved after opening.
func wireImagePaste(ed *editors.Editor) {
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

// wrapWithToolbar stacks an EditorToolbar above ed. When the flavor reports
// SupportsFonts and a font environment is available, a FontPicker is added
// as the first prefix command so the user can set a per-run typeface.
func (f *Files) wrapWithToolbar(id string, ed *editors.Editor) core.Widget {
	pane := core.NewBaseWidget(id + "-pane")
	pane.SetLayout(layout.NewVerticalLayout(0))
	pane.SetStretch(1, 1)
	tb := editors.NewEditorToolbar(ed)
	if ed.Flavor != nil && ed.Flavor.SupportsFonts() && f.fonts != nil {
		picker := inputs.NewFontPicker(id + "-font-picker")
		picker.SetQuerySource(fontstore.NewSource(f.fonts.Catalog)) // full Google-Fonts search
		// Previews render at regular weight: the picker shows the
		// typeface, not its marks.
		picker.FaceFor = func(family string, emPx float64) canvas.Face {
			return f.fonts.Registry.Face(canvas.FaceSpec{Family: family, SizePx: emPx, Weight: 400})
		}
		picker.SubscribeSelect(func(ev inputs.FontSelectEvent) {
			family, ready := ev.Family, ev.Ready
			if f.fonts.Registry.Has(family) {
				// Upright known, but the slanted cut may still be
				// missing: fetch it in the background — synthesis
				// covers slanted runs until it lands.
				if !f.fonts.Registry.HasItalic(family) && f.fonts.Catalog != nil && f.fonts.Cache != nil {
					go func() {
						if ib, err := f.fonts.Catalog.DownloadItalic(context.Background(), family, f.fonts.Cache); err == nil {
							_ = f.fonts.Registry.RegisterItalic(family, ib)
						}
					}()
				}
				ready()
				return
			}
			if f.fonts.Catalog == nil || f.fonts.Cache == nil {
				return
			}
			go func() {
				b, err := f.fonts.Catalog.Download(context.Background(), family, f.fonts.Cache)
				if err != nil {
					return
				}
				if err := f.fonts.Registry.Register(family, b); err != nil {
					return
				}
				ready()
				// Slanted runs need the italic cut too: fetch it in the
				// background without holding up readiness — upright
				// text (and the ready signal) must not wait on it.
				// Skip when already registered.
				if !f.fonts.Registry.HasItalic(family) {
					if ib, err := f.fonts.Catalog.DownloadItalic(context.Background(), family, f.fonts.Cache); err == nil {
						_ = f.fonts.Registry.RegisterItalic(family, ib)
					}
				}
			}()
		})
		picker.SubscribeChanged(func(family string) {
			ed.SetFontFamily(family)
			ed.AcceptFocus()
		})
		tb.PrefixCommands = []editors.Command{
			{Widget: picker, WidgetWidth: 220},
			{Separator: true},
		}
		tb.Refresh()
	}
	pane.AddChild(tb)
	pane.AddChild(ed)
	return pane
}

// wrapWithToolbarAndComments is wrapWithToolbar plus a comment margin:
// the editor reads as a paper sheet on a recessed canvas gutter, and a
// fixed-width CommentPanel rides beside it. Used by prose tabs (markdown,
// docx) where threads live. The margin stays visible when empty — its
// composer is the only way to open a thread, so hiding it would strand
// the feature.
func (f *Files) wrapWithToolbarAndComments(id string, ed *editors.Editor) core.Widget {
	tok := theme.Active().Tokens
	pane := core.NewBaseWidget(id + "-pane")
	pane.SetLayout(layout.NewVerticalLayout(0))
	pane.SetStretch(1, 1)
	tb := editors.NewEditorToolbar(ed)
	pane.AddChild(tb)
	row := core.NewBaseWidget(id + "-row")
	row.SetLayout(layout.NewHorizontalLayout(0))
	row.SetStretch(1, 1)
	// Canvas: the recessed ground the sheet rests on. Fixed-size blank
	// pads open the gutters (top/sides/bottom) so the gray reads around
	// the white sheet Docs-style. All fills are theme tokens, never raw.
	canvasBox := inputs.NewContainer(id + "-canvas")
	canvasBox.Fill = theme.ColorValue{Token: "SurfaceDim"}
	canvasBox.SetLayout(layout.NewVerticalLayout(0))
	canvasBox.SetStretch(1, 1)
	gut := tok.Space(4)
	topPad := inputs.NewContainer(id + "-pad-top")
	topPad.SetFixedSize(0, gut)
	canvasBox.AddChild(topPad)
	midRow := core.NewBaseWidget(id + "-midrow")
	midRow.SetLayout(layout.NewHorizontalLayout(0))
	midRow.SetStretch(1, 1)
	leftPad := inputs.NewContainer(id + "-pad-left")
	leftPad.SetFixedSize(gut, 0)
	midRow.AddChild(leftPad)
	ed.Fill = theme.ColorValue{Token: "Surface"}
	ed.SetStretch(1, 1)
	midRow.AddChild(ed)
	rightPad := inputs.NewContainer(id + "-pad-right")
	rightPad.SetFixedSize(gut, 0)
	midRow.AddChild(rightPad)
	canvasBox.AddChild(midRow)
	botPad := inputs.NewContainer(id + "-pad-bottom")
	botPad.SetFixedSize(0, gut)
	canvasBox.AddChild(botPad)
	row.AddChild(canvasBox)
	row.AddChild(f.mountComments(id+"-comments", ed))
	pane.AddChild(row)
	return pane
}

// commentsWidth is the fixed width of the comment margin.
const commentsWidth = 320

// mountComments builds the comment margin for ed: a Discussion over the
// editor's comment store with Selection / Document modes. The source is
// remembered by widget id so a live collab session can re-sign it.
func (f *Files) mountComments(id string, ed *editors.Editor) core.Widget {
	d := inputs.NewDiscussion(id)
	d.SetFixedSize(commentsWidth, 0)
	d.SetStretch(0, 1)
	src := discussion.NewEditorSource(nil, ed)
	src.SetAuthor(commentAuthor())
	src.Bind(d)
	if f.commentSrcs == nil {
		f.commentSrcs = map[string]*discussion.EditorSource{}
	}
	f.commentSrcs[id] = src
	return d
}

// commentAuthor signs new threads and replies: the OS user, falling back
// to a stub. Phase 5 replaces this with the server-vouched actor ID.
func commentAuthor() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return "author"
}

// attachCollab swaps a newly opened editor onto a MergeOpLog and opens a
// sync session when collab is enabled (UseCollab or the server backend in
// Wire). With no relay the editor keeps its LocalOpLog and the save path
// is untouched. Sessions resolve the peer ID at Start (bounded); failure
// degrades to local-only, never to half-connected publishing.
func (f *Files) attachCollab(path string, ed *editors.Editor) {
	if f.collabRelay == nil || ed == nil || ed.Doc == nil {
		return
	}
	mlog := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = mlog
	sess := collab.New(collab.Config{
		DocID: path, Editor: ed, Log: mlog,
		Relay: f.collabRelay, Exec: f.collabExec,
		Flavor: ed.Flavor, ResolveEmbed: collabEmbedFactory(ed.Flavor),
	})
	if f.collabSessions == nil {
		f.collabSessions = map[string]*collab.Session{}
	}
	f.collabSessions[path] = sess
	sess.Start(context.Background())
	// A live session vouches the author: promote the comment margin from
	// the OS-username default so threads and ops sign one identity.
	// Plain/toolbared tabs have no margin — the lookup simply misses.
	if sess.Live() {
		if src := f.commentSrcs["editor-"+path+"-comments"]; src != nil {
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

// wrapGDocWithToolbar is wrapWithToolbar plus an "Insert Widget" toolbar
// command for GlimmerDoc tabs, bound to this editor + its flavor. Each
// tab keeps its own widget counter via the closure, so ids stay unique
// per document.
func wrapGDocWithToolbar(id string, ed *editors.Editor, fl *editors.GlimmerDocFlavor) core.Widget {
	pane := core.NewBaseWidget(id + "-pane")
	pane.SetLayout(layout.NewVerticalLayout(0))
	pane.SetStretch(1, 1)
	tb := editors.NewEditorToolbar(ed)
	seq := 0
	tb.PrefixCommands = []editors.Command{
		{Label: "Insert Widget", Icon: theme.IconAdd, Apply: func(e *editors.Editor) {
			seq++
			insertButtonEmbed(e, fl, seq)
		}},
	}
	tb.Refresh()
	pane.AddChild(tb)
	pane.AddChild(ed)
	return pane
}

// insertButtonEmbed seeds attrs for a fresh Button widget, inserts the
// matching {{widget:id}} sentinel at the caret, and expands sentinels in
// place so the embed materialises immediately. Carried over from the
// retired standalone EditorPage. The post-insert ExpandSentinels mutates
// the block's children directly (fine for v1: the embed needn't undo
// independently of the sentinel text), so the caret is reset to the doc
// start rather than left on a destroyed leaf.
func insertButtonEmbed(ed *editors.Editor, fl *editors.GlimmerDocFlavor, seq int) {
	if ed == nil || fl == nil {
		return
	}
	wid := fmt.Sprintf("widget-%d", seq)
	fl.SeedEmbedAttrs(wid, map[string]any{
		widgetembed.AttrTypeName: "*inputs.Button",
		widgetembed.AttrProps:    map[string]any{"text": "Button"},
	})
	ed.InsertText(ed.Selection.Focus, "{{widget:"+wid+"}}")
	fl.ExpandSentinels(ed.Doc)
	first := editors.FirstPosition(ed.Doc)
	ed.Selection = editors.Range{Anchor: first, Focus: first}
	ed.Repaint()
}

// closeEditorTab is the tab strip's close hook. A dirty tab prompts for
// Save / Discard / Cancel instead of closing; a clean tab closes at once.
func (f *Files) closeEditorTab(idx int) {
	if f.editorsTabs == nil {
		return
	}
	for path, i := range f.openEditors {
		if i == idx {
			if ed, ok := f.editorByPath[path]; ok && ed != nil && ed.IsDirty() {
				f.confirmCloseEditorTab(idx, path, ed)
				return
			}
			break
		}
	}
	f.removeEditorTab(idx)
}

// removeEditorTab drops the editor tab at idx and rebuilds the openEditors
// index around the removal. It is the shared tail of the direct close and
// the confirm dialog's Save / Discard actions.
func (f *Files) removeEditorTab(idx int) {
	if f.editorsTabs == nil {
		return
	}
	var closedPath string
	for path, i := range f.openEditors {
		if i == idx {
			closedPath = path
			break
		}
	}
	f.editorsTabs.RemoveTab(idx)
	if closedPath != "" {
		delete(f.openEditors, closedPath)
		delete(f.editorByPath, closedPath)
		if s, ok := f.collabSessions[closedPath]; ok {
			s.Close()
			delete(f.collabSessions, closedPath)
		}
	}
	for path, i := range f.openEditors {
		if i > idx {
			f.openEditors[path] = i - 1
		}
	}
}

// removeEditorTabByPath drops the tab open on path, if any. The async save
// path uses it because tab indices shift as other tabs close while the
// write is in flight — the path stays stable where the index doesn't.
func (f *Files) removeEditorTabByPath(path string) {
	idx, ok := f.openEditors[path]
	if !ok {
		return
	}
	f.removeEditorTab(idx)
}

// persistEditor is the editor.OnSave callback: write src to disk under
// path, then MarkSaved on success so the editor clears its dirty flag and
// the tab's dirty dot via SubscribeDirtyChanged. Status reporting matches
// the previous file.save command behavior. .docx tabs save through the
// flavor's binary channel (SaveDocx); dirty tracking still rides the
// markdown Source proxy, which is deterministic for a given tree.
func (f *Files) persistEditor(p, src string) {
	if f.fs == nil {
		return
	}
	if ed, ok := f.editorByPath[p]; ok {
		if df, ok := ed.Flavor.(*docx.DocxFlavor); ok {
			data, err := df.SaveDocx(ed.Doc)
			if err != nil {
				if f.setStatus != nil {
					f.setStatus("Save failed: " + err.Error())
				}
				return
			}
			f.fs.WriteFile(p, data, func(err error) { f.afterWrite(p, err) })
			return
		}
	}
	f.fs.WriteFile(p, []byte(src), func(err error) { f.afterWrite(p, err) })
}

// afterWrite clears the dirty flag and reports status after a save write
// completes, shared by the text and .docx save paths.
func (f *Files) afterWrite(p string, err error) {
	if err != nil {
		if f.setStatus != nil {
			f.setStatus("Save failed: " + err.Error())
		}
		return
	}
	if ed, ok := f.editorByPath[p]; ok {
		ed.MarkSaved()
	}
	// A successful save compacts the session into a new epoch (announced
	// to peers); the dirty dot already cleared via MarkSaved above.
	if s, ok := f.collabSessions[p]; ok {
		s.OnSaved()
	}
	if f.setStatus != nil {
		f.setStatus("Saved " + p)
	}
}

// FocusedEditor walks up from the dispatcher's focused widget looking for
// an Editor registered in editorByPath. Returns the file path and editor
// when found, or "" + nil otherwise.
func (f *Files) FocusedEditor() (string, *editors.Editor) {
	for w := dispatch.Focused(); w != nil; w = w.Parent() {
		ed, ok := w.(*editors.Editor)
		if !ok {
			continue
		}
		for path, registered := range f.editorByPath {
			if registered == ed {
				return path, ed
			}
		}
	}
	return "", nil
}

// SaveAll saves every dirty open editor tab via its OnSave callback and
// returns (succeeded, failed). Success is determined by re-checking
// IsDirty after OnSave returns: persistEditor only calls MarkSaved on a
// successful os.WriteFile, and the editor invariant guarantees MarkSaved
// is the only path that clears dirty — so a still-dirty editor after
// OnSave is a save that failed (the failure already surfaced through
// setStatus). Clean editors are skipped to avoid spurious writes.
func (f *Files) SaveAll() (succeeded, failed int) {
	for _, ed := range f.editorByPath {
		if !ed.IsDirty() || ed.OnSave == nil {
			continue
		}
		ed.OnSave(ed.Path, ed.Source())
		if ed.IsDirty() {
			failed++
		} else {
			succeeded++
		}
	}
	return succeeded, failed
}

// CloseAllEditors drops every editor tab without prompting. Callers check
// HasUnsavedChanges first and prompt (Save / Discard / Cancel), same as a
// project switch does before retargeting the file backend.
func (f *Files) CloseAllEditors() {
	if f.editorsTabs == nil {
		return
	}
	for len(f.openEditors) > 0 {
		f.removeEditorTab(0)
	}
}

// RetargetServer rebinds the explorer to a fresh server Files store for the
// current project binding. Open editor tabs are left alone — they keep
// their in-memory content but would still save through the old backend —
// so callers close them first (CloseAllEditors) and only then retarget.
// The collab relay follows the new binding (closing editors already tore
// their sessions down).
func (f *Files) RetargetServer() {
	client := gql.ClientFromAppSettings()
	fs := omnifs.NewFilesFS(client)
	f.fs = fs
	f.collabRelay = &collab.GQLRelay{Exec: client, Endpoint: client.Endpoint, APIKey: client.APIKey}
	f.collabExec = client
	fe, ok := core.FindByID(f, "files-page-explorer").(*files.FileExplorer)
	if !ok || fe == nil {
		return
	}
	fe.SetFS(fs)
	fe.SetRoots(f.explorerRoots())
}
