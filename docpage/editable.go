package docpage

import (
	"strings"

	"example.com/garnish/app/discussion"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// SetEditable turns editing on or off for the whole page, at any time. It
// starts on. Off makes every editor read-only, hides the toolbars, the comment
// composer with its Reply and Resolve links (but see SetCommenting), and the
// explorer's new, rename,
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

// SetCommenting lets the person comment while editing is off: open threads and
// replies, and close or remove their own. It is for documents whose comments the
// backend stores, and does nothing while editing is on.
func (p *Page) SetCommenting(on bool) {
	if p.commenting == on {
		return
	}
	p.commenting = on
	for path := range p.editorByPath {
		p.applyEditable(path)
	}
	p.Repaint()
}

// role is what the person may do with comments and suggestions. Nobody writes
// one while it is not known who they are.
func (p *Page) role() discussion.Role {
	switch {
	case p.Options.Author != nil && p.Options.Author() == "":
		return discussion.RoleRead
	case !p.readOnly:
		return discussion.RoleEdit
	case p.commenting:
		return discussion.RoleComment
	}
	return discussion.RoleRead
}

// applyEditable brings the tab open on path in line with what the person may do.
func (p *Page) applyEditable(path string) {
	on := !p.readOnly
	ed := p.editorByPath[path]
	if ed == nil {
		return
	}
	if v := p.paneOf(path); v != nil && !on {
		v.ShowSource(false) // the button for it goes, and what is typed there is kept
	}
	ed.SetEditable(on)
	if !on {
		ed.SetSuggesting(false)
	}
	p.tableAccess(ed)
	if p.editorsTabs == nil {
		return
	}
	view := p.editorsTabs.Stack().PageAt(p.openEditors[path])
	if v, ok := view.(interface {
		Toolbar() *editors.EditorToolbar
	}); ok {
		v.Toolbar().SetVisible(on)
	}
	if v, ok := view.(*SlidesTabPane); ok {
		v.setEditing(on)
	}
	if v, ok := view.(*ProseTabPane); ok {
		for _, part := range []string{"-bar", "-bar-rule"} {
			core.FindByID(v, v.ID()+part).Base().SetVisible(on)
		}
		d := v.Comments()
		if c := core.FindByID(d, d.ID()+".comment-composer"); c != nil {
			c.Base().SetVisible(p.role() >= discussion.RoleComment)
		}
		if src := p.commentSrcs[d.ID()]; src != nil {
			src.SetRole(p.role())
		}
		v.offerSuggesting(on && p.reviews[path] != nil)
	}
	p.syncMargin()
}

// AuthorChanged signs the open documents' next comments as Options.Author now
// answers. A host calls it when the person signs in, out or changes.
func (p *Page) AuthorChanged() {
	for path := range p.editorByPath {
		if src := p.commentSrcs["editor-"+path+"-comments"]; src != nil {
			src.SetAuthor(p.commentAuthor())
		}
		p.signEdits(p.editorByPath[path])
		p.applyEditable(path)
	}
}

// signEdits has the edits and suggestions made in ed carry the signed-in
// person's id, on a host that says who that is.
func (p *Page) signEdits(ed *editors.Editor) {
	if p.Options.Author != nil && p.Options.Author() != "" {
		ed.Author = p.Options.Author()
	}
}

// StartComment shows the comments of the tab in front and puts the cursor where one is
// written; it will be about what is selected in the document. It reports false where
// the person may not comment.
func (p *Page) StartComment() bool {
	v := p.paneInFront()
	if v == nil || p.role() < discussion.RoleComment || p.commentSrcs[v.Comments().ID()] == nil || v.ShowsSource() {
		return false
	}
	v.open = true
	p.Show(PartComments)
	p.syncMargin()
	field := core.FindByID(v, v.Comments().ID()+".composer-text")
	if field == nil {
		return false
	}
	dispatch.SetFocus(field)
	p.Repaint()
	return true
}

// commentByKey has the editor begin a comment on the selected words with Ctrl+Alt+M (⌘⌥M), read-only or not.
func (p *Page) commentByKey(ed *editors.Editor) {
	prev := ed.OnKeyDown
	ed.OnKeyDown = func(ev *core.KeyEvent) {
		if ev.Key == core.KeyM && ev.Modifiers.Primary() && ev.Modifiers&core.ModAlt != 0 && p.StartComment() {
			ev.Handled = true
			return
		}
		if prev != nil {
			prev(ev)
		}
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

// syncMargin shows the comments of the tab in front where they are wanted: beside
// the document from the first comment on, or once the person has asked for them, and
// on a narrow page in its place. It also keeps the tab's tables in line with the
// page's switch. It runs every frame: comments and tables arrive with text from
// elsewhere.
func (p *Page) syncMargin() {
	p.narrow.comments = false
	v := p.paneInFront()
	if p.readOnly {
		p.tableAccess(p.editorByPath[p.ActivePath()])
	}
	if v == nil {
		return
	}
	d := v.Comments()
	src := p.commentSrcs[d.ID()]
	if src == nil {
		return
	}
	n := src.Count()
	v.countComments(n)
	p.narrow.comments = p.role() >= discussion.RoleComment || n > 0
	core.FindByID(v, v.ID()+"-show-comments").Base().SetVisible(p.narrow.comments && !p.narrow.on)
	if show := p.narrow.comments && p.CommentsShown(); show != d.OwnVisible() {
		d.SetVisible(show)
	}
}

// paneInFront is the prose pane of the tab in front, nil for any other tab.
func (p *Page) paneInFront() *ProseTabPane {
	if p.editorsTabs == nil {
		return nil
	}
	i := p.editorsTabs.Active()
	if i < 0 || i >= p.editorsTabs.Stack().Count() {
		return nil
	}
	v, _ := p.editorsTabs.Stack().PageAt(i).(*ProseTabPane)
	return v
}

// CommentsShown reports whether the document in front has its comments on the page.
func (p *Page) CommentsShown() bool {
	if p.narrow.on {
		return p.narrow.part == PartComments
	}
	v := p.paneInFront()
	return v != nil && v.open
}

// ToggleComments shows the comments of the document in front or puts them away. A
// host whose readers may comment offers it in a bar of its own: the toolbar, which
// has the button, is only there while the page is editable.
func (p *Page) ToggleComments() {
	switch v := p.paneInFront(); {
	case p.narrow.on && p.narrow.part == PartComments:
		p.Show(PartDocument)
	case p.narrow.on:
		p.Show(PartComments)
	case v != nil:
		v.toggleComments()
		p.syncMargin()
		p.Repaint()
	}
}

// tableAccess brings the tables of a document in line with the page's switch.
// A table in the text is a widget of its own that does not ask the editor
// whether it may be edited; read access takes its cell editing and its add
// buttons away. Text that arrives later brings tables of its own, so this runs
// every frame while editing is off.
func (p *Page) tableAccess(ed *editors.Editor) {
	if ed == nil || ed.Doc == nil {
		return
	}
	want := core.AccessWrite
	if p.readOnly {
		want = core.AccessRead
	}
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		e, ok := l.(*editors.EmbedNode)
		if !ok || e.Kind() != "table" {
			continue
		}
		ie, ok := e.Renderer.(editors.InteractiveEmbed)
		if !ok {
			continue
		}
		table, ok := ie.Widget().(*inputs.Tree)
		if !ok {
			continue
		}
		// The button that adds a column follows neither the table's access nor,
		// when it is drawn, its own visibility: it goes without its glyph.
		for _, c := range table.AllChildren() {
			if b, ok := c.(*inputs.Button); ok && strings.HasSuffix(b.ID(), "-add-col") && b.OwnVisible() == p.readOnly {
				b.SetVisible(!p.readOnly)
				glyph := theme.IconAdd
				if p.readOnly {
					glyph = ""
				}
				b.SetStartIcon(glyph)
			}
		}
		if table.Access() != want {
			table.SetAccess(want)
			if b := table.Bounds(); b.W > 0 {
				table.Layout(b) // the editor keeps its placing until its text changes
			}
		}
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

// promptNewFile and promptNewFolder answer the explorer header's two buttons.
func (p *Page) promptNewFile()   { p.explorer().PromptNewFile() }
func (p *Page) promptNewFolder() { p.explorer().PromptNewFolder() }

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
	for id, hook := range map[string]func(string, string) error{"files-explorer-new-file": fe.OnNewFile, "files-explorer-new-folder": fe.OnNewFolder} {
		if b := core.FindByID(p, id); b != nil {
			b.Base().SetVisible(hook != nil)
		}
	}
	if b := core.FindByID(p, "files-explorer-new-slides"); b != nil {
		b.Base().SetVisible(p.Options.OnNewSlides != nil && !p.readOnly)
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
