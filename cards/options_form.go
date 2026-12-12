package cards

import (
	"strconv"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// OptionsForm is the reusable option editor the inspector's header gear opens in
// a popover. It is a thin driver over a glimmer [inputs.Tree] in its List
// variant — a flat, single-column, header-less list — reusing the Tree's own
// affordances rather than reimplementing them: inline rename (Editable), a
// per-row delete ✕ (Deletable), drag-to-reorder (RowReorder), and a "+ Add row"
// footer (Designer.OnAdd). Each affordance maps back onto an [OptionCollection]
// call, so the form never knows which widget it edits.
//
// Structural edits (add / remove / reorder) rebuild the rows and call reflow so
// the host popover re-sizes; a rename commits in place. Every edit calls commit,
// which the host wires to the inspector's fireChange so the canvas re-renders and
// the whole session collapses to one undo step.
//
// **invariant:** rowIndex maps every live row node to its current option index;
// it is rebuilt (with the tree's nodes) on construction and after each
// structural edit, so a moved / renamed / deleted node always resolves to the
// right option.

// OptionCollection is the widget-agnostic contract this editor drives. An
// adapter maps these calls onto one node's persisted option list
// (node.Props), keeping every index-aligned parallel array in lockstep.
// The editor never touches a widget or a Props key directly — it goes
// through this interface, so a new collection widget joins by registering
// an adapter, not by teaching the editor its field names.
//
// The mutating calls edit node.Props in place; the caller commits once
// (via the inspector's onChange) after an edit so a whole editing session
// collapses to a single undo step.
type OptionCollection interface {
	Count() int
	Label(i int) string
	SetLabel(i int, label string)
	Add(label string) int
	Remove(i int)
	Move(from, to int)
}

type OptionsForm struct {
	*core.BaseWidget

	coll   OptionCollection
	commit func() // persist + re-render after each edit; may be nil
	reflow func() // re-size the host popover after a structural edit; may be nil

	tree     *inputs.Tree
	rowIndex map[*inputs.TreeNode]int
	footer   core.Widget // optional control below the list (e.g. "Share this list…")
}

// Collection reports the bound option collection — the adapter the form
// reads and mutates (a shared dataset or the widget's own props).
func (f *OptionsForm) Collection() OptionCollection { return f.coll }

// NewOptionsForm builds the editor over coll. commit runs after each edit;
// reflow runs after add/remove/reorder. Either may be nil (e.g. in tests).
func NewOptionsForm(coll OptionCollection, commit, reflow func()) *OptionsForm {
	return newOptionsForm(coll, commit, reflow)
}

// NewEmptyOptionsForm builds the editor bound to no collection — the declared
// skeleton with empty rows. Hosts that declare the form once in their Build()
// and rebind it per collection use this, then mount one with SetCollection.
// A nil collection shows no rows: Rebuild, Add, and the tree's edit
// subscriptions are no-ops until a collection is bound.
func NewEmptyOptionsForm() *OptionsForm {
	return newOptionsForm(nil, nil, nil)
}

// SetCollection binds coll (replacing any previous collection) and rebuilds
// the rows; commit runs after each edit, reflow after a structural one
// (add/remove/reorder). Either may be nil. A nil coll empties the form back
// to the declared skeleton — the same rows as NewEmptyOptionsForm.
func (f *OptionsForm) SetCollection(coll OptionCollection, commit, reflow func()) {
	f.coll = coll
	f.commit = commit
	f.reflow = reflow
	f.Rebuild()
}

func newOptionsForm(coll OptionCollection, commit, reflow func()) *OptionsForm {
	// glimmerize: composition removed; control flow preserved — review (e.g. hide, don't skip, when a feature is unavailable).
	f := &OptionsForm{
		BaseWidget: core.NewBaseWidget("options-form"),
		coll:       coll,
		commit:     commit,
		reflow:     reflow,
		rowIndex:   map[*inputs.TreeNode]int{},
	}
	f.Build()
	f.tree = core.FindByID(f, "options-tree").(*inputs.Tree)
	// The List variant seeds one declared column, so the row label edits only
	// when that column has an Editor (Tree.Editable covers no-column trees).
	f.tree.Editable = true
	if cols := f.tree.Columns(); len(cols) > 0 {
		cols[0].Editor = inputs.CellEditor{Kind: inputs.EditText}
		f.tree.SetColumns(cols)
	}
	f.tree.Deletable = true
	f.tree.RowReorder = inputs.RowReorderFlat
	// The whole point of this list is drag-to-arrange: a press anywhere on
	// a row's body arms the drag, not only the narrow leading handle
	// gutter (which is hover-revealed and easy to miss inside a popover).
	// A plain click still selects — the dnd layer only starts the drag
	// past the movement threshold — and presses on interactive cell
	// affordances (rename editor, delete) still operate those controls.
	// Same combination the configure-data columns list uses.
	f.tree.RowDragAlways = true
	f.tree.SubscribeDesignerCellEdited(func(ev inputs.DesignerCellEditedEvent) {
		if f.coll == nil {
			return
		}
		if i, ok := f.rowIndex[ev.Node]; ok {
			f.coll.SetLabel(i, ev.Text)
			f.fire()
		}
	})
	f.tree.SubscribeRowsChanged(func(ev inputs.RowsChanged) {
		if f.coll == nil {
			return
		}
		if ev.Kind != inputs.RowsDeleted {
			return
		}
		if i, ok := f.rowIndex[ev.Node]; ok {
			f.coll.Remove(i)
			f.fire()
			f.Rebuild()
			f.reflowNow()
		}
	})
	f.tree.SubscribeDesignerRowMoved(func(ev inputs.DesignerRowMovedEvent) {
		if f.coll == nil {
			return
		}
		if from, ok := f.rowIndex[ev.Node]; ok {
			f.coll.Move(from, ev.Index)
			f.fire()
			f.Rebuild()
			f.reflowNow()
		}
	})
	f.tree.SubscribeAddRow(func() { f.Add() })
	f.Rebuild()
	return f
}

// Add appends one row through the same flow a designer-add publish
// runs: the default label ("Option N", or the collection's own via
// defaultLabeler), then commit, rebuild, and reflow. Hosts call it to
// drive adds without reaching into the tree.
func (f *OptionsForm) Add() {
	if f.coll == nil {
		return
	}
	n := f.coll.Count() + 1
	label := "Option " + strconv.Itoa(n)
	if dl, ok := f.coll.(defaultLabeler); ok {
		label = dl.DefaultLabel(n)
	}
	f.coll.Add(label)
	f.fire()
	f.Rebuild()
	f.reflowNow()
}

// SetFooter installs a single control below the option list — the inspector uses
// it for the "Share this list…" promotion affordance (or a "Shared list · name"
// caption once shared). nil removes any existing footer. Kept out of the generic
// editor logic so OptionsForm stays widget-agnostic.
//
// The footer lives in the "options-footer-host" container Build declares: the
// host pins the caller's widget through SetTrailing (manual-mode last child)
// and hides while empty, so this owns no child-list mutation.
func (f *OptionsForm) SetFooter(w core.Widget) {
	host, ok := core.FindByID(f, "options-footer-host").(*inputs.Container)
	if !ok || host == nil {
		return
	}
	f.footer = w
	if w == nil {
		host.SetTrailing(nil)
		host.SetVisible(false)
		return
	}
	host.SetTrailing(w)
	host.SetVisible(true)
}

func (f *OptionsForm) fire() {
	if f.commit != nil {
		f.commit()
	}
}

func (f *OptionsForm) reflowNow() {
	if f.reflow != nil {
		f.reflow()
	}
}

// Rebuild repopulates the list with one node per option and refreshes the
// node→index map so every affordance resolves to the current option. Called on
// construction and after every structural edit. A form bound to no collection
// (NewEmptyOptionsForm, or SetCollection(nil)) rebuilds to empty rows.
func (f *OptionsForm) Rebuild() {
	f.rowIndex = map[*inputs.TreeNode]int{}
	var kids []*inputs.TreeNode
	if f.coll != nil {
		kids = make([]*inputs.TreeNode, 0, f.coll.Count())
		for i := 0; i < f.coll.Count(); i++ {
			node := &inputs.TreeNode{Label: f.coll.Label(i)}
			f.rowIndex[node] = i
			kids = append(kids, node)
		}
	}
	f.tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: kids})
}

// defaultLabeler is implemented by collections whose new rows want a
// type-specific default label ("Tab N") rather than the form's generic
// "Option N" — so a gear-added tab reads the same as a canvas-added one.
// The method is exported because the interface lives in cards while
// implementers live in widgets: unexported method names are
// package-scoped, so a lowercase method would never match across the
// boundary.
type defaultLabeler interface{ DefaultLabel(n int) string }

// Rows returns the current option-row count — for tests and host introspection.
func (f *OptionsForm) Rows() int { return len(f.rowIndex) }
