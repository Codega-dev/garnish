package docpage

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// SetEditable turns editing on or off for the whole page, at any time. It
// starts on. Off makes every editor read-only, hides the toolbars, the comment
// composer with its Reply and Resolve links, and the explorer's new, rename,
// delete and move commands, and writes nothing: a tab with unsaved edits keeps
// them, and they can be saved once editing is on again. Reading, comments and
// changes from co-editors keep arriving.
func (p *Page) SetEditable(on bool) {
	if p.readOnly == !on {
		return
	}
	p.readOnly = !on
	for path := range p.editorByPath {
		p.applyEditable(path)
	}
	p.applyExplorerEditable()
	p.Repaint()
}

// Editable reports whether the page allows editing; SetEditable changes it.
func (p *Page) Editable() bool { return !p.readOnly }

// applyEditable brings the tab open on path in line with the page's switch.
func (p *Page) applyEditable(path string) {
	on := !p.readOnly
	ed := p.editorByPath[path]
	if ed == nil {
		return
	}
	ed.SetEditable(on)
	if p.editorsTabs == nil {
		return
	}
	view := p.editorsTabs.Stack().PageAt(p.openEditors[path])
	if v, ok := view.(interface {
		Toolbar() *editors.EditorToolbar
	}); ok {
		v.Toolbar().SetVisible(on)
	}
	if v, ok := view.(interface{ Comments() *inputs.Discussion }); ok {
		on := p.canComment()
		d := v.Comments()
		if c := core.FindByID(d, d.ID()+".comment-composer"); c != nil {
			c.Base().SetVisible(on)
		}
		if src := p.commentSrcs[d.ID()]; src != nil {
			src.SetReadOnly(!on)
			src.Reload() // rows rebuilt with their links showing
		}
	}
}

// canComment reports whether a comment written now would be signed by a known
// person on a page that may be edited.
func (p *Page) canComment() bool {
	return !p.readOnly && (p.Options.Author == nil || p.Options.Author() != "")
}

// AuthorChanged signs the open documents' next comments as Options.Author now
// answers. A host calls it when the person signs in, out or changes.
func (p *Page) AuthorChanged() {
	for path := range p.editorByPath {
		if src := p.commentSrcs["editor-"+path+"-comments"]; src != nil {
			src.SetAuthor(p.commentAuthor())
		}
		p.applyEditable(path)
	}
}

// guardUndo keeps a read-only editor from changing its text: glimmer runs the
// undo and redo keys whether or not the editor is editable.
func (p *Page) guardUndo(ed *editors.Editor) {
	prev := ed.OnKeyDown
	ed.OnKeyDown = func(ev *core.KeyEvent) {
		if p.readOnly && ev.Modifiers.Primary() && (ev.Key == core.KeyZ || ev.Key == core.KeyY) {
			ev.Handled = true
			return
		}
		if prev != nil {
			prev(ev)
		}
	}
}

// hideCommentActions hides the Reply and Resolve links of the comment rows
// while editing is off. The discussion widget rebuilds its rows whenever they
// change and has no read-only mode, so this runs every frame.
func (p *Page) hideCommentActions() {
	if p.canComment() || p.editorsTabs == nil {
		return
	}
	i := p.editorsTabs.Active()
	if i < 0 || i >= p.editorsTabs.Stack().Count() {
		return
	}
	if v, ok := p.editorsTabs.Stack().PageAt(i).(interface{ Comments() *inputs.Discussion }); ok {
		hideRowActions(v.Comments())
	}
}

func hideRowActions(w core.Widget) {
	for _, c := range w.Children() {
		if strings.HasSuffix(c.ID(), ".row-actions") {
			c.Base().SetVisible(false)
			continue
		}
		hideRowActions(c)
	}
}

// explorerEdits are the explorer's editing hooks, put aside while editing is
// off: the explorer hides a command whose hook is nil.
type explorerEdits struct {
	newFile, newFolder func(parentDir, name string) error
	rename             func(e files.FileEntry, newName string) error
	remove             func(es []files.FileEntry) error
	move               func(srcs []files.FileEntry, destDir string) error
}

// Explorer is the page's file explorer, for a host that follows its rows.
func (p *Page) Explorer() *files.FileExplorer { return p.explorer() }

func (p *Page) explorer() *files.FileExplorer {
	fe, _ := core.FindByID(p, "files-page-explorer").(*files.FileExplorer)
	return fe
}

// applyExplorerEditable brings the explorer in line with the page's switch.
func (p *Page) applyExplorerEditable() {
	fe := p.explorer()
	if fe == nil {
		return
	}
	switch {
	case p.readOnly && p.edits == nil:
		p.edits = &explorerEdits{fe.OnNewFile, fe.OnNewFolder, fe.OnRename, fe.OnDelete, fe.OnMove}
		fe.OnNewFile, fe.OnNewFolder, fe.OnRename, fe.OnDelete, fe.OnMove = nil, nil, nil, nil, nil
		// A name or delete prompt left open would run a hook that is gone.
		for _, c := range fe.Base().Children() {
			if d, ok := c.(*dialogs.Dialog); ok && d.IsOpen() {
				d.Close()
			}
		}
	case !p.readOnly && p.edits != nil:
		e := p.edits
		p.edits = nil
		fe.OnNewFile, fe.OnNewFolder, fe.OnRename, fe.OnDelete, fe.OnMove = e.newFile, e.newFolder, e.rename, e.remove, e.move
	}
	fe.Repaint()
}

// bindExplorer points the explorer at the page's backend, which sets its
// editing hooks afresh.
func (p *Page) bindExplorer(fe *files.FileExplorer) {
	fe.SetFS(p.fs)
	if p.Options.ConfigureExplorer != nil {
		p.Options.ConfigureExplorer(fe)
	}
	p.edits = nil
	p.applyExplorerEditable()
}
