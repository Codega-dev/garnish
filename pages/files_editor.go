package pages

import (
	"context"
	"path"
	"path/filepath"
	"strings"

	"example.com/garnish/app/discussion"
	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// FilesEditor is the Docs-grade editor page scaffolded from the
// editor-docs-redesign anatomy (round 3): chrome bar, full-width format
// toolbar, explorer | paper | comments splitter, a suggestion example card,
// and composer + thread cards.
//
// **invariant:** currentPath names the file backing ed, or both are empty
// when no document is open. The paper card and the comments rail always
// show the open document: opening a file swaps both, so they never
// disagree. Dirty tracking rides ed.IsDirty(); no parallel baseline map.
type FilesEditor struct {
	*core.BaseWidget

	currentPath string
	ed          *editors.Editor
	// doc is the editor Build declares (files-editor-document-editor); ed
	// points at it once a document is open, so ed stays nil until then.
	doc *editors.Editor
	// comments is the rail's comment source, bound to the declared
	// Discussion on the first Markdown open and re-pointed at each new
	// document's store after that.
	comments  *discussion.EditorSource
	setStatus func(string)
	fs        files.FS
	fsRoot    string
	// fonts is the Google Fonts environment. nil until SetFonts delivers
	// the catalog after async loading; the toolbar picker wires then.
	// fontsWired guards the one-time subscription.
	fonts      *fontstore.Env
	fontsWired bool
}

// NewFilesEditor builds the FilesEditor page layout.
func NewFilesEditor() *FilesEditor {
	fe := &FilesEditor{BaseWidget: core.NewBaseWidget("files-editor")}
	fe.Build()
	fe.wireDocument()
	return fe
}

// UseFS overrides the storage backend and explorer root before Wire. Tests
// inject a local or in-memory files.FS; production lets Wire default to
// the B2-backed omni Files store.
func (fe *FilesEditor) UseFS(fs files.FS, root string) {
	fe.fs = fs
	fe.fsRoot = root
}

// SetFonts wires the font environment into the toolbar picker once the
// async catalog load completes. Safe to call any time; without an env the
// picker stays an unwired box. Flavor gating (picker only for
// SupportsFonts flavors) is still open — see the toolbar wiring notes.
func (fe *FilesEditor) SetFonts(env *fontstore.Env) {
	fe.fonts = env
	if env == nil || fe.fontsWired {
		return
	}
	w, ok := core.FindByID(fe, "files-editor-editorstate-font-picker").(*inputs.FontPicker)
	if !ok || w == nil {
		return
	}
	picker := w
	picker.SetQuerySource(fontstore.NewSource(env.Catalog))
	picker.FaceFor = func(family string, emPx float64) canvas.Face {
		return env.Registry.Face(canvas.FaceSpec{Family: family, SizePx: emPx, Weight: 400})
	}
	picker.SubscribeSelect(func(ev inputs.FontSelectEvent) {
		fe.fetchFont(ev.Family, ev.Ready)
	})
	picker.SubscribeChanged(func(family string) {
		if fe.ed != nil {
			fe.ed.SetFontFamily(family)
			fe.ed.AcceptFocus()
		}
	})
	fe.fontsWired = true
}

// fetchFont resolves family through the registry/cache/catalog chain and
// calls ready when upright text can render; the italic cut follows in the
// background. Mirrors the Files page picker behaviour.
func (fe *FilesEditor) fetchFont(family string, ready func()) {
	env := fe.fonts
	if env == nil {
		return
	}
	if env.Registry.Has(family) {
		if !env.Registry.HasItalic(family) && env.Catalog != nil && env.Cache != nil {
			go func() {
				if ib, err := env.Catalog.DownloadItalic(context.Background(), family, env.Cache); err == nil {
					_ = env.Registry.RegisterItalic(family, ib)
				}
			}()
		}
		ready()
		return
	}
	if env.Catalog == nil || env.Cache == nil {
		return
	}
	go func() {
		b, err := env.Catalog.Download(context.Background(), family, env.Cache)
		if err != nil {
			return
		}
		if err := env.Registry.Register(family, b); err != nil {
			return
		}
		ready()
		if !env.Registry.HasItalic(family) {
			if ib, err := env.Catalog.DownloadItalic(context.Background(), family, env.Cache); err == nil {
				_ = env.Registry.RegisterItalic(family, ib)
			}
		}
	}()
}

// Wire binds the explorer to the file backend: activating a file reads it
// through the FS and swaps it into the paper card, with the comments rail
// rebound alongside it. Markdown tabs get a live Discussion; other
// text opens as plain text. .docx stays out: it is binary and a plain
// text round-trip would corrupt it — the Files page owns that flavor.
func (fe *FilesEditor) Wire(setStatus func(string)) {
	fe.setStatus = setStatus
	feW := core.FindByID(fe, "files-editor-files-file-explorer")
	if feW == nil {
		return
	}
	explorer, ok := feW.(*files.FileExplorer)
	if !ok {
		return
	}
	if fe.fs == nil {
		client := gql.ClientFromAppSettings()
		fe.fs = omnifs.NewFilesFS(client)
		fe.fsRoot = "/"
	}
	explorer.SetFS(fe.fs)
	explorer.Filter = func(e files.FileEntry) bool { return !isBinaryFile(e.Name) }
	explorer.NewFileBase = "untitled"
	label := path.Base(fe.fsRoot)
	if fe.fsRoot == "/" || label == "" {
		label = fe.fsRoot
	}
	explorer.SetRoots([]files.Root{{Path: fe.fsRoot, Label: label}})
	explorer.SubscribeError(func(err error) {
		fe.status("Explorer: " + err.Error())
	})
	explorer.SubscribeOpenFile(func(e files.FileEntry) {
		if e.IsDir {
			return
		}
		fe.openPath(e.Path)
	})
}

// openPath reads path through the FS and swaps it into the paper card. A
// dirty open document blocks the switch: the editor's own save clears
// the flag, and only then does the new file land. Never discards edits.
func (fe *FilesEditor) openPath(path string) {
	if fe.ed != nil && fe.ed.IsDirty() {
		fe.status(fe.currentPath + " has unsaved changes — save before opening another file")
		return
	}
	if strings.EqualFold(filepath.Ext(path), ".docx") {
		fe.status("DOCX opens in the Files page — this page would corrupt it as plain text")
		return
	}
	fe.fs.ReadFile(path, "", func(data []byte, rerr error) {
		if rerr != nil {
			fe.status("Open failed: " + rerr.Error())
			return
		}
		ed := fe.loadDocument(path, string(data))
		if ed == nil {
			return
		}
		fe.currentPath = path
		fe.ed = ed
		if title, ok := core.FindByID(fe, "files-editor-document-label").(*inputs.Label); ok && title != nil {
			title.SetText(filepath.Base(path))
		}
		fe.bindComments(ed, strings.EqualFold(filepath.Ext(path), ".md"))
		fe.status("Opened " + path)
		fe.Repaint()
	})
}

// wireDocument hooks the declared editor (files-editor-document-editor) up
// once: save, image paste, stretch, and a single dirty-changed subscription
// that names the open document. Loading a new file reuses it through
// loadDocument, so these subscriptions never stack.
func (fe *FilesEditor) wireDocument() {
	w, ok := core.FindByID(fe, "files-editor-document-editor").(*editors.Editor)
	if !ok || w == nil {
		return
	}
	fe.doc = w
	fe.doc.OnSave = fe.persist
	wireImagePaste(fe.doc)
	fe.doc.SetStretch(1, 1)
	fe.doc.SubscribeDirtyChanged(func(dirty bool) {
		if dirty && fe.currentPath != "" {
			fe.status(fe.currentPath + " — unsaved changes")
		}
	})
}

// loadDocument loads path's source into the declared editor, picking the
// flavor by extension: Markdown for prose, plain text otherwise. Nil when
// the declared editor is missing (a tree mid-redesign wires what exists).
func (fe *FilesEditor) loadDocument(path, src string) *editors.Editor {
	if fe.doc == nil {
		return nil
	}
	if strings.EqualFold(filepath.Ext(path), ".md") {
		fe.doc.SetFlavor(editors.MarkdownFlavor{})
	} else {
		fe.doc.SetFlavor(editors.PlainTextFlavor{})
	}
	fe.doc.Path = path
	fe.doc.Reload(src)
	return fe.doc
}

// bindComments shows the rail's declared widgets for the open document: the
// note for plain text, the live Discussion for Markdown. The scaffold's
// placeholder cards are hidden once. The Discussion binds once — a second
// EditorSource.Bind would stack submit handlers — and each prose document
// mints a fresh comment store that SetStore points the bound source at.
func (fe *FilesEditor) bindComments(ed *editors.Editor, prose bool) {
	for _, id := range []string{"files-editor-card-2", "files-editor-suggestions-card", "files-editor-vertical-group-5"} {
		if w := core.FindByID(fe, id); w != nil {
			w.Base().SetVisible(false)
		}
	}
	note, _ := core.FindByID(fe, "files-editor-comments-note").(*inputs.Label)
	if note != nil {
		note.SetVisible(!prose)
	}
	d, _ := core.FindByID(fe, "files-editor-comments").(*inputs.Discussion)
	if d != nil {
		d.SetVisible(prose)
	}
	if !prose {
		return
	}
	// conformance:ignore go-built-cells — comment store wired in Go to back the discussion rail, not a designer-visible cell; no row field to bind a CellTemplate to
	ed.Comments = editors.NewCommentStore()
	if d == nil {
		return
	}
	if fe.comments == nil {
		fe.comments = discussion.NewEditorSource(ed.Comments, ed)
		fe.comments.SetAuthor(commentAuthor())
		fe.comments.Bind(d)
	} else {
		fe.comments.SetStore(ed.Comments)
	}
}

// persist is the editor.OnSave callback: write src under path, then clear
// the dirty flag on success so the status line tells the truth.
func (fe *FilesEditor) persist(path, src string) {
	if fe.fs == nil {
		return
	}
	fe.fs.WriteFile(path, []byte(src), func(err error) {
		if err != nil {
			fe.status("Save failed: " + err.Error())
			return
		}
		if fe.ed != nil && fe.ed.Path == path {
			fe.ed.MarkSaved()
		}
		fe.status("Saved " + path)
	})
}

// status reports through setStatus when one is installed.
func (fe *FilesEditor) status(msg string) {
	if fe.setStatus != nil {
		fe.setStatus(msg)
	}
}
