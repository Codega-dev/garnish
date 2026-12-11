package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
)

// EditorTabPane is the pane card the Files page mounts for a code or
// rich-text tab: a formatting toolbar above the document editor. The
// static shape (toolbar, editor) is declared in
// editor_tab_pane.glimmer.go Build(); every child id derives from the
// card's id (<id>-toolbar, <id>-doc). The host configures the editor
// (SetFlavor, plus Reload where it was built from source) and binds the
// toolbar with SetEditor once the editor is ready.
type EditorTabPane struct {
	*core.BaseWidget
}

// NewEditorTabPane builds an editor tab pane: an unbound toolbar above an
// empty editor. The caller configures the editor and binds the toolbar.
func NewEditorTabPane(id string) *EditorTabPane {
	p := &EditorTabPane{BaseWidget: core.NewBaseWidget(id)}
	p.Build()
	return p
}

// Toolbar resolves the pane's toolbar by id.
func (p *EditorTabPane) Toolbar() *editors.EditorToolbar {
	return core.FindByID(p, p.ID()+"-toolbar").(*editors.EditorToolbar)
}

// Editor resolves the pane's editor by id.
func (p *EditorTabPane) Editor() *editors.Editor {
	return core.FindByID(p, p.ID()+"-doc").(*editors.Editor)
}
