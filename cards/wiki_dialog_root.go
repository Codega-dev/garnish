package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// WikiDialogRoot is a wiki dialog's side-by-side content: the list tree
// beside its viewer. The drafts and history dialogs share this static
// structure — both are programmatic dialogs with no .glimmer.go of their
// own — so it is declared once here, in wiki_dialog_root.glimmer.go's
// Build, instead of at each build site (the hand-compose gate).
//
// The card owns both slots: Tree is the dialog's list (headers suppressed,
// root hidden) and View the plugin-served detail host. Hosts configure
// behaviour (selection subscription, served doc, row pushes) through the
// resolved Tree/View; the structure never varies, only the rows do.
//
// **invariant:** Tree and View resolve from Build by id: same ids, same
// order (list beside viewer). A lookup that misses (a designer-renamed
// control) leaves the field nil instead of panicking — hosts are
// nil-tolerated.
type WikiDialogRoot struct {
	*core.BaseWidget

	// Tree is the dialog's list; View the plugin-served detail beside it.
	Tree *inputs.Tree
	View *GlimmerView
}

// NewWikiDialogRoot constructs the shared side-by-side dialog content:
// the list tree beside its viewer, ids derived from id. Nullary in the
// designer sense (id only) so the structure stays declared in Build.
func NewWikiDialogRoot(id string) *WikiDialogRoot {
	w := &WikiDialogRoot{BaseWidget: core.NewBaseWidget(id)}
	w.SetSelf(w)
	w.Build()
	w.Tree, _ = core.FindByID(w, id+"-tree").(*inputs.Tree)
	w.View, _ = core.FindByID(w, id+"-view").(*GlimmerView)
	return w
}
