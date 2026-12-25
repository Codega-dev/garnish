package docpage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// ProseTabPane is the pane card the page mounts for a prose tab
// (markdown, .docx): a formatting toolbar above a recessed canvas that
// carries the document as a paper sheet, with a fixed-width comment
// margin beside it. A front-matter panel sits above the sheet, hidden and
// unbound until a host asks for it. The static shape (toolbar, canvas, panel,
// editor, comments)
// is declared in prose_tab_pane.glimmer.go Build(); every child id
// derives from the card's id (<id>-toolbar, <id>-row, <id>-canvas,
// <id>-meta, <id>-doc, <id>-comments). The host configures the editor (SetFlavor,
// plus Reload where it was built from source), binds the toolbar with
// SetEditor, and wires the comment source over the editor's store.
type ProseTabPane struct {
	*core.BaseWidget
}

// NewProseTabPane builds a prose tab pane: an unbound toolbar above a
// canvas sheet plus a comment margin. The caller configures the editor,
// binds the toolbar and the comment source.
func NewProseTabPane(id string) *ProseTabPane {
	p := &ProseTabPane{BaseWidget: core.NewBaseWidget(id)}
	p.Build()
	return p
}

// Toolbar resolves the pane's toolbar by id.
func (p *ProseTabPane) Toolbar() *editors.EditorToolbar {
	return core.FindByID(p, p.ID()+"-toolbar").(*editors.EditorToolbar)
}

// Editor resolves the pane's editor by id.
func (p *ProseTabPane) Editor() *editors.Editor {
	return core.FindByID(p, p.ID()+"-doc").(*editors.Editor)
}

// Comments resolves the pane's comment margin by id.
func (p *ProseTabPane) Comments() *inputs.Discussion {
	return core.FindByID(p, p.ID()+"-comments").(*inputs.Discussion)
}

// Meta resolves the pane's front-matter panel by id.
func (p *ProseTabPane) Meta() *editors.MetaPanel {
	return core.FindByID(p, p.ID()+"-meta").(*editors.MetaPanel)
}
