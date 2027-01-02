package widgets

import (
	"fmt"
	"strconv"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// installDesignerHooks wires up authoring affordances on any glimmer
// widget that exposes a `Designer` field. Called once per CanvasNode at
// creation time (both palette drops and document load), so a TabView on
// canvas always renders its "+" button and right-click menu, while the
// same widget in a published page (without these hooks installed) stays
// chrome-free.
//
// Each widget type is handled with a type switch — no reflection — so a
// new widget type that gains a Designer field needs an explicit case
// here, on purpose: the canvas-side handlers are small but the doc
// mutation depends on widget specifics (tabs use Props["tabLabels"];
// lists will use Props["items"]) and conflating them would only hide
// bugs.
// nodeHiddenByOpenProp reports whether nodeID is a widget the user has
// closed via its Open visibility field (NotificationList / Drawer / Snackbar
// all gate runtime visibility on an exported Open bool). A closed
// widget collapses to zero size and stops painting — correct at runtime,
// but on the design surface it would become unselectable.
func (c *Canvas) nodeHiddenByOpenProp(nodeID string) bool {
	node := c.doc.FindByID(nodeID)
	if node == nil {
		return false
	}
	open, ok := node.Props["Open"].(bool)
	return ok && !open
}

// revealHiddenForDesigner force-opens a widget the user has closed so it
// stays visible and selectable on the design surface. Only the LIVE instance
// is touched (via the typed schema setter — no reflection); the doc prop
// ("Open": false) is left untouched, so save, codegen, and the inspector all
// keep honouring the user's choice. Canvas.Draw paints a "hidden" overlay
// derived from that prop. Mirrors the Resizable=false designer override in
// instantiate / materializeNode.
func (c *Canvas) revealHiddenForDesigner(cn *CanvasNode) {
	if !c.nodeHiddenByOpenProp(cn.NodeID) {
		return
	}
	sourcetrip.ApplyProps(cn.Widget, map[string]interface{}{"Open": true})
}

func (c *Canvas) installDesignerHooks(cn *CanvasNode) {
	c.revealHiddenForDesigner(cn)
	c.fillSamples(cn)
	switch w := cn.Widget.(type) {
	case *inputs.TabView:
		nodeID := cn.NodeID
		w.Designer = inputs.DesignerHooks{InDesigner: true}
		w.SubscribeAddTab(func() { c.canvasAddTab(nodeID) })
		w.SubscribeDesignerRowMenu(func(ev inputs.DesignerRowMenuEvent) {
			c.handleTabContextMenu(nodeID, ev.Index, ev.Pos)
		})
		c.installTabSelectionHook(cn, w)
		c.installTabRenameHook(cn, w)
	case *inputs.Stepper:
		// Designer navigation: make every step clickable (SetInDesigner) so a
		// click on a step's number node advances the Stepper to that step, and
		// react to the change by revealing + selecting that step's content so
		// the user can edit the UI at each step. The subscription rides on this
		// (rebuilt) live widget; refreshNodeWidget re-runs installDesignerHooks
		// after a rebuild, so it re-subscribes on the fresh widget.
		nodeID := cn.NodeID
		w.SetInDesigner(true)
		w.SubscribeStepChanged(func(idx int) { c.onStepChanged(nodeID, idx) })
	case *inputs.Tree:
		c.installListHooks(cn.NodeID, w)
	case *inputs.ButtonGroup:
		nodeID := cn.NodeID
		// No inline "+" affordance (OnAdd omitted): adding members is now the
		// inspector header-gear editor's job, the single entry point across
		// collection widgets. Right-click still manages an existing member.
		w.Designer = inputs.DesignerHooks{InDesigner: true}
		w.SubscribeDesignerRowMenu(func(ev inputs.DesignerRowMenuEvent) {
			c.handleButtonContextMenu(nodeID, ev.Index, ev.Pos)
		})
	case *inputs.Label:
		c.installLabelEditHook(cn, w)
	case *editors.Editor:
		c.installEditorEditHook(cn, w)
	case *inputs.RadioButton:
		c.installSelectableEditHook(cn, w.SelectableList)
	case *inputs.Checkbox:
		c.installSelectableEditHook(cn, w.SelectableList)
	case *inputs.Spacer:
		w.InDesigner = true
	default:
		// Plain interactive leaf widgets (TextInput, NumberInput, ComboBox,
		// Slider, Switch, Button, …) handle their own clicks — cursor placement,
		// text selection, toggling, activation — which steals the press from the
		// CanvasNode, so the user can't select the node or start a drag to move
		// it. Make any non-container leaf inert so a click on the design surface
		// selects the node instead. Containers (and the interactive-on-canvas
		// widgets cased above: TabView/Tree/Table/List/ButtonGroup) stay live so
		// their children/rows/"+" affordances remain hit-testable. Inert only
		// affects hit-testing in the designer — the emitted widget is untouched.
		// Recurse: a composite input (NumberInput, ComboBox, Autocomplete) wraps
		// an inner TextInput that would otherwise still capture the cursor, since
		// Inert makes a widget hit-transparent but not its children.
		if !cn.isContainer {
			setSubtreeInert(cn.Widget)
		}
	}

	// Widgets that expose an in-place editor (ColorField, …) become
	// inert so a single click selects the node instead of triggering the editor;
	// double-click activates it. Project widgets already have onDoubleClick set
	// (drill into source), so only wire the editor when it's still unset.
	if da, ok := cn.Widget.(core.DesignActivatable); ok {
		cn.Widget.Base().Inert = true
		if cn.onDoubleClick == nil {
			nodeID := cn.NodeID
			cn.onDoubleClick = func(string) {
				if c.selected != nodeID {
					c.setSelected(nodeID)
				}
				da.DesignActivate()
			}
		}
	}
}

// applyPreviewDesignerHooks is the per-widget designer tweak applied to
// the inline drag preview (a freshly-constructed widget that is NOT a
// CanvasNode and never goes through installDesignerHooks). It only
// touches the visual flags widgets gate on designer-mode rendering —
// Spacer's dashed-border placeholder is the only one today; add cases
// here as the canvas grows more "invisible at runtime" widgets.
func (c *Canvas) applyPreviewDesignerHooks(w core.Widget) {
	if s, ok := w.(*inputs.Spacer); ok {
		s.InDesigner = true
	}
	// The inline preview is a throwaway destination hint, never a real target:
	// make it (and any inner sub-widgets) inert so it can't swallow hover/focus
	// or get hit-tested mid-drag — an interactive preview (a TextInput, or a
	// ComboBox's inner field) would otherwise intercept the cursor over its own
	// bounds and confuse the drag routing.
	setSubtreeInert(w)
}

// setSubtreeInert marks w and every descendant inert (hit-transparent in the
// designer). HitTest skips an inert widget but still descends into its
// children, so a composite leaf (NumberInput/ComboBox wrapping a TextInput)
// needs the whole subtree marked for a click to fall through to the CanvasNode.
//
// The recursion stops at a nested CanvasNode: that is another design-time node
// with its own selection identity, not part of this widget's internals.
// Crossing it made every child of a rebuilt parent hit-transparent, so clicks
// fell through to the parent and selection stuck there. The bug only appeared
// after a rebuild — at first paint a node's children don't exist yet when the
// hooks run, so the recursion had nothing to cross.
func setSubtreeInert(w core.Widget) {
	if w == nil {
		return
	}
	if b := w.Base(); b != nil {
		b.Inert = true
	}
	for _, ch := range w.Children() {
		if _, nested := ch.(*CanvasNode); nested {
			continue
		}
		setSubtreeInert(ch)
	}
}

// previewPaintsOwnBorder reports whether a preview widget already paints
// a distinctive border the user can read as "this is the drop site,"
// so dragGhostWidget.Draw can skip the solid drop-target ring (which
// would otherwise paint over the preview's own border at the edges).
// Spacer's dashed-border placeholder is the only such case today.
func previewPaintsOwnBorder(w core.Widget) bool {
	_, ok := w.(*inputs.Spacer)
	return ok
}

// installLabelEditHook enables in-place editing on a canvas Label.
// Click on an already-selected label enters edit mode (standard WYSIWYG
// pattern: first click selects, second click edits). Double-click always
// enters edit mode regardless of prior selection. Enter / Escape / blur
// exit edit mode. On commit the new text is written back to
// node.Props["Text"] and the canvas relayouts so neighbouring widgets
// re-flow around the new natural width.
//
// While editing, clicks on the label suppress the ancestor-cycling
// selection logic so the edit session isn't inadvertently committed by
// focus loss from a selection change. Clicking outside the label commits
// normally via focus blur.
// beginLabelEdit enters the label's in-place editor AND grabs keyboard focus.
// The focus grab is essential in the designer: installLabelEditHook makes the
// label inert (so the CanvasNode receives clicks for selection/drag), which
// means a click can no longer focus the label the normal way — without an
// explicit SetFocus, BeginEdit shows a caret but typing goes nowhere.
func beginLabelEdit(lbl *inputs.Label) {
	lbl.BeginEdit()
	dispatch.SetFocus(lbl)
}

func (c *Canvas) installLabelEditHook(cn *CanvasNode, lbl *inputs.Label) {
	nodeID := cn.NodeID
	lbl.SetEditable(true)

	// Inert in the designer so the CanvasNode receives the press. An editable
	// (and now selectable-by-default) Label otherwise captures the click for
	// cursor placement / selection, and dragLayer.OnMouseDown then sees the
	// Label — which isn't a drag source — instead of the CanvasNode, so the
	// node can't be selected or dragged to move. Edit is driven through the
	// CanvasNode below (single-click-when-selected + the double-click hook);
	// keyboard input still reaches the focused label once BeginEdit runs.
	setSubtreeInert(lbl)

	// SetEditable wires lbl.OnDoubleClick → BeginEdit, but the inert label
	// never receives the double-click — it lands on the CanvasNode, so route
	// it through cn.onDoubleClick instead.
	if cn.onDoubleClick == nil {
		cn.onDoubleClick = func(string) {
			if c.selected != nodeID {
				c.setSelected(nodeID)
			}
			beginLabelEdit(lbl)
		}
	}

	// Override cn.OnMouseDown to add the single-click-when-selected path and
	// to suppress ancestor cycling during an edit.
	orig := cn.OnMouseDown
	cn.OnMouseDown = func(ev *core.MouseEvent) {
		if ev.Button != core.MouseButtonLeft {
			if orig != nil {
				orig(ev)
			}
			return
		}
		if lbl.IsEditing() {
			// Keep drag-threshold tracking alive but don't change selection.
			if cn.onPress != nil {
				cn.onPress(nodeID, ev.Pos)
			}
			ev.Handled = true
			return
		}
		if c.selected == nodeID && lbl.TextRect().ContainsPoint(ev.Pos) {
			// Already selected + click on text region: enter edit mode.
			if cn.onPress != nil {
				cn.onPress(nodeID, ev.Pos)
			}
			beginLabelEdit(lbl)
			ev.Handled = true
			return
		}
		if orig != nil {
			orig(ev)
		}
	}

	lbl.SubscribeEdited(func(newText string) {
		node := c.doc.FindByID(nodeID)
		if node == nil {
			return
		}
		pre := c.doc.Clone()
		if node.Props == nil {
			node.Props = map[string]interface{}{}
		}
		node.Props["Text"] = newText
		c.relayout()
		c.RecordSnapshot(pre)
		c.FireMutate()
		c.Repaint()
	})
}

// installEditorEditHook enables in-place rich-text authoring on a canvas
// Editor: double-click (or single-click-when-selected) opens a session in
// which the editor goes live — hit-tests reach it first, so double-click
// word-select, drag text-select, and caret placement all work natively,
// and unhandled events still bubble to the node per the dispatcher
// contract. Focus loss commits the document back into
// node.Props["Source"] so it round-trips through sourcetrip.
//
// Outside a session the editor is inert like every other leaf, so clicks
// select and drags move the node. A session disarms the move press (a
// text drag must select text, not move the widget); moving works again
// after commit. Escape commits and blurs.
//
// A view-only editor (Editable=false) stays inert with no session: it
// renders, selects, and copies, but never edits — the showcase half of
// the author-then-freeze flow.
func (c *Canvas) installEditorEditHook(cn *CanvasNode, ed *editors.Editor) {
	nodeID := cn.NodeID
	// Inert at rest so the press selects the node instead of landing a
	// caret; sessions go live explicitly (see begin). Focusable embeds
	// (tables) go inert with it — interacting with one inside a canvas
	// editor is out of scope for v1.
	setEditorSubtreeInert(ed, true)
	if !ed.Editable() {
		return
	}

	// lastPress carries the entry position: onDoubleClick reports only
	// the node ID, so the preceding press records where to place the
	// caret / which word to select (the selectable-list options hook
	// uses the same pattern).
	var lastPress render.Point
	begin := func(word bool) {
		// Resolve the live widget at call time: onDoubleClick is
		// installed once per CanvasNode, but refreshNodeWidget swaps
		// n.Widget underneath it on every rebuild.
		live, ok := c.FindCanvasNode(nodeID).Widget.(*editors.Editor)
		if !ok || !live.Editable() {
			if c.selected != nodeID {
				c.setSelected(nodeID)
			}
			return
		}
		c.beginEditorEdit(nodeID, live)
		if word {
			live.SelectWordAtPoint(lastPress)
		} else {
			live.CaretAtPoint(lastPress)
		}
	}
	if cn.onDoubleClick == nil {
		cn.onDoubleClick = func(string) { begin(true) }
	}

	// Override cn.OnMouseDown to add the single-click-when-selected path
	// and to suppress ancestor cycling during a session.
	orig := cn.OnMouseDown
	cn.OnMouseDown = func(ev *core.MouseEvent) {
		if ev.Button != core.MouseButtonLeft {
			if orig != nil {
				orig(ev)
			}
			return
		}
		lastPress = ev.Pos
		if c.editorEditNode == nodeID {
			// Mid-session presses the editor didn't consume (chrome,
			// padding): swallow without touching selection or the move
			// press, so neither a drag nor an ancestor walk starts.
			ev.Handled = true
			return
		}
		if c.selected == nodeID && ed.Bounds().ContainsPoint(ev.Pos) {
			// Already selected + click on the text: edit in place.
			// No move press: a text drag selects text (the editor owns
			// it from here); moving resumes after commit. Drag the
			// node by its border, or deselect first.
			begin(false)
			ev.Handled = true
			return
		}
		if orig != nil {
			orig(ev)
		}
	}

	// Commit on focus loss. Wraps (never replaces) the editor's own
	// handler, which owns caret-blink state. Commit is idempotent, so a
	// toolbar click — which moves focus to the button before Apply runs
	// — commits harmlessly first.
	prevFocus := ed.OnFocus
	ed.OnFocus = func(ev *core.FocusEvent) {
		if prevFocus != nil {
			prevFocus(ev)
		}
		if !ev.Gained {
			c.commitEditorEdit(nodeID, ed)
		}
	}

	// Escape commits and blurs when the editor itself didn't consume it
	// (open completion / find UI keeps its own Escape).
	prevKeys := ed.OnKeyDown
	ed.OnKeyDown = func(ev *core.KeyEvent) {
		if prevKeys != nil {
			prevKeys(ev)
		}
		if ev.Key == core.KeyEscape && !ev.Handled && c.editorEditNode == nodeID {
			ed.OnFocus(&core.FocusEvent{Gained: false})
			dispatch.SetFocus(nil)
			ev.Handled = true
		}
	}
}

// setEditorSubtreeInert marks an editor and its descendants inert or
// live. Inert is hit-transparency for selection and move-drag; live
// routes gestures to the editor first per the dispatcher contract.
func setEditorSubtreeInert(ed *editors.Editor, inert bool) {
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil {
			return
		}
		if b := w.Base(); b != nil {
			b.Inert = inert
		}
		for _, ch := range w.Children() {
			if _, nested := ch.(*CanvasNode); nested {
				continue
			}
			walk(ch)
		}
	}
	walk(ed)
}

// installSelectableEditHook makes a RadioButton / Checkbox CanvasNode
// selectable and its option labels editable in place. The live widget is
// marked Inert so a click selects the node (instead of toggling an option);
// once selected, a click on an option enters edit mode for that option's
// label — the "first click selects, second click edits" pattern Label uses.
// Committed edits are mirrored back into node.Props["Options"] so they
// round-trip through sourcetrip.
func (c *Canvas) installSelectableEditHook(cn *CanvasNode, sl *inputs.SelectableList) {
	nodeID := cn.NodeID
	// Inert: HitTest falls through to the CanvasNode so the click selects the
	// node rather than the SelectableList swallowing it to toggle an option.
	sl.Base().Inert = true

	sl.SubscribeOptionsEdited(func() {
		node := c.doc.FindByID(nodeID)
		if node == nil {
			return
		}
		pre := c.doc.Clone()
		if node.Props == nil {
			node.Props = map[string]interface{}{}
		}
		// Store as []interface{} — the canonical Props slice shape (DefaultProps,
		// goread, and JSON all use it). A bare []string round-trips fine through
		// save/load but the inspector's slice editor reads it as empty, so the
		// in-place edit would make the inspector lose the options.
		opts := make([]interface{}, len(sl.Options))
		for i, o := range sl.Options {
			opts[i] = o
		}
		node.Props["Options"] = opts
		c.relayout()
		c.RecordSnapshot(pre)
		c.FireMutate()
		c.Repaint()
	})

	// Double-click renames the clicked option, matching inputs.Label's
	// double-click-to-edit. The click position (needed to pick which option) is
	// captured on the preceding press, since onDoubleClick carries only the node
	// ID. This is in addition to the single-click-when-selected path below.
	var lastPress render.Point
	if cn.onDoubleClick == nil {
		cn.onDoubleClick = func(string) {
			if c.selected != nodeID {
				c.setSelected(nodeID)
			}
			if idx := sl.OptionAtPoint(lastPress); idx >= 0 {
				sl.BeginEditOption(idx)
			}
		}
	}

	orig := cn.OnMouseDown
	cn.OnMouseDown = func(ev *core.MouseEvent) {
		if ev.Button != core.MouseButtonLeft {
			if orig != nil {
				orig(ev)
			}
			return
		}
		lastPress = ev.Pos
		if sl.IsEditing() {
			// Keep drag-threshold tracking alive but don't change selection.
			if cn.onPress != nil {
				cn.onPress(nodeID, ev.Pos)
			}
			ev.Handled = true
			return
		}
		if c.selected == nodeID {
			if idx := sl.OptionAtPoint(ev.Pos); idx >= 0 {
				// Already selected + click on an option: edit that label.
				if cn.onPress != nil {
					cn.onPress(nodeID, ev.Pos)
				}
				sl.BeginEditOption(idx)
				ev.Handled = true
				return
			}
		}
		if orig != nil {
			orig(ev)
		}
	}
}

// underlyingTree returns the *inputs.Tree backing w (the Table and List
// variants are the same type now), or nil for anything else. Callers that
// mutate Root/Refresh go through this so every variant shares one row-adding
// path.
func underlyingTree(w core.Widget) *inputs.Tree {
	if t, ok := w.(*inputs.Tree); ok {
		return t
	}
	return nil
}

// canvasAddTreeRow appends a new top-level row to the Tree/Table/List
// identified by parentID by mutating node.Props["Rows"] and rebuilding the
// live widget from props. Rows persist via sourcetrip's Tree SetRoot
// round-trip — see decodeTreeRootLit.
// CanvasAddTreeRow appends a new row to the Tree node identified by parentID.
// Exported for cross-package tests; production code reaches this via the
// Designer.OnAdd callback installed in installDesignerHooks.
func (c *Canvas) CanvasAddTreeRow(parentID string) { c.canvasAddTreeRow(parentID) }

func (c *Canvas) canvasAddTreeRow(parentID string) {
	node := c.doc.FindByID(parentID)
	if node == nil {
		return
	}
	pre := c.doc.Clone()
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	// Seed Rows from the live widget the first time, so a Tree that already
	// had rows (e.g. loaded from disk) doesn't lose them on the next add.
	rows := nodeops.AsInterfaceSlice(node.Props["Rows"])
	if _, ok := node.Props["Rows"]; !ok {
		if cn := c.FindCanvasNode(parentID); cn != nil {
			rows = SeedFromLive(cn.Widget, func(w core.Widget) any {
				if tt := underlyingTree(w); tt != nil && tt.Root() != nil {
					return tt.Root().Children
				}
				return []*inputs.TreeNode(nil)
			})
		}
	}
	rows = append(rows, map[string]interface{}{"Label": "Row " + strconv.Itoa(len(rows)+1)})
	node.Props["Rows"] = rows
	c.refreshNodeWidget(parentID)
	c.RecordSnapshot(pre)
	c.FireMutate()
	c.Repaint()
}

// installListHooks wires the canvas authoring affordances onto a live
// Tree (or the *Tree embedded in a Table / List): the "+ Add row" strip,
// the "+ Add column" header slot, row and column right-click menus, and
// an OnDelete that re-syncs node.Props["Rows"] from the mutated live
// widget so deletions persist the same way adds do.
//
// Row deletion in the designer goes through the row context menu's
// "Delete row". The Tree's own per-row delete "✕" / Delete-key affordance
// is left to the widget's Deletable prop — not forced on — so the canvas
// shows the "✕" exactly when the exported widget will (WYSIWYG).
func (c *Canvas) installListHooks(nodeID string, tt *inputs.Tree) {
	// Column AUTHORING (add / rename / delete / cell-type / align / reorder) is
	// done in the configure-data wizard, not on the canvas — so the Tree's
	// per-column canvas hooks are intentionally NOT wired here (there is no
	// second way to edit columns). Only ROW affordances, cell rendering, the
	// runtime filter-funnel preview, and header width-resize stay.
	tt.Designer = inputs.TreeDesignerHooks{InDesigner: true}
	if len(tt.Columns()) > 0 {
		tt.Designer.ExtraColumnMenuItems = func(col int) []menus.MenuItem {
			return c.ColumnEditingMenuItems(nodeID, col)
		}
	}
	tt.SubscribeAddRow(func() { c.canvasAddTreeRow(nodeID) })
	tt.SubscribeDesignerRowMenu(func(ev inputs.DesignerRowMenuEvent) {
		c.handleTreeRowContextMenu(nodeID, ev.Index, ev.Pos)
	})
	tt.SubscribeDesignerCellEdited(func(inputs.DesignerCellEditedEvent) {
		c.syncTreeRowsToProps(nodeID)
	})
	// CellFromType routes a column.CellType (set by configure-data's Display
	// picker) through the same sourcetrip.Construct factory the canvas uses
	// for palette drops, so a data-bound table renders real per-row cell
	// widgets (a ColorField for a colour field, etc.) — WYSIWYG.
	tt.Designer.CellFromType = func(node *inputs.TreeNode, col int, typeName string) core.Widget {
		return c.constructCellWidget(nodeID, node, col, typeName)
	}
	// ColumnFilterOptionsFor previews the runtime filter-funnel value picker
	// (ShowFilter) the generated app will show — built from the same
	// gqlsource.SpecsFromDataset, warmed against omni, so the canvas funnel is
	// WYSIWYG, not free text.
	tt.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {
		return c.columnFilterPreview(nodeID, col)
	}
	// A header-divider drag mutates Columns[col].Width on the live widget
	// only; mirror it back into props so the width survives the next
	// refreshNodeWidget. (Width is direct-manipulation geometry, not column
	// authoring.)
	tt.SubscribeDesignerColumnResized(func(inputs.DesignerColumnResizedEvent) {
		c.syncTreeColumnsToProps(nodeID)
	})
	tt.SubscribeRowsChanged(func(ev inputs.RowsChanged) {
		if ev.Kind == inputs.RowsDeleted {
			c.syncTreeRowsToProps(nodeID)
		}
	})
}

// syncTreeColumnsToProps re-derives node.Props["Columns"] from the live
// Tree's current Columns slice. Called after a column-menu edit (align,
// cell type) mutates the live widget, so the doc-side prop the
// .glimmer.go round-trip reads stays in step — the same pattern
// syncTreeRowsToProps uses for Rows.
func (c *Canvas) syncTreeColumnsToProps(nodeID string) {
	pre := c.doc.Clone()
	if !c.syncTreeColumnsToPropsNoUndo(nodeID) {
		return
	}
	c.RecordSnapshot(pre)
	c.FireMutate()
	c.Repaint()
}

// syncTreeColumnsToPropsNoUndo is the doc-sync half of
// syncTreeColumnsToProps without the undo/mutate chain, for callers that
// batch it into a larger undo step (setColumnField). Returns false when
// there was nothing to sync.
func (c *Canvas) syncTreeColumnsToPropsNoUndo(nodeID string) bool {
	node := c.doc.FindByID(nodeID)
	cn := c.FindCanvasNode(nodeID)
	if node == nil || cn == nil {
		return false
	}
	tt := underlyingTree(cn.Widget)
	if tt == nil {
		return false
	}
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = SeedFromLive(cn.Widget, func(core.Widget) any {
		return tt.Columns()
	})
	return true
}

// constructCellWidget builds a fresh cell widget of typeName for the
// (node, col) slot. Uses the catalog registry + sourcetrip's
// Construct factory so the same code path that instantiates a
// palette-dropped widget builds the cell — keeps the cell widget's
// styling, hints, and defaults consistent with everything else in the
// canvas. Returns nil when the type isn't in the registry; the Tree
// falls back to its editable-Label default.
func (c *Canvas) constructCellWidget(nodeID string, node *inputs.TreeNode, col int, typeName string) core.Widget {
	entry := c.registry.Get(typeName)
	if entry == nil {
		return nil
	}
	cellID := fmt.Sprintf("%s-cell-%p-%d", nodeID, node, col)
	w := sourcetrip.Construct(entry.ConstructKey(), cellID, c.registry.DefaultProps(typeName))
	if w == nil {
		return nil
	}
	// Apply the column's cell-template props (Options, Required, …) so every
	// cell in the column inherits what the column-selection inspector edits.
	// Column-geometry keys (Title/Width/Align/…) live in the same map but
	// aren't fields on the cell widget — sourcetrip.ApplyProps skips them.
	if treeNode := c.doc.FindByID(nodeID); treeNode != nil {
		if colMap, ok := ColumnPropMap(treeNode, col); ok {
			sourcetrip.ApplyProps(w, colMap)
		}
	}
	// A field editor living in a datagrid cell uses the Bare variant: the grid
	// is itself the chrome, so a boxed field (border + full form-field padding +
	// floating label + helper row) per cell reads as redundant noise and — for a
	// ComboBox at its ~44dp form height — overflows the spreadsheet row. Bare
	// drops the label/helper chrome (a column header is the label) and hugs the
	// row height. Mirrors the Data tab's schema-table cells.
	switch cell := w.(type) {
	case *inputs.TextInput:
		cell.SetVariant(theme.TextInputBare)
	case *inputs.NumberInput:
		cell.SetVariant(theme.TextInputBare)
	case *inputs.ComboBox:
		cell.SetVariant(theme.TextInputBare) // proxies to the trigger field
	}
	return w
}

// canvasAddTreeColumn appends a new column to the Tree/Table/List
// identified by parentID by mutating node.Props["Columns"] and rebuilding
// the live widget from props. Mirrors canvasAddTreeRow — the persistence
// path is the same generic tree-shape round-trip used for inspector edits.
//
// Before appending, every existing column is pinned to its current
// on-screen width so the new column (which becomes the last,
// stretch-to-fill column) doesn't make the others re-flow.
func (c *Canvas) canvasAddTreeColumn(parentID string) {
	node := c.doc.FindByID(parentID)
	if node == nil {
		return
	}
	pre := c.doc.Clone()
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	var tt *inputs.Tree
	if cn := c.FindCanvasNode(parentID); cn != nil {
		tt = underlyingTree(cn.Widget)
	}
	cols := nodeops.AsInterfaceSlice(node.Props["Columns"])
	if _, ok := node.Props["Columns"]; !ok && tt != nil {
		// Seed from live the first time so an existing Table's columns
		// (loaded from .glimmer.go source) aren't replaced by the appended
		// one — same pattern as canvasAddTreeRow.
		cols = SeedFromLive(tt, func(core.Widget) any { return tt.Columns() })
	}
	// Pin every column except the last to its resolved width, so a
	// stretch column among them doesn't re-split when the count changes.
	// The previously-last column is left at its nominal Width: it yields
	// its filled space to the appended column (which becomes the new
	// last, stretch-to-fill column).
	if tt != nil && len(cols) > 1 {
		widths := tt.ColumnWidths()
		for i := 0; i < len(cols)-1; i++ {
			if i >= len(widths) {
				break
			}
			if m, ok := cols[i].(map[string]interface{}); ok {
				m["Width"] = widths[i]
			}
		}
	}
	cols = append(cols, map[string]interface{}{
		"Title":     "Column " + strconv.Itoa(len(cols)+1),
		"Width":     100,
		"Sortable":  true,
		"Resizable": true,
	})
	node.Props["Columns"] = cols
	c.refreshNodeWidget(parentID)
	c.RecordSnapshot(pre)
	c.FireMutate()
	c.Repaint()
}

// syncTreeRowsToProps re-derives node.Props["Rows"] from the live
// Tree's current Root.Children. Called after the live widget mutates its
// own tree (a row delete), so the doc-side prop — which the .glimmer.go
// round-trip and a canvas rebuild both read — stays in step. Marks the
// document dirty and repaints.
func (c *Canvas) syncTreeRowsToProps(nodeID string) {
	node := c.doc.FindByID(nodeID)
	cn := c.FindCanvasNode(nodeID)
	if node == nil || cn == nil {
		return
	}
	tt := underlyingTree(cn.Widget)
	if tt == nil {
		return
	}
	pre := c.doc.Clone()
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Rows"] = SeedFromLive(cn.Widget, func(core.Widget) any {
		if tt.Root() != nil {
			return tt.Root().Children
		}
		return []*inputs.TreeNode(nil)
	})
	c.RecordSnapshot(pre)
	c.FireMutate()
	c.Repaint()
}

// handleTreeRowContextMenu opens a small Menu with row actions at pos.
// idx is the visible-row index the user right-clicked. Ships "Add
// child" and "Delete row" — the inspector's nested "+ Add children"
// list still exists for batch / deep editing, but the canvas menu is
// the discoverable affordance.
func (c *Canvas) handleTreeRowContextMenu(nodeID string, idx int, pos render.Point) {
	cn := c.FindCanvasNode(nodeID)
	if cn == nil {
		return
	}
	tt := underlyingTree(cn.Widget)
	if tt == nil {
		return
	}
	rows := tt.VisibleNodes()
	if idx < 0 || idx >= len(rows) {
		return
	}
	victim := rows[idx]
	// "Make subheader" / "Make regular row" toggles IsSubheader on the
	// right-clicked node. Inspector no longer exposes IsSubheader (the
	// label-only schema there had no in-context affordance for it); this
	// menu is the direct, discoverable path.
	subheaderLabel := "Make subheader"
	if victim.IsSubheader {
		subheaderLabel = "Make regular row"
	}
	items := []menus.MenuItem{
		{Label: "Add child", OnClick: func() { c.canvasAddTreeChildRow(nodeID, victim) }},
		{Label: subheaderLabel, OnClick: func() { c.canvasToggleTreeSubheader(nodeID, victim) }},
		{Label: "Delete row", OnClick: func() { tt.DeleteNode(victim) }},
	}
	c.contextMenu = inputs.NewMenu("canvas-treerow-ctx", items)
	c.contextMenu.SetParent(c)
	c.contextMenu.Show(pos)
}

// canvasAddTreeChildRow appends a new child row under parent in the
// live Tree, expands the parent so the child is immediately visible,
// and re-syncs node.Props["Rows"] from the mutated live tree (same
// path as deletion, via syncTreeRowsToProps). The new child gets a
// "Row N" label where N is its 1-based sibling index.
func (c *Canvas) canvasAddTreeChildRow(nodeID string, parent *inputs.TreeNode) {
	cn := c.FindCanvasNode(nodeID)
	if cn == nil || parent == nil {
		return
	}
	tt := underlyingTree(cn.Widget)
	if tt == nil {
		return
	}
	parent.Children = append(parent.Children, &inputs.TreeNode{
		Label: "Row " + strconv.Itoa(len(parent.Children)+1),
	})
	parent.Expanded = true
	tt.Refresh()
	c.syncTreeRowsToProps(nodeID)
	c.FireMutate()
	c.Repaint()
}

// canvasToggleTreeSubheader flips IsSubheader on node, then re-syncs
// node.Props["Rows"] so the change persists through the .glimmer.go
// round-trip. Refresh is needed because subheaders re-style the row
// (separator chrome, no selection) and reset zebra striping — without
// it the live canvas still paints the row as a regular item until the
// next layout pass.
func (c *Canvas) canvasToggleTreeSubheader(nodeID string, node *inputs.TreeNode) {
	cn := c.FindCanvasNode(nodeID)
	if cn == nil || node == nil {
		return
	}
	tt := underlyingTree(cn.Widget)
	if tt == nil {
		return
	}
	node.IsSubheader = !node.IsSubheader
	tt.Refresh()
	c.syncTreeRowsToProps(nodeID)
	c.FireMutate()
	c.Repaint()
}

// canvasAddTab adds a default-named tab to the TabView/SidebarTabs
// identified by parentID. The new tab's content is an empty Container
// (the user can drop into it afterwards). Mutates both the doc tree
// (so saves preserve the new tab) and the live widget (so the canvas
// reflects it immediately). The tab-container-aware branch of
// instantiate() keeps Props["tabLabels"] in sync.
// CanvasAddTab appends a new child Container to the TabView/SidebarTabs node
// identified by parentID and activates it. Exported for cross-package tests.
func (c *Canvas) CanvasAddTab(parentID string) { c.canvasAddTab(parentID) }

func (c *Canvas) canvasAddTab(parentID string) {
	parent := c.doc.FindByID(parentID)
	if parent == nil {
		return
	}
	pre := c.doc.Clone()
	props := c.registry.DefaultProps("Container")
	cn := c.instantiate("Container", props, parentID, len(parent.Children))
	if cn == nil {
		return
	}
	// instantiate appends the new destination to the rail end (and to
	// tabLabels). On a rail that pins a spacer / menu action to its tail
	// (the M3 nav-rail shape), that drops the new tab *below* the menu.
	// rehomeAppendedTab moves it to sit after the last real destination and
	// realigns tabKinds / tabLabels / tabIcons with parent.Children; when it
	// actually moves the entry, rebuild the live rail from the corrected doc
	// so the on-screen order matches. A plain rail (no spacer/action) keeps
	// the cheap append path untouched.
	railIdx, moved := rehomeAppendedTab(parent, cn.NodeID)
	if moved {
		nodeops.RetargetTabBadgeBindingsInsert(c.doc, parentID, railIdx)
		c.refreshNodeWidget(parentID)
	}
	// Move focus to the just-added tab so the user can drop content
	// into it immediately. AddTab inside instantiate() left the active
	// index pointing at the previously-active tab when this isn't the
	// first add.
	if tc := liveTabContainer(c, parentID); tc != nil && railIdx >= 0 {
		tc.Select(railIdx)
	}
	c.relayout()
	c.RecordSnapshot(pre)
	c.FireMutate()
	c.Repaint()
}

// rehomeAppendedTab relocates the destination newChildID — just appended to
// the rail end and to tabLabels by instantiate — so it sits immediately
// after the last existing destination, i.e. before any trailing spacer /
// menu-action run. It rewrites tabKinds / tabLabels / tabIcons so the sparse
// rail stays aligned with parent.Children, and returns (railIndex, moved).
//
// A rail with no spacer or action entry needs no move: instantiate's append
// is already correct and tabKinds stays absent, so the doc stays as compact
// as a never-converted project. In that case moved is false and railIndex is
// the appended position.
func rehomeAppendedTab(parent *models.NodeJSON, newChildID string) (int, bool) {
	kinds := nodeops.GetTabKinds(parent)
	if !nodeops.HasNonTabKind(kinds) {
		return len(parent.Children) - 1, false
	}
	// Peel the label instantiate appended off the tail; it re-inserts at the
	// destination's new rail slot below.
	labels := nodeops.GetTabLabels(parent)
	newLabel := ""
	if len(labels) > 0 {
		newLabel = labels[len(labels)-1]
		labels = append([]string(nil), labels[:len(labels)-1]...)
	}
	// Pre-add rail length: every child except the one just added, plus the
	// spacer slots that own no child. Materialise kinds to that length so
	// every existing destination carries an explicit "tab" entry and the
	// last-destination scan is well defined.
	railLen := len(kinds)
	if n := (len(parent.Children) - 1) + nodeops.SpacerCount(kinds); n > railLen {
		railLen = n
	}
	if len(labels) > railLen {
		railLen = len(labels)
	}
	for len(kinds) < railLen {
		kinds = append(kinds, nodeops.TabKindTab)
	}
	insertRail := nodeops.LastDestinationRail(kinds) + 1
	childIdx := 0
	for i := 0; i < insertRail && i < len(kinds); i++ {
		if kinds[i] != nodeops.TabKindSpacer {
			childIdx++
		}
	}
	parent.Props["tabKinds"] = nodeops.InsertStringAt(kinds, insertRail, nodeops.TabKindTab)
	parent.Props["tabLabels"] = nodeops.InsertStringAt(labels, insertRail, newLabel)
	if icons := nodeops.GetTabIcons(parent); len(icons) > 0 {
		parent.Props["tabIcons"] = nodeops.InsertStringAt(icons, insertRail, "")
	}
	if badges := nodeops.GetTabBadges(parent); len(badges) > 0 {
		nodeops.SetTabBadges(parent, nodeops.InsertIntAt(badges, insertRail, 0))
	}
	moveChildToIndex(parent, newChildID, childIdx)
	return insertRail, true
}

// moveChildToIndex relocates the child with id childID to position idx within
// parent.Children, preserving the order of the others. No-op when childID
// isn't present.
func moveChildToIndex(parent *models.NodeJSON, childID string, idx int) {
	from := -1
	for i := range parent.Children {
		if parent.Children[i].ID == childID {
			from = i
			break
		}
	}
	if from < 0 {
		return
	}
	child := parent.Children[from]
	parent.Children = append(parent.Children[:from], parent.Children[from+1:]...)
	if idx < 0 || idx > len(parent.Children) {
		idx = len(parent.Children)
	}
	parent.Children = append(parent.Children[:idx], append([]models.NodeJSON{child}, parent.Children[idx:]...)...)
}

// tabHeaderHost is the slice of TabView / SidebarTabs the canvas needs to
// map a click position to a rail entry — over the full rail (destinations
// + spacers + actions), not just the stack pages, so a spacer or a tab
// past a spacer is still hit-testable.
type tabHeaderHost interface {
	HeaderButton(idx int) *inputs.Button
	Stack() *inputs.StackedWidget
	RailLen() int
	EntryBounds(idx int) render.Rect
	IsAction(idx int) bool
}

// headerButtonIndexAt returns the rail index of the entry under pos, or
// -1 when pos isn't on any entry. Walks the full rail (RailLen) so a
// spacer slot or a tab past a spacer is reachable; spacers respond to
// any click inside their layout slot (the leftover-space rectangle they
// were given at Layout time).
func headerButtonIndexAt(h tabHeaderHost, pos render.Point) int {
	for i := 0; i < h.RailLen(); i++ {
		if b := h.HeaderButton(i); b != nil {
			if b.Bounds().ContainsPoint(pos) {
				return i
			}
			continue
		}
		// Spacer entry: hit-test its layout slot directly.
		if h.EntryBounds(i).ContainsPoint(pos) {
			return i
		}
	}
	return -1
}

// installTabSelectionHook makes a TabView / SidebarTabs CanvasNode select
// the *clicked tab's content node* instead of the container itself when
// the press lands on a tab header button — so the inspector lands on the
// thing the user means to edit. A press anywhere else on the container's
// own chrome (the strip gap, padding) falls back to selecting the
// container, matching the default CanvasNode behaviour. Clicks that land
// inside a content child never reach here — the dispatcher hits that
// child's deeper CanvasNode first.
//
// The press only ARMS the selection (armClickSelection); the release
// commits it (commitClickSelection via Canvas.OnMouseUp → selectFromClick).
// That pairing is what lets a repeat click on the same header walk up to
// the TabView itself — the promotion the inspector's reorder UI needs —
// instead of re-selecting the same tab forever. Selecting outright on
// mouse-down (as this once did) bypassed the ancestor walk entirely.
//
// This is wired here (overriding cn.OnMouseDown) rather than via the
// widget's tabChanged signal because the dispatcher's CanvasNode
// selection and the strip button's tab switch fire on different events
// (mouse-down vs mouse-up); doing the redirect at mouse-down time, with
// the click position in hand, is deterministic.
func (c *Canvas) installTabSelectionHook(cn *CanvasNode, host tabHeaderHost) {
	nodeID := cn.NodeID
	cn.OnMouseDown = func(ev *core.MouseEvent) {
		if ev.Button != core.MouseButtonLeft {
			return
		}
		ev.Handled = true
		if cn.onPress != nil {
			cn.onPress(nodeID, ev.Pos)
		}
		// A click on the rail/strip selects the tab entry (kind / label /
		// icon / onClick) instead of the content widget — the inspector
		// then renders a focused tab-header pane regardless of what the
		// content happens to be. To inspect the content widget itself,
		// the user clicks inside the content area (the deeper CanvasNode
		// gets the press).
		idx := headerButtonIndexAt(host, ev.Pos)
		if idx < 0 {
			c.armClickSelection(nodeID)
			return
		}
		// Always route to the focused tab-header inspector pane. For
		// action entries that pane includes the menu-items editor; the
		// per-item Connect wiring is reached by selecting an item there.
		c.armClickSelection(tabHeaderSelID(nodeID, idx))
	}
}

// installTabRenameHook makes a double-click on a tab header edit its label
// in place on the canvas — no inspector round-trip — mirroring the Label
// inline-edit pattern (installLabelEditHook). The first click of the
// double-click selected the tab header, and the second click's release
// promotes selection to the TabView (the ancestor walk) before the
// double-click event arrives — so the rail index is recovered from
// lastClickedID (which still names the header) rather than from the
// current selection, and selection is restored to the header first,
// mirroring attachOpenSourceHandler's double-click restore.
func (c *Canvas) installTabRenameHook(cn *CanvasNode, host *inputs.TabView) {
	nodeID := cn.NodeID
	cn.onDoubleClick = func(string) {
		parentID, idx, ok := parseTabHeaderSelID(c.selected)
		if ok && parentID == nodeID {
			c.beginTabRename(nodeID, host, idx)
			return
		}
		// Second click of the double-click promoted header → TabView.
		// Restore the header so rename opens on the tab double-clicked.
		if c.selected == nodeID {
			if parentID, idx, ok := parseTabHeaderSelID(c.lastClickedID); ok && parentID == nodeID {
				c.selected = c.lastClickedID
				if c.onSelect != nil {
					c.onSelect(c.selected)
				}
				c.beginTabRename(nodeID, host, idx)
			}
		}
	}
}

// beginTabRename enters the in-place editor on tab idx's header button,
// reusing the button's embedded Label edit machinery (the tab Button embeds
// *inputs.Label, so SetEditable / BeginEdit / SubscribeEdited are promoted).
// Spacer and action entries have no editable label and are skipped. The text
// commits on Enter or blur via commitTabRename; the subscription is single-shot
// so repeated rename sessions don't stack handlers.
func (c *Canvas) beginTabRename(nodeID string, host *inputs.TabView, idx int) {
	if idx < 0 || idx >= host.RailLen() || host.IsSpacer(idx) || host.IsAction(idx) {
		return
	}
	btn := host.HeaderButton(idx)
	if btn == nil || btn.IsEditing() {
		return
	}
	btn.SetEditable(true)
	var unsub func()
	unsub = btn.SubscribeEdited(func(newText string) {
		if unsub != nil {
			unsub()
		}
		c.commitTabRename(nodeID, host, idx, newText)
	})
	btn.BeginEdit()
	// The button is live (not inert), so a click can't focus its Label the
	// normal way — grab focus explicitly so typing lands in the editor.
	dispatch.SetFocus(btn.Label)
	c.Repaint()
}

// commitTabRename writes the edited label back to the host node's tabLabels
// prop and the live widget, then relayouts and fires the mutate hook so the
// change persists and neighbours reflow.
func (c *Canvas) commitTabRename(nodeID string, host *inputs.TabView, idx int, newText string) {
	node := c.doc.FindByID(nodeID)
	if node == nil {
		return
	}
	pre := c.doc.Clone()
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	labels := nodeops.GetTabLabels(node)
	for len(labels) <= idx {
		labels = append(labels, "")
	}
	labels[idx] = newText
	node.Props["tabLabels"] = labels
	host.SetTabLabel(idx, newText)
	c.relayout()
	c.RecordSnapshot(pre)
	c.FireMutate()
	c.Repaint()
}

// selectTabHeader puts the synthetic tab-header selection in place so the
// inspector renders the focused tab-entry pane. Always routes the press to
// the rail's idx, even when idx points at a spacer or action entry (those
// have no content widget but still need to be selectable for editing).
func (c *Canvas) selectTabHeader(parentID string, idx int) {
	sel := tabHeaderSelID(parentID, idx)
	c.selected = sel
	c.lastClickedID = sel
	if c.onSelect != nil {
		c.onSelect(sel)
	}
	c.Repaint()
}

// handleTabContextMenu opens a small Menu with tab-management actions
// at pos. v1 ships only Delete; rename comes via the inspector for now.
func (c *Canvas) handleTabContextMenu(parentID string, idx int, pos render.Point) {
	parent := c.doc.FindByID(parentID)
	if parent == nil || idx < 0 || idx >= len(parent.Children) {
		return
	}
	items := []menus.MenuItem{
		{Label: "Delete tab", OnClick: func() { c.canvasDeleteTab(parentID, idx) }},
	}
	c.contextMenu = inputs.NewMenu("canvas-tab-ctx", items)
	c.contextMenu.SetParent(c)
	c.contextMenu.Show(pos)
}

// canvasDeleteTab removes the tab at idx from both the live widget and
// the doc. The corresponding child node is removed (along with its
// canvas wrapper); Props["tabLabels"] is spliced so the remaining
// labels and children stay aligned.
func (c *Canvas) canvasDeleteTab(parentID string, idx int) {
	parent := c.doc.FindByID(parentID)
	if parent == nil || idx < 0 || idx >= len(parent.Children) {
		return
	}
	// Splice tabLabels first so a failure later doesn't desync things.
	labels := nodeops.GetTabLabels(parent)
	if idx < len(labels) {
		parent.Props["tabLabels"] = append(labels[:idx], labels[idx+1:]...)
	}
	if badges := nodeops.GetTabBadges(parent); idx < len(badges) {
		nodeops.SetTabBadges(parent, nodeops.RemoveIntAt(badges, idx))
	}
	nodeops.RetargetTabBadgeBindingsDelete(c.doc, parent.ID, idx)
	childID := parent.Children[idx].ID
	if tc := liveTabContainer(c, parentID); tc != nil {
		tc.RemoveTab(idx)
	}
	c.Delete(childID)
}

// liveTabContainer resolves parentID to a *inputs.TabView via the canvas
// node table (any widget satisfying nodeops.TabContainer). Returns nil otherwise.
func liveTabContainer(c *Canvas, parentID string) nodeops.TabContainer {
	cn := c.FindCanvasNode(parentID)
	if cn == nil {
		return nil
	}
	if tc, ok := cn.Widget.(nodeops.TabContainer); ok {
		return tc
	}
	return nil
}

// NextStepLabel returns a default label for a new step — "Step N", matching
// glimmer Stepper.AddChild's auto-naming. Called after the child is inserted
// into parent.Children, so the 1-based label is len(Children).
func NextStepLabel(parent *models.NodeJSON) string {
	return StepLabelAt(len(parent.Children) - 1)
}

// StepLabelAt is the default label for the step at a 0-based index. The drag
// preview seeds its steps without a document behind them, so it labels by
// index; going through the same function keeps the preview's rail identical to
// the one the drop commits via NextStepLabel.
func StepLabelAt(index int) string {
	return "Step " + strconv.Itoa(index+1)
}

// radioCardHost returns the RadioButton and true when w is a Card-variant
// radio — the per-instance managed container whose children are its option
// cards' embedded content. A Ring / Box radio returns false: it hosts no
// children, so the canvas must treat it as a leaf. This is the RadioButton
// analog of the nodeops.TabContainer / nodeops.StepContainer type checks, except the gate is
// the live Variant() (per-instance) rather than the type alone.
func radioCardHost(w core.Widget) (*inputs.RadioButton, bool) {
	rb, ok := w.(*inputs.RadioButton)
	if !ok || rb.Variant() != inputs.RadioCard {
		return nil, false
	}
	return rb, true
}

// cardIndexOf returns the option index a Card child is bound to
// (Props["cardIndex"]), defaulting to 0. JSON round-trips ints as float64.
func cardIndexOf(child models.NodeJSON) int {
	switch n := child.Props["cardIndex"].(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

// ensureCardContainers makes a Card radio's document children a dense set of
// per-option Container nodes — one per Option, in cardIndex order — so every
// card owns a real, selectable, droppable content container (empty ones show
// the standard dashed placeholder, and a drop falls through into them like any
// other container). Adds a Container for each option that lacks one and trims
// any beyond the option count; existing containers and their contents are
// preserved. No-op for a non-Card radio. Returns true if it changed the doc.
func (c *Canvas) ensureCardContainers(radioID string) bool {
	node := c.doc.FindByID(radioID)
	if node == nil {
		return false
	}
	if rbCN := c.FindCanvasNode(radioID); rbCN == nil {
		return false
	} else if _, ok := radioCardHost(rbCN.Widget); !ok {
		return false
	}
	want := len(nodeops.AsInterfaceSlice(node.Props["Options"]))
	changed := false
	// Trim containers whose option no longer exists (an option was removed).
	var stale []string
	for _, ch := range node.Children {
		if cardIndexOf(ch) >= want {
			stale = append(stale, ch.ID)
		}
	}
	for _, id := range stale {
		c.doc.RemoveByID(id)
		if cn := c.FindCanvasNode(id); cn != nil {
			c.removeNodeAndChildren(cn)
		}
		changed = true
	}
	// Add a Container for every option index that lacks one. Keyed by cardIndex
	// (not position) so a partially-populated doc back-fills the gaps correctly.
	have := map[int]bool{}
	for _, ch := range node.Children {
		have[cardIndexOf(ch)] = true
	}
	for i := 0; i < want; i++ {
		if have[i] {
			continue
		}
		props := c.registry.DefaultProps("Container")
		props["cardIndex"] = i
		if c.instantiate("Container", props, radioID, len(node.Children)) != nil {
			changed = true
		}
	}
	return changed
}

// applyCardsInOrder rebuilds a Card radio's embedded content from its node's
// children in document order — one AddCardChild(cardIndex, child) per child, so
// each lands in the option container it's bound to. The RadioButton analog of
// ApplyStepsInOrder; sparse indices (content on option 2 but not 0/1) are
// honoured because the index rides on each child.
func applyCardsInOrder(rb *inputs.RadioButton, node *models.NodeJSON, contentByID map[string]core.Widget) {
	for i := range node.Children {
		child := node.Children[i]
		w := contentByID[child.ID]
		if w == nil {
			continue
		}
		rb.AddCardChild(cardIndexOf(child), w)
	}
}

// onStepChanged reacts to a Stepper's active step changing on the canvas (a
// click on a step's number node, via SetInDesigner making every step
// clickable). It relayouts so the newly-active step's content gets real bounds
// and becomes hit-testable, then selects that content node so the inspector
// lands on the step the user is now editing. Falls back to selecting the
// Stepper when the step has no live content node yet.
func (c *Canvas) onStepChanged(nodeID string, idx int) {
	c.relayout()
	c.selectStepContent(nodeID, idx)
	c.Repaint()
}

// selectStepContent moves the canvas selection to the content node of step idx
// under the Stepper identified by parentID — the node at parent.Children[idx].
// Falls back to selecting parentID when the step has
// no live content CanvasNode yet.
func (c *Canvas) selectStepContent(parentID string, idx int) {
	target := parentID
	if parent := c.doc.FindByID(parentID); parent != nil && idx >= 0 && idx < len(parent.Children) {
		if contentID := parent.Children[idx].ID; c.FindCanvasNode(contentID) != nil {
			target = contentID
		}
	}
	c.selected = target
	c.lastClickedID = target
	if c.onSelect != nil {
		c.onSelect(target)
	}
	c.Repaint()
}

// --- ButtonGroup members -----------------------------------------------------
//
// A ButtonGroup's members are full Buttons, but they aren't separate canvas
// nodes — the group owns and lays them out. The doc stores them as
// Props["members"]: a []interface{} of map[string]interface{} keyed Label /
// Icon / OnClick (the same shape the inspector's tree-shape editor uses, and
// the same that sourcetrip emits/parses as bg.AddButton(…)+SetStartIcon/
// SubscribeClicked). The legacy Props["buttonLabels"] []string form is
// migrated to this on first access. Add/delete here mutate the prop and the
// live widget so the canvas updates immediately; the inspector edits the
// per-member fields.

// liveButtonGroup resolves nodeID to the live *inputs.ButtonGroup via the
// canvas node table, or nil when the node is something else.
func liveButtonGroup(c *Canvas, nodeID string) *inputs.ButtonGroup {
	cn := c.FindCanvasNode(nodeID)
	if cn == nil {
		return nil
	}
	bg, _ := cn.Widget.(*inputs.ButtonGroup)
	return bg
}

// handleButtonContextMenu opens a small Menu with member-management
// actions at pos. v1 ships only Delete; per-member text/icon/onClick are
// edited from the inspector's Members list.
func (c *Canvas) handleButtonContextMenu(nodeID string, idx int, pos render.Point) {
	node := c.doc.FindByID(nodeID)
	if node == nil {
		return
	}
	members := nodeops.ButtonGroupMemberList(node)
	if idx < 0 || idx >= len(members) {
		return
	}
	items := []menus.MenuItem{
		{Label: "Delete button", OnClick: func() { c.canvasDeleteButton(nodeID, idx) }},
	}
	c.contextMenu = inputs.NewMenu("canvas-buttongroup-ctx", items)
	c.contextMenu.SetParent(c)
	c.contextMenu.Show(pos)
}

// canvasDeleteButton removes member idx from the ButtonGroup nodeID in
// both the doc and the live widget.
func (c *Canvas) canvasDeleteButton(nodeID string, idx int) {
	node := c.doc.FindByID(nodeID)
	if node == nil {
		return
	}
	members := nodeops.ButtonGroupMemberList(node)
	if idx < 0 || idx >= len(members) {
		return
	}
	pre := c.doc.Clone()
	node.Props["members"] = append(append([]interface{}{}, members[:idx]...), members[idx+1:]...)
	if bg := liveButtonGroup(c, nodeID); bg != nil {
		bg.RemoveButton(idx)
	}
	c.relayout()
	c.RecordSnapshot(pre)
	c.FireMutate()
	c.Repaint()
}

// ColumnEditingMenuItems is the "Editing…" item of a canvas table's column
// menu: it opens the Editing card in a popover on the table and writes the
// edit through setColumnEditor. It is the one owner of this item; a host that
// adds menu items of its own (the schema-bound table's Hide / Delete) appends
// to this list rather than replacing Designer.ExtraColumnMenuItems.
func (c *Canvas) ColumnEditingMenuItems(nodeID string, col int) []menus.MenuItem {
	return []menus.MenuItem{{Label: "Editing…", OnClick: func() { c.openColumnEditing(nodeID, col) }}}
}

// editingPopovers holds the open Editing card popover per canvas.
var editingPopovers = map[*Canvas]*inputs.Popover{}

// openColumnEditing shows the Editing card for column col of nodeID.
func (c *Canvas) openColumnEditing(nodeID string, col int) {
	cn := c.FindCanvasNode(nodeID)
	node := c.doc.FindByID(nodeID)
	if cn == nil || node == nil {
		return
	}
	if p := editingPopovers[c]; p != nil {
		p.Dismiss()
		delete(editingPopovers, c)
	}
	var cur inputs.CellEditor
	if m, ok := ColumnPropMap(node, col); ok {
		cur = ColumnEditorFromProps(m)
	} else if tt := underlyingTree(cn.Widget); tt != nil && col < len(tt.Columns()) {
		cur = tt.Columns()[col].Editor
	}
	card := cards.NewColumnEditorForm("column-editor-form")
	card.SetEditor(cur)
	card.SubscribeChanged(func(e inputs.CellEditor) { c.setColumnEditor(nodeID, col, e) })
	pop := inputs.NewPopover("colediting-pop", cn.Widget, card)
	pop.Fixed = true
	pop.SetOnDismiss(func() { delete(editingPopovers, c) })
	editingPopovers[c] = pop
	pop.Show()
	pop.Layout(render.Rect{})
}

// setColumnEditor writes e as column col's Editor prop as one undoable edit
// and rebuilds the live table from it. The read-only zero editor deletes the
// key.
func (c *Canvas) setColumnEditor(nodeID string, col int, e inputs.CellEditor) {
	node := c.doc.FindByID(nodeID)
	if node == nil {
		return
	}
	pre := c.doc.Clone()
	if _, ok := node.Props["Columns"]; !ok {
		c.syncTreeColumnsToPropsNoUndo(nodeID)
	}
	m, ok := ColumnPropMap(node, col)
	if !ok {
		return
	}
	if prop := ColumnEditorProp(e); prop != nil {
		m["Editor"] = prop
	} else {
		delete(m, "Editor")
	}
	c.RecordSnapshot(pre)
	c.FireMutate()
	c.refreshNodeWidget(nodeID)
	c.Repaint()
}

// ColumnEditorFromProps reads a column map's Editor prop into the Editing
// card's value; a column without one is read-only (the zero editor).
func ColumnEditorFromProps(m map[string]interface{}) inputs.CellEditor {
	var e inputs.CellEditor
	em, _ := m["Editor"].(map[string]interface{})
	if em == nil {
		return e
	}
	kind, _ := em["Kind"].(string)
	for i, n := range []string{"None", "Text", "Number", "Choice", "Bool"} {
		if n == kind {
			e.Kind = inputs.EditKind(i)
		}
	}
	switch o := em["Options"].(type) {
	case []string:
		e.Options = append([]string(nil), o...)
	case []interface{}:
		for _, v := range o {
			if s, ok := v.(string); ok {
				e.Options = append(e.Options, s)
			}
		}
	}
	num := func(v interface{}) float64 {
		switch n := v.(type) {
		case float64:
			return n
		case int:
			return float64(n)
		case int64:
			return float64(n)
		}
		return 0
	}
	e.Min, e.Max, e.Step = num(em["Min"]), num(em["Max"]), num(em["Step"])
	e.HasMin, _ = em["HasMin"].(bool)
	e.HasMax, _ = em["HasMax"].(bool)
	e.Required, _ = em["Required"].(bool)
	e.Message, _ = em["Message"].(string)
	return e
}

// ColumnEditorProp is the props-level Editor map for e (the form
// sourcetrip writes as `Editor: inputs.CellEditor{…}`); nil for the
// read-only zero kind, which the callers turn into a deleted key.
func ColumnEditorProp(e inputs.CellEditor) map[string]interface{} {
	if e.Kind == inputs.EditNone {
		return nil
	}
	m := map[string]interface{}{"Kind": []string{"None", "Text", "Number", "Choice", "Bool"}[e.Kind]}
	if len(e.Options) > 0 {
		opts := make([]interface{}, len(e.Options))
		for i, o := range e.Options {
			opts[i] = o
		}
		m["Options"] = opts
	}
	if e.Min != 0 {
		m["Min"] = e.Min
	}
	if e.Max != 0 {
		m["Max"] = e.Max
	}
	if e.HasMin {
		m["HasMin"] = true
	}
	if e.HasMax {
		m["HasMax"] = true
	}
	if e.Step > 0 {
		m["Step"] = e.Step
	}
	if e.Required {
		m["Required"] = true
	}
	if e.Message != "" {
		m["Message"] = e.Message
	}
	return m
}
