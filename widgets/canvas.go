package widgets

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/app/samplerows"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/dock"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/undo"
	xdraw "golang.org/x/image/draw"
)

// CanvasNode wraps a glimmer widget that lives on the canvas. It tracks
// the originating NodeJSON so clicks can select / inspect / re-emit it.
// ParentNodeID is "" for top-level nodes (direct children of the canvas);
// for widgets nested inside a Container it holds the container's node ID.
type CanvasNode struct {
	*core.BaseWidget
	NodeID       string
	ParentNodeID string
	Widget       core.Widget
	// isContainer is the catalog's AcceptsChildren for this node's type — a
	// node that can host children. An empty one (no children) gets a dashed
	// placeholder so it's visible instead of collapsing to nothing.
	isContainer bool
	// showPlaceholder is set during Layout when this is an empty container.
	// Draw then paints the dashed box.
	showPlaceholder bool
	onClick         func(string)
	onContext       func(string, render.Point)
	onDoubleClick   func(string)
	// onPress is called on left mouse-down before onClick. Set by Canvas via
	// installMovePressHook so the canvas can track drag thresholds even when
	// the HitTest lands on an inner widget (Label, Button, etc.) rather than
	// the CanvasNode itself.
	onPress func(string, render.Point)
	// deferToOverlay, when set, reports whether a press on this node must
	// be left unhandled so the canvas's draw overlay draws instead.
	deferToOverlay func() bool
}

func newCanvasNodeImpl(node *models.NodeJSON, w core.Widget, onClick func(string), onContext func(string, render.Point), parentNodeID string) *CanvasNode {
	cn := &CanvasNode{
		BaseWidget:   core.NewBaseWidget("canvas_" + node.ID),
		NodeID:       node.ID,
		ParentNodeID: parentNodeID,
		Widget:       w,
		onClick:      onClick,
		onContext:    onContext,
	}
	cn.SetStretch(0, 0)
	w.SetParent(cn)
	cn.OnMouseDown = func(ev *core.MouseEvent) {
		if ev.Button != core.MouseButtonLeft {
			return
		}
		if cn.deferToOverlay != nil && cn.deferToOverlay() {
			return // leave the press unhandled so the overlay draws
		}
		if cn.onPress != nil {
			cn.onPress(cn.NodeID, ev.Pos)
		}
		if cn.onClick != nil {
			cn.onClick(clickSelectionID(cn, ev.Pos))
		}
		ev.Handled = true
	}
	cn.OnDoubleClick = func(ev *core.MouseEvent) {
		if ev.Button != core.MouseButtonLeft {
			return
		}
		if cn.onDoubleClick != nil {
			cn.onDoubleClick(cn.NodeID)
			ev.Handled = true
		}
	}
	cn.OnContextMenu = func(ev *core.MouseEvent) {
		if cn.onContext != nil {
			cn.onContext(cn.NodeID, ev.Pos)
		}
		ev.Handled = true
	}
	return cn
}

func (cn *CanvasNode) Children() []core.Widget { return []core.Widget{cn.Widget} }

// dragGhostWidget is inserted into the live layout while a canvas-move or
// palette drag is in flight. It holds the space the dragged widget would
// occupy, causing siblings to shift around it in real time.
//
// When `preview` is set (palette drops), the ghost lays out and draws the
// freshly-constructed widget at the drop site and overlays a faint highlight
// tint plus a drop-target ring — so the user sees the actual widget rendered
// in place, marked as the in-progress drop. When `preview` is nil
// (canvas-move drags), the ghost falls back to a translucent fill at the
// fixed dimensions of the moving widget — the moving widget is already on
// screen following the cursor, so the placeholder doesn't need to render it
// a second time.
//
// **invariant:** fixedW > 0 and fixedH > 0 OR preview != nil at construction.
type dragGhostWidget struct {
	*core.BaseWidget
	fixedW  int
	fixedH  int
	preview core.Widget
	// edgeSide, when non-zero, switches the ghost into edge-align preview
	// mode: instead of a plain placeholder it paints the widget pinned to one
	// end of the row (edgeSide < 0 left, > 0 right) with a spacer "spring"
	// filling the rest — a live preview of the HorizontalLayout + Spacer the
	// drop will create. edgeChildW is the pinned widget's width within the row.
	edgeSide   int
	edgeChildW int
}

// Edge-align drag gesture (see updateEdgeDwell): dwelling a move-drag against
// the left/right inner edge of a vertical parent wraps the dragged widget in a
// HorizontalLayout + Spacer so it pins to that edge — the common "lone button,
// bottom-right" arrangement without hand-building the layout and spacer.
const (
	// edgeAlignZonePx is the width of each left/right "align to this edge" band
	// inside the parent. Clamped to a third of the parent width so a narrow
	// parent still leaves a neutral centre.
	edgeAlignZonePx = 48
	// edgeAlignJitterPx lets a near-still cursor keep dwelling; movement beyond
	// this (Manhattan px) while arming restarts the stillness window.
	edgeAlignJitterPx = 4
	// edgeAlignDwellFrames is how many still frames (~0.4s at 60fps) the cursor
	// must hold in the band before the gesture arms. A deliberate pause, not a
	// quick flick, so an ordinary move-drag never trips it.
	edgeAlignDwellFrames = 24
	// edgeAlignSpringGapPx separates the pinned-widget slot from the spacer
	// spring in the preview so the two read as distinct. Deliberately
	// fixed preview px, not theme spacing: the preview paints in screen
	// px by design, and 4 matches Space(1) at the default base.
	edgeAlignSpringGapPx = 4 // conformance:ignore custom-spacing -- fixed preview px, not theme spacing
)

func newDragGhostWidget(w, h int) *dragGhostWidget {
	return &dragGhostWidget{
		BaseWidget: core.NewBaseWidget("canvas_drag_ghost"),
		fixedW:     w,
		fixedH:     h,
	}
}

// newDragGhostWithPreview wraps a freshly-constructed preview widget so the
// inline placeholder renders the actual widget the user is about to drop
// instead of a generic translucent rect. Mirrors the preview's Hints onto
// the wrapper's BaseWidget so parent layouts that consult Hints.StretchH /
// StretchV see the same values they would for the real widget — without
// this a Spacer preview reads as zero stretch, collapses to 0×0, and the
// dashed-border placeholder paints into an empty rect.
func newDragGhostWithPreview(preview core.Widget) *dragGhostWidget {
	g := &dragGhostWidget{
		BaseWidget: core.NewBaseWidget("canvas_drag_ghost"),
		preview:    preview,
	}
	if preview != nil {
		preview.SetParent(g)
		if base := preview.Base(); base != nil {
			g.Base().Hints = base.Hints
		}
	}
	return g
}

func (g *dragGhostWidget) Measure(c render.Constraints) render.Size {
	if g.preview != nil {
		return g.preview.Measure(c)
	}
	return render.Size{W: g.fixedW, H: g.fixedH}
}

func (g *dragGhostWidget) Layout(r render.Rect) {
	g.SetBounds(r)
	if g.preview != nil {
		g.preview.Layout(r)
	}
}

func (g *dragGhostWidget) Draw(screen canvas.Surface) {
	r := g.Bounds()
	if r.IsEmpty() {
		return
	}
	if g.edgeSide != 0 {
		drawEdgeAlignRow(screen, r, g.edgeSide, g.edgeChildW)
		return
	}
	if g.preview != nil {
		g.preview.Draw(screen)
		// Most previews need the drop-target ring as a visible frame.
		// Widgets that already paint a distinctive border in designer
		// mode (Spacer's dashed placeholder) only need the tint — the
		// solid ring at the edge would otherwise paint over the dashed
		// pattern and hide it.
		if previewPaintsOwnBorder(g.preview) {
			drawDropTint(screen, r)
		} else {
			drawDropHighlight(screen, r)
		}
		return
	}
	drawDropGhost(screen, r)
}

// drawEdgeAlignRow paints the edge-align preview inside row: the dragged widget
// pinned to one end (side < 0 left, > 0 right) as a drop-ghost slot, and the
// spacer "spring" that will fill the remaining width — the live picture of the
// HorizontalLayout + Spacer the drop will create. childW is the pinned widget's
// natural width; it is clamped so a widget wider than the row still shows a slot.
func drawEdgeAlignRow(screen canvas.Surface, row render.Rect, side, childW int) {
	if childW > row.W {
		childW = row.W
	}
	var slot, spring render.Rect
	if side < 0 { // pin left, spring on the right
		slot = render.Rect{X: row.X, Y: row.Y, W: childW, H: row.H}
		spring = render.Rect{X: slot.Right() + edgeAlignSpringGapPx, Y: row.Y, W: row.Right() - slot.Right() - edgeAlignSpringGapPx, H: row.H}
	} else { // pin right, spring on the left
		slot = render.Rect{X: row.Right() - childW, Y: row.Y, W: childW, H: row.H}
		spring = render.Rect{X: row.X, Y: row.Y, W: slot.X - row.X - edgeAlignSpringGapPx, H: row.H}
	}
	if spring.W > 0 {
		inputs.DrawSpacerPlaceholder(screen, spring, true, false, theme.Active().Tokens.Primary)
	}
	drawDropGhost(screen, slot)
}

// PaletteMime is the drag MIME type used for palette → canvas drops.
const PaletteMime = "application/x-garnish-widget-spec"

// FileDropMime is the drag MIME type the file explorer emits for file
// moves. The canvas also accepts it so users can drag a project's
// .glimmer.go file (under widgets/ or pages/) directly onto the canvas to
// instantiate that composite instead of picking it from a palette section.
// The string must match glimmer's files.filePayloadType.
const FileDropMime = "application/x-glimmer-files"

// hintsKey is the reserved key under node.Props that holds SizeHints overrides.
const hintsKey = "hints"

// tabHeaderSelIDSep separates a TabView/SidebarTabs NodeID from a rail index
// in a synthetic tab-header selection ID. Same kebab-incompatible shape as
// treeColumnSelIDSep so it can't collide with a real NodeID.
const tabHeaderSelIDSep = "::tab::"

// tabHeaderSelID builds a synthetic selection ID for the rail entry at idx
// in the TabView/SidebarTabs node parentID. Consumed by parseTabHeaderSelID,
// SelectedTabHeader (which maps to the parent NodeJSON), and the inspector
// (which renders the focused tab-header pane).
func tabHeaderSelID(parentID string, idx int) string {
	return fmt.Sprintf("%s%s%d", parentID, tabHeaderSelIDSep, idx)
}

// parseTabHeaderSelID splits a synthetic tab-header selection ID back into
// the parent NodeID and rail index. ok=false for any string that isn't one.
func parseTabHeaderSelID(id string) (parentID string, idx int, ok bool) {
	i := strings.Index(id, tabHeaderSelIDSep)
	if i < 0 {
		return "", 0, false
	}
	n, err := strconv.Atoi(id[i+len(tabHeaderSelIDSep):])
	if err != nil {
		return "", 0, false
	}
	return id[:i], n, true
}

// clickSelectionID returns the selection ID to fire for a click on cn. A click
// on any widget — including a Tree — selects the whole widget; column authoring
// is done in the configure-data wizard, not by clicking individual columns on
// the canvas.
func clickSelectionID(cn *CanvasNode, pos render.Point) string {
	return cn.NodeID
}

// attachOpenSourceHandler binds cn's double-click to open the source
// .glimmer.go file for the project widget identified by typeName. No-op
// when the type isn't a project widget or has no registered source path.
// OnOpenSource is read lazily inside the closure so this works regardless
// of attachment order — the canvas materialises children inside NewCanvas
// before the host has a chance to wire OnOpenSource. The resulting
// affordance lets users drill from a parent canvas (e.g. main_page.glimmer.go)
// into a sub-page's source (workflow.glimmer.go) with a double-click —
// the file-per-page boundary stays intact.
func (c *Canvas) attachOpenSourceHandler(cn *CanvasNode, typeName string) {
	if cn == nil {
		return
	}
	if c.LookupProjectWidgetPath == nil {
		return
	}
	path := c.LookupProjectWidgetPath(typeName)
	if path == "" {
		return
	}
	cn.onDoubleClick = func(nodeID string) {
		// The first click of a double-click selected this node; the second
		// click invoked the ancestor-walk in setSelected and moved selection
		// up to the parent. Restore selection to the project widget itself
		// so the user's mental model ("I'm acting on Workflow") matches
		// what's on screen before the new file opens.
		if c.selected != nodeID {
			c.selected = nodeID
			c.lastClickedID = nodeID
			if c.onSelect != nil {
				c.onSelect(nodeID)
			}
			c.Repaint()
		}
		if c.OnOpenSource != nil {
			c.OnOpenSource(path)
		}
	}
}

// canvasNodeMinSize floors every node's size on the canvas so nothing renders
// at 0 (invisible, unclickable). An empty container that would collapse to
// nothing instead gets canvasEmptyBox so its dashed placeholder + label fit.
// Designer-only: it never affects the running app's layout.
const canvasNodeMinSize = 16

var canvasEmptyBox = render.Size{W: 132, H: 48}

func (cn *CanvasNode) Measure(c render.Constraints) render.Size {
	if cn.emptyContainer() {
		return canvasEmptyBox
	}
	sz := cn.Widget.Measure(c)
	cn.mirrorIntrinsicMin()
	if sz.W < canvasNodeMinSize {
		sz.W = canvasNodeMinSize
	}
	if sz.H < canvasNodeMinSize {
		sz.H = canvasNodeMinSize
	}
	return sz
}

// mirrorIntrinsicMin lifts the wrapped widget's intrinsic minimum onto the
// wrapper. Canvas layouts arrange the WRAPPER, so they read its Hints, and
// instantiate / materializeNode copy the inner widget's hints across once at
// construction. A widget is allowed to compute its own floor inside Measure
// instead ("it sets its intrinsic Hints.Min in the constructor, or by flooring
// what Measure returns"), and that lands after the copy — invisible to every
// layout, so a parent short of room crushes the widget straight through the
// minimum it declared. Splitter is the case that surfaced it: its panes
// collapsed to nothing beside two greedy siblings.
//
// Only ever raises, so a larger user override survives; an axis pinned to a
// fixed size (Min == Max, what SetFixedSize writes) is left alone rather than
// broken out of that pairing.
func (cn *CanvasNode) mirrorIntrinsicMin() {
	ib := cn.Widget.Base()
	b := cn.Base()
	if ib == nil || b == nil {
		return
	}
	if !(b.Hints.Max.W > 0 && b.Hints.Min.W == b.Hints.Max.W) && ib.Hints.Min.W > b.Hints.Min.W {
		b.Hints.Min.W = ib.Hints.Min.W
	}
	if !(b.Hints.Max.H > 0 && b.Hints.Min.H == b.Hints.Max.H) && ib.Hints.Min.H > b.Hints.Min.H {
		b.Hints.Min.H = ib.Hints.Min.H
	}
}

// emptyContainer reports whether this node hosts children (per the catalog's
// AcceptsChildren) but currently has none — the case that would render as an
// invisible, unselectable region without a placeholder. Detected from the
// child count, not Measure, since a themed container reports its padded size
// rather than zero once laid out.
func (cn *CanvasNode) emptyContainer() bool {
	if cn.Widget == nil {
		return false
	}
	// A radio draws its own chrome (ring rows or outlined cards) whether or not
	// it hosts content, so it is never an invisible empty region — no dashed
	// placeholder, in any variant.
	if _, isRadio := cn.Widget.(*inputs.RadioButton); isRadio {
		return false
	}
	return cn.isContainer && len(cn.Widget.Children()) == 0
}

func (cn *CanvasNode) Layout(r render.Rect) {
	cn.BaseWidget.Layout(r)
	cn.Widget.Layout(r)
	cn.showPlaceholder = cn.emptyContainer()
}

// Draw renders the wrapped widget. We override this because BaseWidget.Draw
// iterates b.Children() via direct method dispatch (not interface
// dispatch), so it can't see the cn.Widget exposed only through the
// CanvasNode.Children() override.
func (cn *CanvasNode) Draw(screen canvas.Surface) {
	if cn.Widget == nil {
		return
	}
	cn.Widget.Draw(screen)
	if cn.showPlaceholder {
		drawNodePlaceholder(screen, cn.Bounds())
	}
}

// drawNodePlaceholder paints a dashed outline for a node that would otherwise
// render invisibly (an empty container), so it stays visible and selectable.
// Designer-only — the running app never shows it. No label: the dashed box is
// the whole cue.
func drawNodePlaceholder(screen canvas.Surface, r render.Rect) {
	tok := theme.Active().Tokens
	border := tok.OutlineVariant
	if border.A == 0 {
		border = tok.Outline
	}
	drawDashedRect(screen, r, border)
}

// acceptsChildren reports whether typeName's catalog entry can host children
// (a container). Used to give an empty container a visible placeholder.
func (c *Canvas) acceptsChildren(typeName string) bool {
	entry := c.registry.Get(typeName)
	return entry != nil && entry.AcceptsChildren
}

// nodeAcceptsChildren is the per-instance answer: the catalog says what the
// type can do, and the live widget gets the last word on what *this* instance
// can do. A radio group is a container as a Card (its tiles embed widgets) and
// a leaf as a Ring or Segmented — same Go type, no content slot. Treating the
// leaf as a drop target loses the drop: the document records a child the widget
// can never show.
func (c *Canvas) nodeAcceptsChildren(typeName string, w core.Widget) bool {
	if !c.acceptsChildren(typeName) {
		return false
	}
	if a, ok := w.(core.ChildAcceptor); ok {
		return a.AcceptsChildren()
	}
	return true
}

// resizeEdge identifies which corner / edge handle is being dragged. Only
// the bottom-right corner and the right / bottom edges are valid for v1
// because a layout-driven UI has no notion of "position" on a child — only
// size grows that don't shift the origin make sense.
type resizeEdge int

const (
	edgeNone resizeEdge = iota
	edgeE
	edgeS
	edgeSE
)

// resizeDragState tracks an in-flight corner / edge drag on the selected
// canvas node. Snapshotted W/H let mouse-move compute new dimensions from
// the absolute mouse position rather than accumulating per-frame deltas
// (which drifts when the dispatcher coalesces moves).
type resizeDragState struct {
	nodeID     string
	edge       resizeEdge
	startMouse render.Point
	startW     int
	startH     int
	// pre is the pre-drag document snapshot for undo, captured on the
	// first actual delta so a press without movement pushes no entry.
	pre *models.Document
}

// Canvas is the central design surface. It implements DropTarget so the
// palette can drop new widgets onto it. Each drop becomes a CanvasNode +
// a NodeJSON child of the document root (or a selected Container node).
//
// **invariant:** every entry in c.nodes corresponds to exactly one
// NodeJSON in c.doc; removals/inserts go through Delete/instantiate so
// the two stay aligned.
type Canvas struct {
	*core.BaseWidget
	// Path is the disk path of the file this canvas edits ("" for an
	// unsaved untitled buffer). Set by the host (Designer) after
	// construction; the Canvas treats it as opaque metadata so it can
	// answer "which file am I?" without the host maintaining a parallel map.
	Path              string
	overlay           *inputs.DrawOverlay // hosts the document root
	host              *rootOverlayHost    // presents the root at the overlay's size
	overlaySubscribed bool
	samples           samplerows.Rows
	shownPart         string
	locked            bool
	onStrokeCommitted func(inputs.Stroke)
	onMarkSelected    func(int)
	onStrokeErased    func(inputs.Stroke)
	registry          *catalog.Registry
	doc               *models.Document
	nodes             []*CanvasNode
	selected          string
	// colOptionsPreview lazily caches a gqlsource.ColumnOptions per data-bound
	// table node so the column-filter funnel previews the same value-picker the
	// generated app shows (WYSIWYG). Built from gqlsource.SpecsFromDataset, warmed
	// against omni in the background; invalidated when a column re-binds. A nil
	// entry is a cached negative (no dataset / no server / no option columns).
	colOptionsPreview map[string]*gqlsource.ColumnOptions
	dropTarget        string // node ID of container being hovered during a drag; "" = root
	dropType          string // payload type being dragged (catalog widget type)
	dropMoveID        string // node ID being moved in a canvas-move drag; "" when idle
	dropIndex         int    // sibling index where the dragged widget would be inserted
	// moveOrigParent is the dragged node's parent at activation, paired
	// with edgeOrigIndex (its slot) for the home-slot no-op in
	// commitMoveDrag. Set on every activation; cleared with the rest of
	// the drag state.
	moveOrigParent string
	dropGhost      render.Rect
	// dragGhost is the placeholder widget inserted into the live layout
	// while a canvas-move drag is in flight. Nil when no move drag is
	// active. The ghost draws itself with the standard drop-indicator style
	// and reports a fixed Measure equal to the dragged node's last known
	// size, so sibling widgets shift around it in real time.
	dragGhost *dragGhostWidget
	// dragGhostParentID is the node ID of the container whose Widget.Base()
	// currently holds dragGhost as a child. "" when the ghost is not
	// inserted into any parent.
	dragGhostParentID string
	// dragHiddenCN is the CanvasNode removed from the live layout at the
	// start of a canvas-move drag. Restored by clearMoveDrag on cancel;
	// left nil by commitMoveDrag (Reset rebuilds the whole tree).
	dragHiddenCN *CanvasNode
	// dragFramesActive is true while drag-time padding frames are applied to
	// droppable containers (see applyDragFrames). savedFrameStyles holds each
	// inflated container's prior explicit style (possibly nil) so clearDragFrames
	// can restore it. Keyed by node ID.
	dragFramesActive bool
	savedFrameStyles map[string]*render.Style
	// savedSplitRatios holds the Ratio each Splitter carried before the drag
	// pinned it (see applyDragFrames). Keyed by node ID; only splitters that
	// were actually pinned appear.
	savedSplitRatios map[string]float64
	// savedWrapperMin holds every live wrapper's Hints.Min before the drag
	// inflated anything, so clearDragFrames can restore it. The inline
	// preview (and the inflated paddings) raise inner content minimums
	// mid-drag; CanvasNode.mirrorIntrinsicMin lifts those onto the wrapper
	// and only ever raises, so without a restore the wrapper keeps the
	// drag-time floor and the layout never shrinks back — an aborted drag
	// would leave bounds behind. Keyed by node ID.
	savedWrapperMin map[string]render.Size
	// dropExpandID is the Stepper node a palette drag is currently holding
	// open (see updateDropExpansion), or "" when no drop expansion is
	// active. savedDropExpandHints is that stepper wrapper's authored Hints,
	// restored when the drag leaves, drops, or moves on.
	dropExpandID         string
	savedDropExpandHints core.SizeHints
	autoIDSeq            int
	onSelect             func(string)
	onMutate             func()
	contextMenu          *inputs.Menu
	// fieldMenu is the floating per-column field picker opened from a
	// data-bound table's column kebab ("Show field…").
	fieldMenu *inputs.Menu
	// editorToolbar is the floating formatting bar bound to the selected
	// editable Editor node (editors.NewEditorToolbar — the same widget
	// files and wiki use). Design-time chrome only: it is never a
	// document child and never emits. editorToolbarNode names the node
	// it is bound to.
	editorToolbar     *editors.EditorToolbar
	editorToolbarNode string
	// editorEditNode names the node with an open in-place edit session,
	// if any. While set, refreshNodeWidget defers rebuilding that node
	// (a fresh editor would vaporize the caret and uncommitted
	// keystrokes); the commit replays the refresh. editorEditBaseline
	// is the design-doc clone the session's undo step restores.
	editorEditNode           string
	editorEditBaseline       *models.Document
	editorEditRefreshPending bool
	// resizeDrag is non-nil between OnMouseDown on a handle and OnMouseUp.
	resizeDrag *resizeDragState
	// movePressID is the CanvasNode the user is pressing. Set on any left
	// mouse-down on a non-root CanvasNode; cleared on mouse-up or when the
	// drag threshold is crossed and moveActive becomes true.
	movePressID string
	movePressAt render.Point // canvas-local position of the initial press
	moveActive  bool         // true once the 8 px drag threshold has been crossed
	// Edge-align gesture state (see updateEdgeDwell). While a move-drag dwells
	// against a vertical parent's left/right edge, edgeDwellSide records which
	// band (-1 left, +1 right, 0 none), edgeDwellFrames counts still frames the
	// Update tick accumulates toward arming, edgeDwellAnchor is the cursor pos
	// the current stillness window started at, edgeArmed flips true once the
	// dwell completes (release then commits the wrap), and edgeOrigIndex is the
	// dragged node's original slot in its parent so the preview ghost reopens
	// that row.
	edgeDwellSide   int
	edgeDwellFrames int
	edgeDwellAnchor render.Point
	edgeArmed       bool
	edgeOrigIndex   int
	nodeHovered     core.Publisher[string]
	mutated         core.Publisher[struct{}]
	// lastHoveredID tracks which node ID was published last so we only fire
	// nodeHovered when the hovered node actually changes.
	lastHoveredID string
	// lastClickedID is the deepest CanvasNode hit by the last click. Used by
	// selectFromClick to walk up the ancestor chain on repeat clicks: as long
	// as the user keeps clicking the same hit target, each call moves selection
	// one level up, even after selection has already moved off the leaf.
	lastClickedID string
	// pendingClickID is the hit target of the left press in flight, held until
	// the release says whether the gesture was a click (commit the ancestor
	// walk) or a drag / resize (discard it). Empty when no press is pending.
	pendingClickID string
	// dirty is true when the doc has changed since the last MarkSaved
	// (or since construction, if never saved). Flipped on by every
	// mutation that fires onMutate; cleared by MarkSaved.
	dirty bool

	// OnOpenSource opens the .glimmer.go source file for a project widget
	// (e.g. pages/workflow.glimmer.go for a Workflow node) in a new canvas
	// tab. Set by the host page after construction; nil means "no drill-in
	// available" — a double-click on a project widget is then a no-op.
	OnOpenSource func(path string)

	// LookupProjectWidgetPath returns the project-relative source path for a
	// named project-widget type (e.g. "Workflow" → "pages/workflow.glimmer.go").
	// Set by the host (designer_wiring) after construction; nil means no
	// drill-in source path is available and double-click is a no-op.
	LookupProjectWidgetPath func(typeName string) string

	// CellFieldOptions returns the bindable fields of the object a data-bound
	// table is bound to (its dataset's query), so the column kebab can offer a
	// "show field X" choice per column and filter cell types by the field's
	// type. Set by the host (designer_wiring) from the project schema; returns
	// nil for a node with no dataset, which leaves the table's columns as plain
	// authored columns with no field binding.
	CellFieldOptions func(nodeID string) []CellFieldOption

	// OpenBindingWizard opens the binding-configuration dialog for a bindable
	// node (Tree family, stamping Container, or ComboBox). Set by the host
	// (designer_wiring); reached through the right-click "Configure data…"
	// menu item — nil drops that item (no dead control). See canvas_binding.go.
	OpenBindingWizard func(nodeID string)

	// history backs Undo/Redo. Stores OpReplaceTree entries — each
	// captures the entire document snapshot. Mutations push the
	// pre-mutation snapshot (via pre-clone + RecordSnapshot on success,
	// or beginMutation where the mutation cannot fail); Undo/Redo
	// apply the popped Op which calls back into Canvas.Reset.
	history *undo.History
	// savedSnap is the last-saved document state. IsDirty compares the
	// live document against it (like the editor's baseline compare), so
	// undoing back to the saved state reads clean.
	savedSnap *models.Document
}

// History exposes the canvas's undo timeline. Tests use it to inspect
// undo depth; production code mutates the timeline through Undo() / Redo()
// and reads observable state via IsDirty().
func (c *Canvas) History() *undo.History { return c.history }

// Doc returns the document this canvas is editing.
func (c *Canvas) Doc() *models.Document { return c.doc }

// Registry returns the widget registry used to construct canvas nodes.
func (c *Canvas) Registry() *catalog.Registry { return c.registry }

// SetSelectedID selects the node with the given ID without firing onSelect.
// Intended for test setup; production code reaches the same state through
// user click events.
func (c *Canvas) SetSelectedID(id string) { c.selected = id }

// SelectNode selects the node with the given ID and fires the onSelect
// callback (the same path a mouse click takes). Exported for cross-package
// tests that need the full selection flow including inspector refresh.
func (c *Canvas) SelectNode(id string) { c.setSelected(id) }

// DriveMovePreview puts the canvas into the mid-move state for a headless
// render — it runs the same activateMoveDrag + moveDragOver the live
// press-and-drag gesture reaches once the threshold is crossed, given the node
// being moved and the cursor point (canvas-local). It leaves the move
// uncommitted so a caller can render the inline drop ghost. Tooling/tests only;
// the live app drives this through OnMouseDown/OnMouseMove and the dispatcher.
func (c *Canvas) DriveMovePreview(nodeID string, cursor render.Point) {
	c.movePressID = nodeID
	c.moveActive = true
	dispatch.CaptureMouse(c)
	c.activateMoveDrag(nodeID)
	c.moveDragOver(nodeID, cursor)
}

// SelectTabHeader installs the synthetic tab-header selection for the
// rail entry at idx of the TabView/SidebarTabs node parentID — the
// same selection installTabSelectionHook builds on a real click.
// Exposed so screenshot scaffolds and tests can stage the inspector
// pane without driving the mouse pipeline.
func (c *Canvas) SelectTabHeader(parentID string, idx int) {
	c.selectTabHeader(parentID, idx)
}

// NodeCount returns the number of live canvas nodes (root + all descendants).
// Exposed for tests that need to verify the node registry length.
func (c *Canvas) NodeCount() int { return len(c.nodes) }

// ApplyStyleToNode calls SetStyle on the live widget for nodeID. Used by the
// Style panel to push resolved style overrides for live preview.
func (c *Canvas) ApplyStyleToNode(nodeID string, s *render.Style) {
	for _, n := range c.nodes {
		if n.NodeID == nodeID {
			n.Widget.Base().SetStyle(s)
			return
		}
	}
}

// Instantiate creates a widget of typ with props under parentID at position
// index, wires it into the document and live tree, and returns its CanvasNode.
// Returns nil when typ is unregistered. Exported for cross-package tests.
func (c *Canvas) Instantiate(typ string, props map[string]interface{}, parentID string, index int) *CanvasNode {
	return c.instantiate(typ, props, parentID, index)
}

// DocOrderSiblings returns the live CanvasNodes that are doc-order children
// of parentID. Exported for cross-package tests.
func (c *Canvas) DocOrderSiblings(parentID string) []*CanvasNode {
	return c.docOrderSiblings(parentID)
}

// beginMutation captures the current document state so Undo can restore
// it. Called at the start of every mutating Canvas operation. Any in-
// progress redo history is discarded — the user has chosen a new
// branch. The optional label names the step for status/menu display
// (see OpReplaceTree.LabelText); omit it for the generic label.
func (c *Canvas) beginMutation(label ...string) {
	if c.history == nil {
		return
	}
	c.history.Push(&models.OpReplaceTree{
		Source:    c.doc,
		Snap:      c.doc.Clone(),
		Restore:   c.applySnapshot,
		LabelText: firstLabel(label),
	})
}

// RecordSnapshot pushes an undo entry whose pre-state is pre — used by
// callers that mutate the live document directly (the inspector edits
// node.Props in place) and want a single undo step for the edit. pre
// must be a snapshot taken before the mutation; the live document
// (c.doc) is read for the redo entry, so call this any time after the
// mutation has landed. No-op on a nil history or nil pre. The optional
// label names the step for status/menu display.
func (c *Canvas) RecordSnapshot(pre *models.Document, label ...string) {
	if c.history == nil || pre == nil {
		return
	}
	c.history.Push(&models.OpReplaceTree{
		Source:    c.doc,
		Snap:      pre,
		Restore:   c.applySnapshot,
		LabelText: firstLabel(label),
	})
}

// firstLabel returns the first non-empty label, or "" for the generic one.
func firstLabel(labels []string) string {
	for _, l := range labels {
		if l != "" {
			return l
		}
	}
	return ""
}

// applySnapshot is what OpReplaceTree.Apply calls — it installs snap
// as the live document and rebuilds the visible canvas tree. Dirty is
// recomputed against the saved baseline (not blindly set), so undoing
// back to the saved state reads clean.
func (c *Canvas) applySnapshot(snap *models.Document) {
	c.Reset(snap)
	c.dirty = !c.doc.Equal(c.savedSnap)
	if c.onMutate != nil {
		c.onMutate()
	}
	c.mutated.Publish(struct{}{})
}

// Undo reverts the canvas to the snapshot taken before the most recent
// mutation. Returns false when there's nothing to undo.
func (c *Canvas) Undo() bool { return !c.locked && c.history.Undo() }

// Redo re-applies the snapshot reverted by the most recent Undo call.
// Returns false when there's nothing to redo.
func (c *Canvas) Redo() bool { return !c.locked && c.history.Redo() }

// IsDirty reports whether the document differs from the last saved
// baseline (or the construction state). Undoing back to the saved
// snapshot reads clean without needing another save.
func (c *Canvas) IsDirty() bool { return c.dirty }

// MarkSaved records the current document as the saved baseline and
// clears the dirty bit. The host (Designer) calls this after a
// successful save so the tab indicator reflects the clean state.
// History is preserved: Undo past the save point flips dirty back on
// via applySnapshot's baseline compare.
func (c *Canvas) MarkSaved() {
	c.dirty = false
	c.savedSnap = c.doc.Clone()
}

// Reload shows doc, read anew from the canvas's file, as the saved state. The undo steps
// go: each holds a whole document from before, and would take back what others wrote. The
// selection stays if its node does.
func (c *Canvas) Reload(doc *models.Document) {
	keep := c.selected
	c.Reset(doc)
	c.history.Clear()
	c.MarkSaved()
	if c.SelectedNode() == nil {
		keep = ""
	}
	c.setSelected(keep)
	if c.onMutate != nil {
		c.onMutate()
	}
	c.mutated.Publish(struct{}{})
}

// FireMutate is the internal mutation hook: flips dirty, then invokes the
// host's onMutate callback. Use this instead of calling c.onMutate directly
// so the dirty bit stays in sync with mutations.
func (c *Canvas) FireMutate() {
	c.dirty = true
	if c.onMutate != nil {
		c.onMutate()
	}
	c.mutated.Publish(struct{}{})
}

// SubscribeMutated registers fn to run after any change to this canvas's
// document — a drop, a delete, a reparent, an undo. Returns a handle that
// unsubscribes fn.
//
// This exists alongside the single onMutate callback field because onMutate has
// exactly one owner (the Designer) and a second interested party would have to
// steal it. Anything that annotates the document rather than owning it — the
// review layer, say, which has to re-place its badges when a widget appears —
// belongs here.
func (c *Canvas) SubscribeMutated(fn func()) func() {
	return c.mutated.Subscribe(func(struct{}) { fn() })
}

func NewCanvas(reg *catalog.Registry, doc *models.Document, onSelect func(string), onMutate func()) *Canvas {
	c := &Canvas{
		BaseWidget: core.NewBaseWidget("canvas"),
		registry:   reg,
		doc:        doc,
		onSelect:   onSelect,
		onMutate:   onMutate,
	}
	c.SetSelf(c)
	c.Build()
	c.history = undo.New(c)
	c.savedSnap = doc.Clone()
	// Subscribe so the page can refresh menu enable/disable state on
	// Undo / Redo (in addition to the per-mutation onMutate path).
	c.history.SubscribeChanged(func() {
		if c.onMutate != nil {
			c.onMutate()
		}
	})
	// Propagate this page's history down the canvas widget subtree
	// so any future descendant glimmer widget can find it via
	// History() and bubble Ctrl+Z to it when its local history is
	// empty.
	c.SetHistory(c.history)
	// Clicking empty canvas clears selection — unless the click landed on
	// a resize handle of the selected node, in which case we start a drag
	// instead of deselecting.
	c.OnMouseDown = func(ev *core.MouseEvent) {
		if ev.Button != core.MouseButtonLeft || ev.Handled {
			return
		}
		if c.tryStartResize(ev) {
			c.discardClickSelection()
			ev.Handled = true
			return
		}
		c.selected = ""
		c.lastClickedID = ""
		c.discardClickSelection()
		if c.onSelect != nil {
			c.onSelect("")
		}
		c.Repaint()
	}
	c.OnMouseMove = func(ev *core.MouseMoveEvent) {
		if c.resizeDrag != nil {
			if !ev.Buttons.IsPressed(core.MouseButtonLeft) {
				c.finishResize()
				return
			}
			c.applyResizeDelta(ev.Pos)
			return
		}
		if c.movePressID != "" {
			if !ev.Buttons.IsPressed(core.MouseButtonLeft) {
				c.clearMoveDrag()
			} else if !c.moveActive {
				// One drag contract for both engines: the canvas move path
				// shares the controller's 8 px Chebyshev threshold
				// (dnd.PastThreshold), so a sloppy click never becomes a drag
				// in either engine.
				if dnd.PastThreshold(c.movePressAt, ev.Pos) {
					c.moveActive = true
					dispatch.CaptureMouse(c)
					c.activateMoveDrag(c.movePressID)
				}
			}
			if c.moveActive {
				c.moveDragOverAt(c.movePressID, ev.Pos, ev.When)
				ev.Handled = true
				return
			}
		}
		// Publish which canvas node (if any) is currently under the cursor.
		// Uses the single visibility rule so hover never lands on a hidden
		// page, a collapsed body, or a row scrolled outside its viewport.
		hovID := ""
		for i := len(c.nodes) - 1; i >= 0; i-- {
			if c.hittableForDrop(c.nodes[i], ev.Pos) {
				hovID = c.nodes[i].NodeID
				break
			}
		}
		if hovID != c.lastHoveredID {
			c.lastHoveredID = hovID
			c.nodeHovered.Publish(hovID)
		}
	}
	c.OnMouseUp = func(ev *core.MouseEvent) {
		if ev.Button != core.MouseButtonLeft {
			return
		}
		if c.resizeDrag != nil {
			c.finishResize()
			c.discardClickSelection()
			ev.Handled = true
			return
		}
		if c.moveActive {
			// The press became a drag, so it was never a click: the ancestor
			// walk must not advance, or releasing a move would leave the
			// selection one level up from the node the user just dragged.
			c.discardClickSelection()
			switch {
			case c.edgeArmed:
				// Dwell completed against an edge: commit the wrap instead of a move.
				c.commitEdgeAlign(c.movePressID)
			case c.edgeDwellSide != 0:
				// In the edge band but not yet armed — the user neither completed
				// the wrap nor aimed at a move target. Cancel cleanly (the node
				// returns to its original slot) rather than risk a stray move.
				c.clearMoveDrag()
			default:
				c.commitMoveDrag(ev.Pos)
			}
			ev.Handled = true
			return
		}
		c.movePressID = ""
		c.commitClickSelection()
	}
	// Right-clicking the canvas's own surface (the gutter outside the
	// root, or anywhere a CanvasNode didn't claim the event) opens root's
	// context menu. This is the escape hatch for selecting root when its
	// children cover the entire visible area — left-clicking children
	// would just hit the children even with selection cycling.
	c.OnContextMenu = func(ev *core.MouseEvent) {
		if ev.Handled {
			return
		}
		c.handleContextMenu(c.doc.Root.ID, ev.Pos)
		ev.Handled = true
	}
	// Per-frame tick (called by the window's updateWidgetTree). Drives the
	// edge-align dwell timer: a stationary cursor fires no mouse events, so
	// arming must accrue here rather than in OnMouseMove.
	c.OnUpdate = c.tickEdgeDwell
	// Esc cancels an in-flight canvas move and restores the node. The
	// dispatcher's Esc→Cancel path is controller-only, so the move path
	// (which bypasses the controller) owns its own Escape here.
	c.OnKeyDown = func(ev *core.KeyEvent) {
		if ev.Key == core.KeyEscape && !ev.Handled && c.moveActive {
			c.clearMoveDrag()
			ev.Handled = true
		}
	}
	// Materialize the initial doc root so instantiate() can nest inside it
	// immediately (Reset does this on subsequent doc loads).
	if cn := c.materializeNode(&c.doc.Root, ""); cn != nil {
		cn.Base().Hints.StretchH = 1
		cn.Base().Hints.StretchV = 1
	}
	c.ensureOverlay()
	c.applyPart()
	return c
}

// draggableAxes reports which dimensions of cn the parent layout will
// actually honor a Preferred-size change on. The "no dead controls" rule
// hides handles for axes that would silently no-op.
//
// The check is structural: parent layout type + child's stretch hints.
// We use the doc-side "layout" prop on the parent (mirroring
// parentLayoutVertical) rather than introspecting the live widget so we
// don't depend on a layout getter glimmer doesn't currently expose.
//
// Today every Container created via the catalog uses the layout's default
// CrossAlign (AlignStretch), and the canvas root is also a VerticalLayout
// with AlignStretch. That makes the rules:
//   - parent canvas root (Vertical, AlignStretch): root fills both axes —
//     neither axis is resizable.
//   - parent Container layout=Vertical (Cross=Stretch): W pinned (cross
//     stretch), H honored if !child.StretchV.
//   - parent Container layout=Horizontal: symmetric.
//   - parent Container layout=None: no layout — children get measured
//     size; both axes honored.
//
// Other layouts (e.g. Grid in the future) report (false, false). When we
// add them we extend this switch.
func (c *Canvas) draggableAxes(cn *CanvasNode) (w, h bool) {
	if cn == nil {
		return false, false
	}
	base := cn.Widget.Base()
	if base == nil {
		return false, false
	}
	stretchH := base.Hints.StretchH != 0
	stretchV := base.Hints.StretchV != 0
	if cn.ParentNodeID == "" {
		// Root fills the canvas on both axes (AlignStretch + forced StretchV=1
		// on the wrapper). Neither axis is resizable via drag.
		return false, false
	}
	parentDoc := c.doc.FindByID(cn.ParentNodeID)
	if parentDoc == nil {
		return false, false
	}
	layout, _ := parentDoc.Props["layout"].(string)
	switch layout {
	case "Horizontal":
		return !stretchH, false
	case "None", "Stack":
		return true, true
	case "Grid", "Wrap":
		if _, fit := parentDoc.Props["minCol"]; fit && layout == "Grid" {
			// An auto-fit grid's track decides the width (a child picks a
			// Span instead); only the height is the child's to resize.
			return false, true
		}
		// Grid and Wrap wrap children freely; treat like None so the
		// user can resize on both axes.
		return true, true
	default:
		// "Vertical" (catalog default) and missing/unknown values fall
		// through to the most common case so freshly-loaded docs without
		// an explicit layout prop behave like the catalog default.
		return false, !stretchV
	}
}

// handleSize is the side length (in px) of the bottom-right square handle
// and the long axis of the edge handles. The short axis of edge handles
// is half this so they read as "bars" not squares.
const handleSize = 10

// handleRectFor returns the rect to draw / hit-test for cn's resize
// handle, plus which edge the rect represents. The rect overhangs the
// node's bounds by half the handle size so the dispatcher's bounds-only
// hit-test routes the click to the canvas (not the child whose corner
// it covers).
func (c *Canvas) handleRectFor(cn *CanvasNode) (render.Rect, resizeEdge) {
	if cn == nil {
		return render.Rect{}, edgeNone
	}
	wOK, hOK := c.draggableAxes(cn)
	b := cn.Bounds()
	half := handleSize / 2
	switch {
	case wOK && hOK:
		return render.Rect{
			X: b.X + b.W - half,
			Y: b.Y + b.H - half,
			W: handleSize,
			H: handleSize,
		}, edgeSE
	case wOK:
		return render.Rect{
			X: b.X + b.W - half,
			Y: b.Y + b.H/2 - handleSize/2,
			W: handleSize,
			H: handleSize,
		}, edgeE
	case hOK:
		return render.Rect{
			X: b.X + b.W/2 - handleSize/2,
			Y: b.Y + b.H - half,
			W: handleSize,
			H: handleSize,
		}, edgeS
	}
	return render.Rect{}, edgeNone
}

// tryStartResize starts a corner / edge drag if the mouse-down landed on
// the selected node's handle. Returns true if a drag started (and the
// caller should treat the event as consumed).
func (c *Canvas) tryStartResize(ev *core.MouseEvent) bool {
	sel := c.SelectedCanvasNode()
	if sel == nil {
		return false
	}
	rect, edge := c.handleRectFor(sel)
	if edge == edgeNone || !rect.ContainsPoint(ev.Pos) {
		return false
	}
	base := sel.Widget.Base()
	if base == nil {
		return false
	}
	// Snapshot from the rendered bounds, not Hints.Preferred. A freshly-
	// dropped Container ships with Min=(160,80) and Preferred=(0,0); its
	// rendered size is 160×80 because the layout flooring to Min. Reading
	// from Preferred would start the drag at 0 and clamp every move back
	// up to Min, which feels frozen. Bounds always match what the user
	// just clicked, so deltas track the cursor naturally.
	b := sel.Bounds()
	c.resizeDrag = &resizeDragState{
		nodeID:     sel.NodeID,
		edge:       edge,
		startMouse: ev.Pos,
		startW:     b.W,
		startH:     b.H,
	}
	dispatch.CaptureMouse(c)
	return true
}

// applyResizeDelta computes new prefW/prefH from the current mouse
// position and writes them through to both the live widget's Hints and
// the doc node's Props["hints"] map (matching applyHintsProps' two-target
// shape so the inspector and the layout stay in sync without a rebuild).
func (c *Canvas) applyResizeDelta(pos render.Point) {
	d := c.resizeDrag
	if d == nil {
		return
	}
	cn := c.FindCanvasNode(d.nodeID)
	if cn == nil {
		return
	}
	base := cn.Widget.Base()
	doc := c.doc.FindByID(d.nodeID)
	if base == nil || doc == nil {
		return
	}
	dx := pos.X - d.startMouse.X
	dy := pos.Y - d.startMouse.Y

	// Capture the pre-drag snapshot on the first actual movement so a
	// press without movement pushes no undo entry. The single undo step
	// is recorded at finishResize once the final size is known.
	if d.pre == nil {
		d.pre = c.doc.Clone()
	}

	updateW := d.edge == edgeE || d.edge == edgeSE
	updateH := d.edge == edgeS || d.edge == edgeSE

	wrapperBase := cn.Base()
	// Dragging a resize handle pins the widget to a fixed size on the dragged
	// axis (Min == Max). A small floor avoids collapsing to zero.
	if updateW {
		newW := clampHint(d.startW+dx, 8, 0)
		base.Hints.Min.W, base.Hints.Max.W = newW, newW
		// Mirror onto the CanvasNode wrapper. The wrapper is the actual child
		// the parent layout sees — without this mirror, the size change only
		// lands on the inner widget and the parent layout's stretch/shrink
		// logic stays blind to it.
		wrapperBase.Hints.Min.W, wrapperBase.Hints.Max.W = newW, newW
		setHintsProp(doc, "fixedW", newW)
	}
	if updateH {
		newH := clampHint(d.startH+dy, 8, 0)
		base.Hints.Min.H, base.Hints.Max.H = newH, newH
		wrapperBase.Hints.Min.H, wrapperBase.Hints.Max.H = newH, newH
		setHintsProp(doc, "fixedH", newH)
	}
	c.relayout()
	c.Repaint()
}

// finishResize releases capture, fires onMutate exactly once for the drag,
// and clears drag state. Called from OnMouseUp and from OnMouseMove if the
// button was lost without a corresponding Up.
func (c *Canvas) finishResize() {
	if c.resizeDrag == nil {
		return
	}
	pre := c.resizeDrag.pre
	c.resizeDrag = nil
	// ReleaseMouseFor (not the pop-the-top ReleaseMouse) so the canvas's entry
	// is removed even if another capture stacked above it mid-drag — otherwise
	// the canvas stays captured and swallows every later click.
	dispatch.ReleaseMouseFor(c)
	// A press without movement captured no snapshot: nothing changed, so
	// record no undo step and flip no dirty bit.
	if pre == nil {
		return
	}
	c.RecordSnapshot(pre, "Resize widget")
	c.FireMutate()
}

// installMovePressHook sets cn.onPress so canvas-level mouse-move can detect
// drag threshold and initiate a move. Skipped for the root node (which fills
// the canvas and has no parent to move within).
func (c *Canvas) installMovePressHook(cn *CanvasNode) {
	// Root has no parent to move within; structural wrappers aren't draggable.
	if cn.ParentNodeID == "" || isStructuralID(cn.NodeID) {
		return
	}
	cn.onPress = func(nodeID string, localPos render.Point) {
		cnB := cn.Bounds()
		cB := c.Bounds()
		c.movePressID = c.moveSubject(nodeID)
		c.movePressAt = render.Point{X: localPos.X + cnB.X - cB.X, Y: localPos.Y + cnB.Y - cB.Y}
		c.moveActive = false
	}
}

// moveSubject picks which node a press begins a move of: the SELECTION when the
// press lands inside it, otherwise the node pressed.
//
// A container is usually covered by its own content, so "the deepest widget
// under the cursor" is almost never the container itself. A detail pane whose
// form fills it could only be picked up by the sliver of padding no child
// covers — and a drag aimed at that pane deposited the FORM in the target and
// left the empty pane sitting where it was. The user reads that as "this widget
// won't go there."
//
// Selecting the container first is how the designer already says "I mean this
// level" (repeat clicks walk up the ancestor chain), so a press inside the
// selection honours it. That only became coherent once a press stopped
// re-resolving the selection — see armClickSelection. Outside the selection the
// press still moves whatever it landed on, so a first drag needs no selecting
// click.
func (c *Canvas) moveSubject(pressedID string) string {
	sel := c.selected
	if sel == "" || sel == pressedID {
		return pressedID
	}
	// The root fills the canvas and has no parent to move within; structural
	// wrappers aren't draggable either. Both are the same exclusions
	// installMovePressHook makes.
	cn := c.FindCanvasNode(sel)
	if cn == nil || cn.ParentNodeID == "" || isStructuralID(sel) {
		return pressedID
	}
	if !c.isAncestor(sel, c.nearestSelectable(pressedID)) {
		return pressedID
	}
	return sel
}

// moveDragOver updates the drop-ghost state while a canvas-move drag is in
// flight. Driven by the canvas-level press/move tracking (OnMouseMove after
// the drag threshold). pos is canvas-local. The event clock comes from
// wall time; moveDragOverAt takes it explicitly for deterministic tests.
func (c *Canvas) moveDragOver(nodeID string, pos render.Point) {
	c.moveDragOverAt(nodeID, pos, time.Now())
}

// moveDragOverAt is moveDragOver with the move's event time threaded
// through, so drag-hover dwell (tab auto-switch) can be driven with
// synthetic times in tests. The live OnMouseMove path passes ev.When.
func (c *Canvas) moveDragOverAt(nodeID string, pos render.Point, when time.Time) {
	// A canvas-move drag bypasses the DragController (the press lands on a
	// CanvasNode, never arming a DragSource), so the controller's
	// hover-observer fan-out never runs for it. Notify observers here so a
	// TabView header under a move-drag auto-switches exactly like one
	// under a palette drag. Runs before the edge-dwell check: the two
	// gestures are orthogonal, and a header inside an edge band should
	// still open its tab.
	c.notifyDragHoverObservers(pos, when)
	// Edge-align dwell owns the interaction while the cursor is in a vertical
	// parent's left/right band; normal move-reorder is suppressed there.
	if c.updateEdgeDwell(nodeID, pos) {
		return
	}
	// Drop target is the innermost droppable container under the cursor; the
	// dragged node is excluded so the move's destination index is in
	// post-removal space. No edge escape — parent padding frames (applied for
	// the duration of the drag) make each nesting level a hittable region.
	target, idx := c.resolveDrop(pos, nodeID)
	if target == nodeID || canvasMoveNodeInSubtree(c.doc, nodeID, target) {
		if c.dropMoveID != "" {
			if c.dragGhost != nil {
				c.removeGhostFromLayout()
				c.relayout()
			}
			c.dropMoveID = ""
			c.dropGhost = render.Rect{}
			c.Repaint()
		}
		return
	}
	if target != c.dropTarget || idx != c.dropIndex || nodeID != c.dropMoveID {
		if dnd.Trace != nil {
			dnd.Trace("canvas move target " + c.dropTarget + " -> " + target)
		}
		c.dropTarget = target
		c.dropIndex = idx
		c.dropMoveID = nodeID
		if c.dragGhost != nil {
			c.removeGhostFromLayout()
			c.insertGhostAt(target, idx)
			c.relayout()
		}
		if c.dragGhost != nil && c.dragGhostParentID != "" {
			// Inline ghost is live in the layout — it is the cue.
			c.dropGhost = render.Rect{}
		} else {
			// No live host for the inline ghost. The move drag handed the
			// dragged widget itself to the ghost, so parking it at the slot
			// rect is what keeps that widget on screen instead of vanishing
			// for the rest of the gesture.
			c.dropGhost, _ = c.computeMoveGhost(nodeID, c.ghostParentOrRoot(target), idx)
			c.parkGhostAtDropRect()
		}
		c.Repaint()
	}
}

// notifyDragHoverObservers fans a canvas-move drag's cursor position out to
// every dnd.DragHoverObserver on the hit chain (a TabView header switching
// its tab on dwell), mirroring what the DragController does for palette
// drags. pos is in the same space as the live widget bounds, so a plain
// subtree hit-test resolves the chain. Payload-agnostic by design: the
// canvas never names the moved type, it just reports where the cursor is.
func (c *Canvas) notifyDragHoverObservers(pos render.Point, when time.Time) {
	for w := dispatch.HitTest(c, pos); w != nil; w = w.Parent() {
		if ho, ok := w.(dnd.DragHoverObserver); ok {
			ho.OnDragHover(pos, "", when)
		}
	}
}

// commitMoveDrag finishes a canvas-level move drag at pos (canvas-local).
func (c *Canvas) commitMoveDrag(pos render.Point) {
	nodeID := c.movePressID
	newParentID := c.dropTarget
	if newParentID == "" {
		newParentID = c.doc.Root.ID
	}
	hasDrop := c.dropMoveID != ""
	// Land exactly where the inline preview showed: dropIndex came straight from
	// resolveDrop (no edge escape to reconcile), so trust it.
	newIndex := c.dropIndex
	if dnd.Trace != nil {
		dnd.Trace("canvas move commit " + nodeID + " -> " + newParentID)
	}
	if hasDrop && nodeID != "" && newParentID == c.moveOrigParent && newIndex == c.edgeOrigIndex {
		// Home-slot no-op: a press that barely crossed the threshold
		// resolved back to the node's own slot (dropIndex is post-removal
		// space, so equality IS home). Cancel instead of committing —
		// otherwise every jitter-click records a "Move widget" undo step,
		// rebuilds the tree, and reflows the diagram around a gesture
		// that changed nothing. clearMoveDrag restores the hidden node;
		// the ghost never became a document fact.
		c.clearMoveDrag()
		return
	}
	// Remove the ghost without restoring the hidden node: moveNode calls
	// Reset, which rebuilds the whole widget tree from the document.
	if c.dragGhost != nil {
		c.removeGhostFromLayout()
		c.dragGhost = nil
	}
	// The hidden node is discarded by the rebuild, not restored, so unmount
	// it now: DetachChild in activateMoveDrag deliberately left it mounted for
	// the cancel path.
	c.discardHiddenMoveNode()
	c.clearMoveDrag()
	if nodeID == "" || !hasDrop {
		return
	}
	// Clone pre-state before the fallible move; record the undo step only
	// on success so a rejected move pushes no entry.
	pre := c.doc.Clone()
	if !c.moveNode(nodeID, newParentID, newIndex) {
		return
	}
	c.RecordSnapshot(pre, "Move widget")
	c.FireMutate()
}

// discardHiddenMoveNode unmounts the node detached for an in-flight move when
// the drag commits and the rebuild will discard it instead of reattaching it.
func (c *Canvas) discardHiddenMoveNode() {
	if hidden := c.dragHiddenCN; hidden != nil {
		core.FireUnmount(hidden)
		hidden.Widget.SetParent(nil)
	}
	c.dragHiddenCN = nil
}

// clearMoveDrag cancels any in-flight canvas-level move drag and repaints
// if the ghost needs clearing. When dragHiddenCN is non-nil (cancel path),
// the hidden node is re-inserted at its original doc-order position and the
// layout is refreshed. commitMoveDrag clears dragHiddenCN before calling
// here so Reset handles the rebuild instead.
func (c *Canvas) clearMoveDrag() {
	wasActive := c.moveActive || c.dropMoveID != ""
	c.movePressID = ""
	c.moveActive = false
	c.moveOrigParent = ""
	c.discardClickSelection()
	c.edgeDwellSide = 0
	c.edgeDwellFrames = 0
	c.edgeArmed = false
	dispatch.ReleaseMouseFor(c)
	c.clearDragFrames()
	if c.dragGhost != nil {
		c.removeGhostFromLayout()
		c.dragGhost = nil
	}
	if c.dragHiddenCN != nil {
		cn := c.dragHiddenCN
		c.dragHiddenCN = nil
		// activateMoveDrag reparented cn.Widget to the (now-discarded) ghost so
		// it could render at the drop location; give it back to its CanvasNode
		// before re-inserting, or upward repaint/hit-test traversal would climb
		// into a detached ghost.
		cn.Widget.SetParent(cn)
		if pw := c.liveParentWidget(cn.ParentNodeID); pw != nil {
			siblings := c.docOrderSiblings(cn.ParentNodeID)
			origIdx := len(siblings) // append fallback
			for i, s := range siblings {
				if s.NodeID == cn.NodeID {
					origIdx = i
					break
				}
			}
			pw.InsertChild(cn, origIdx)
		}
		c.relayout()
	}
	needRepaint := c.dropMoveID != "" || c.dropGhost != (render.Rect{})
	c.dropMoveID = ""
	c.dropTarget = ""
	c.dropIndex = 0
	c.dropGhost = render.Rect{}
	if wasActive && dnd.Trace != nil {
		dnd.Trace("canvas move cancel")
	}
	if needRepaint {
		c.Repaint()
	}
}

// liveParentWidget returns the BaseWidget that directly holds the children of
// the container identified by parentNodeID in the live widget tree. For the
// root node this is the root CanvasNode's Widget.Base(); for any other
// container it is parentCN.Widget.Base(). Returns nil when the node is not
// found or its Widget has no BaseWidget.
func (c *Canvas) liveParentWidget(parentNodeID string) *core.BaseWidget {
	cn := c.FindCanvasNode(parentNodeID)
	if cn == nil {
		return nil
	}
	return cn.Widget.Base()
}

// ghostParentOrRoot maps an empty drop target to the root node ID. An empty
// target means "the drop lands in the root" (the cursor is over empty canvas
// outside any container), so the drop-slot preview is computed against the
// root container's bounds rather than the bare canvas.
func (c *Canvas) ghostParentOrRoot(target string) string {
	if target == "" {
		return c.doc.Root.ID
	}
	return target
}

// indexedChildInserter is a container that can place a child at a given slot.
// Every widget embedding BaseWidget satisfies it through promotion; a slot
// container (Splitter) overrides it to map the index onto its own fields.
type indexedChildInserter interface {
	InsertChild(w core.Widget, index int)
}

// ghostHostWidget returns the live widget that should hold the inline drop
// preview for parentID. Child management goes through the widget itself, not
// its BaseWidget: a slot container keeps its children in its own fields, so a
// BaseWidget-level insert would park the ghost in a list the widget's
// Children / Layout / Draw never read.
func (c *Canvas) ghostHostWidget(parentID string) core.Widget {
	cn := c.FindCanvasNode(parentID)
	if cn == nil {
		return nil
	}
	return cn.Widget
}

// detachGhost pulls g out of host's BaseWidget child list without unmounting
// it: the ghost is re-inserted under the next target while a drag moves.
func detachGhost(host core.Widget, g core.Widget) {
	if b := host.Base(); b != nil {
		b.DetachChild(g)
	}
}

// rewrapSlotGhost clears a ghost from a slot host (core.ChildHost keeps its
// children in its own fields and exposes only terminal RemoveChild, not a
// detach) and wraps its preview in a fresh ghost. The removed wrapper is
// discarded, never reattached.
func (c *Canvas) rewrapSlotGhost(host core.Widget, old *dragGhostWidget) *dragGhostWidget {
	host.RemoveChild(old)
	if old == nil {
		return nil
	}
	fresh := &dragGhostWidget{
		BaseWidget: core.NewBaseWidget("canvas_drag_ghost"),
		fixedW:     old.fixedW,
		fixedH:     old.fixedH,
		preview:    old.preview,
		edgeSide:   old.edgeSide,
		edgeChildW: old.edgeChildW,
	}
	if old.preview != nil {
		old.preview.SetParent(fresh)
	}
	if base := old.Base(); base != nil {
		fresh.Base().Hints = base.Hints
	}
	return fresh
}

// ghostIsLive reports whether host actually renders g: it must be reachable
// from the host's own children AND have picked up real bounds from the layout
// pass. Membership alone isn't enough - a container can accept a child and
// still never lay it out.
//
// The walk descends through the host's internal chrome, because a container can
// route an added child into a widget of its own (a Dialog parks the body's
// children in an internal body host, so the ghost lands as a grandchild). It
// stops at a nested CanvasNode: that is another design node's subtree, not this
// host's internals, and a ghost found there belongs to a different drop target.
func ghostIsLive(host core.Widget, g core.Widget) bool {
	for _, k := range host.Children() {
		if k == g {
			b := g.Bounds()
			return b.W > 0 && b.H > 0
		}
		if _, nested := k.(*CanvasNode); nested {
			continue
		}
		if ghostIsLive(k, g) {
			return true
		}
	}
	return false
}

// removeGhostFromLayout removes dragGhost from its current live-layout parent.
// No-op when dragGhost is nil or not currently inserted.
func (c *Canvas) removeGhostFromLayout() {
	if c.dragGhost == nil || c.dragGhostParentID == "" {
		return
	}
	if host := c.ghostHostWidget(c.dragGhostParentID); host != nil {
		detachGhost(host, c.dragGhost)
		if c.dragGhost.Parent() != nil {
			c.dragGhost = c.rewrapSlotGhost(host, c.dragGhost)
		}
	}
	c.dragGhostParentID = ""
}

// parkGhostAtDropRect lays the (unhosted) drag ghost out over the computed drop
// slot so Draw can paint it floating there. Used when no container in the live
// tree will render the preview for us; the ghost stays out of the widget tree,
// so nothing else lays it out or hit-tests it.
func (c *Canvas) parkGhostAtDropRect() {
	if c.dragGhost == nil || c.dropGhost.IsEmpty() {
		return
	}
	c.dragGhost.Layout(c.dropGhost)
}

// insertGhostAt inserts dragGhost as a child of the container identified by
// parentID at liveIndex in the live layout, then verifies the host really
// renders it - laying the canvas out so the ghost's bounds are the proof.
// liveIndex is relative to the live tree (not the doc, which may include the
// hidden dragged node).
//
// dragGhostParentID is set only for a preview that is genuinely on screen. That
// is the contract the drag cues depend on: OnDragOver reads it to choose
// between the inline preview, the dropGhost outline, and the cursor-following
// ghost, so a host that silently swallows the ghost must leave it empty or the
// drag ends up showing nothing at all.
func (c *Canvas) insertGhostAt(parentID string, liveIndex int) {
	if c.dragGhost == nil {
		return
	}
	host := c.ghostHostWidget(parentID)
	if host == nil {
		return
	}
	// Same placement the drop will use, so the preview is where the widget lands
	// — including the slot, for a host that honors one.
	insertLiveChild(host, c.dragGhost, liveIndex)
	c.relayout()
	if !ghostIsLive(host, c.dragGhost) {
		// The host took the ghost but never gave it bounds. Hand the drag back
		// its floating fallback rather than leaving an invisible child in the
		// tree.
		detachGhost(host, c.dragGhost)
		if c.dragGhost.Parent() != nil {
			c.dragGhost = c.rewrapSlotGhost(host, c.dragGhost)
		}
		return
	}
	c.dragGhostParentID = parentID
}

// activateMoveDrag removes the dragged node from the live layout and creates
// the inline ghost widget sized to match it. Called once when the 8 px drag
// threshold is first crossed; the ghost is positioned by the first
// moveDragOver call that follows.
func (c *Canvas) activateMoveDrag(nodeID string) {
	c.moveOrigParent = ""
	cn := c.FindCanvasNode(nodeID)
	if cn == nil {
		return
	}
	if dnd.Trace != nil {
		dnd.Trace("canvas move activate " + nodeID)
	}
	b := cn.Bounds()
	w, h := b.W, b.H
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 32
	}
	// Record the node's original slot before removal so the edge-align preview
	// can reopen that row, and reset any stale dwell state from a prior drag.
	c.edgeOrigIndex = c.liveSiblingIndex(cn)
	c.moveOrigParent = cn.ParentNodeID
	c.edgeDwellSide = 0
	c.edgeDwellFrames = 0
	c.edgeArmed = false
	if pw := c.liveParentWidget(cn.ParentNodeID); pw != nil {
		pw.DetachChild(cn)
	}
	c.dragHiddenCN = cn
	// Render the moved widget itself at the drop location — the way a palette
	// drop renders its preview — so the drop ghost shows the actual widget
	// landing, not a blank rect. cn.Widget was just removed from its live
	// parent, so it renders only here; clearMoveDrag restores its parent on
	// cancel. fixedW/H remain a size floor if it measures to nothing.
	g := newDragGhostWidget(w, h)
	g.preview = cn.Widget
	cn.Widget.SetParent(g)
	if base := cn.Widget.Base(); base != nil {
		g.Base().Hints = base.Hints
	}
	c.dragGhost = g
	// Expose drop frames for the move, same as a palette drag's OnDragEnter.
	c.applyDragFrames()
}

// liveSiblingIndex returns cn's index among its parent's live children in
// document order, or the append position if not found.
func (c *Canvas) liveSiblingIndex(cn *CanvasNode) int {
	siblings := c.docOrderSiblings(cn.ParentNodeID)
	for i, s := range siblings {
		if s.NodeID == cn.NodeID {
			return i
		}
	}
	return len(siblings)
}

// updateEdgeDwell advances the edge-align dwell gesture for the in-flight move
// of nodeID at cursor pos. It returns true when the cursor sits in a left/right
// edge band of the dragged node's (vertical) parent — in which case the caller
// suppresses ordinary move-reorder handling. Arming itself happens in
// tickEdgeDwell, because a stationary cursor produces no move events. Returns
// false when the gesture does not apply, so the caller falls through to normal
// move handling.
func (c *Canvas) updateEdgeDwell(nodeID string, pos render.Point) bool {
	side := c.edgeZoneSide(nodeID, pos)
	if side == 0 {
		if c.edgeDwellSide != 0 {
			c.clearEdgeDwell()
		}
		return false
	}
	switch {
	case side != c.edgeDwellSide:
		// Entered a band (or switched sides): start a fresh dwell window and
		// park the ghost in the node's original row so nothing reflows.
		c.edgeDwellSide = side
		c.edgeDwellAnchor = pos
		c.edgeDwellFrames = 0
		c.edgeArmed = false
		c.parkGhostAtOrigin()
	case !c.edgeArmed && manhattanDist(pos, c.edgeDwellAnchor) > edgeAlignJitterPx:
		// Real movement while still arming restarts the stillness window; once
		// armed, sliding within the same band keeps it armed.
		c.edgeDwellAnchor = pos
		c.edgeDwellFrames = 0
	}
	c.Repaint()
	return true
}

// edgeZoneSide reports which edge band of nodeID's parent the cursor occupies:
// -1 left, +1 right, 0 none. Only vertical, cross-stretching parents qualify
// (see parentAllowsEdgeAlign), and the cursor must lie inside the parent bounds.
func (c *Canvas) edgeZoneSide(nodeID string, pos render.Point) int {
	parentID := canvasDocFindParentID(&c.doc.Root, nodeID)
	if !c.parentAllowsEdgeAlign(parentID) {
		return 0
	}
	pid := parentID
	if pid == "" {
		pid = c.doc.Root.ID
	}
	pcn := c.FindCanvasNode(pid)
	if pcn == nil {
		return 0
	}
	pb := pcn.Bounds()
	if pb.W <= 0 || !pb.ContainsPoint(pos) {
		return 0
	}
	// The gesture pins the node to an edge of its OWN parent, so it only applies
	// while the cursor is still aiming at that parent. A container that reaches
	// the parent's edge - a stretched sibling, a full-width Splitter's pane -
	// otherwise has its whole edge strip eaten by the band, and a drop aimed
	// squarely inside it silently becomes an edge-align wrap.
	if target, _ := c.resolveDrop(pos, nodeID); target != pid {
		return 0
	}
	zone := edgeAlignZonePx
	if lim := pb.W / 3; zone > lim {
		zone = lim
	}
	if zone < 1 {
		return 0
	}
	switch {
	case pos.X <= pb.X+zone:
		return -1
	case pos.X >= pb.Right()-zone:
		return 1
	}
	return 0
}

// parentAllowsEdgeAlign reports whether a container lays its children out
// vertically with cross-axis stretch — the only case where wrapping a child in
// a HorizontalLayout + Spacer to pin it to an edge is meaningful. The canvas
// root qualifies; a Container qualifies unless its layout is Horizontal, Wrap,
// Grid, or None (missing layout is the catalog default, Vertical).
func (c *Canvas) parentAllowsEdgeAlign(parentID string) bool {
	if parentID == "" || parentID == c.doc.Root.ID {
		return true
	}
	p := c.doc.FindByID(parentID)
	if p == nil {
		return false
	}
	switch v, _ := p.Props["layout"].(string); v {
	case "Horizontal", "Wrap", "Grid", "None", "Stack":
		return false
	}
	return true
}

// parkGhostAtOrigin moves the drag ghost (plain mode) into the dragged node's
// original row and clears any normal-move landing cue, so the row holds still
// while the dwell accrues.
func (c *Canvas) parkGhostAtOrigin() {
	c.dropMoveID = ""
	c.dropTarget = ""
	c.dropIndex = 0
	c.dropGhost = render.Rect{}
	if c.dragGhost == nil {
		return
	}
	c.dragGhost.edgeSide = 0
	c.removeGhostFromLayout()
	c.insertGhostAt(canvasDocFindParentID(&c.doc.Root, c.movePressID), c.edgeOrigIndex)
	c.relayout()
}

// armEdgeAlign flips the parked ghost into edge-align preview mode once the
// dwell completes; release then commits the wrap.
func (c *Canvas) armEdgeAlign() {
	c.edgeArmed = true
	if c.dragGhost != nil {
		c.dragGhost.edgeSide = c.edgeDwellSide
		c.dragGhost.edgeChildW = c.dragGhost.fixedW
	}
	c.Repaint()
}

// clearEdgeDwell abandons the edge-align gesture (the cursor left the bands),
// dropping the parked ghost so normal move handling resumes on the next frame.
func (c *Canvas) clearEdgeDwell() {
	c.edgeDwellSide = 0
	c.edgeDwellFrames = 0
	c.edgeArmed = false
	if c.dragGhost != nil {
		c.dragGhost.edgeSide = 0
		c.removeGhostFromLayout()
		c.relayout()
	}
	c.Repaint()
}

// tickEdgeDwell is the per-frame dwell accumulator (wired to OnUpdate). While a
// move-drag rests in an edge band, still frames accrue until the gesture arms;
// cursor movement resets the count in updateEdgeDwell.
func (c *Canvas) tickEdgeDwell() {
	if !c.moveActive || c.edgeDwellSide == 0 || c.edgeArmed {
		return
	}
	c.edgeDwellFrames++
	if c.edgeDwellFrames >= edgeAlignDwellFrames {
		c.armEdgeAlign()
	}
}

// commitEdgeAlign finishes an armed edge-align gesture: it tears down the drag
// (mirroring commitMoveDrag) and wraps nodeID in a HorizontalLayout + Spacer.
func (c *Canvas) commitEdgeAlign(nodeID string) {
	side := c.edgeDwellSide
	if c.dragGhost != nil {
		c.removeGhostFromLayout()
		c.dragGhost = nil
	}
	c.discardHiddenMoveNode() // wrapNodeEdgeAlign → Reset rebuilds the tree
	c.clearMoveDrag()
	if nodeID == "" || side == 0 {
		return
	}
	pre := c.doc.Clone()
	if !c.wrapNodeEdgeAlign(nodeID, side) {
		return
	}
	c.RecordSnapshot(pre, "Align widget")
	c.FireMutate()
}

// wrapNodeEdgeAlign replaces nodeID with a Horizontal-layout Container holding
// the node pinned to one edge (side < 0 left, > 0 right) and a Spacer claiming
// the rest of the row, so the node aligns to that edge of its vertical parent.
// Returns false when the node can't be wrapped.
func (c *Canvas) wrapNodeEdgeAlign(nodeID string, side int) bool {
	if nodeID == c.doc.Root.ID {
		return false
	}
	parentID := canvasDocFindParentID(&c.doc.Root, nodeID)
	parent := &c.doc.Root
	if parentID != "" && parentID != c.doc.Root.ID {
		parent = c.doc.FindByID(parentID)
	}
	if parent == nil {
		return false
	}
	idx := -1
	for i := range parent.Children {
		if parent.Children[i].ID == nodeID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	// Deep-copy the subtree before RemoveByID frees it (mirrors moveNode).
	snapshot := c.doc.Clone()
	nodeCopyPtr := snapshot.FindByID(nodeID)
	if nodeCopyPtr == nil {
		return false
	}
	nodeCopy := *nodeCopyPtr

	spacer := models.NodeJSON{Type: "Spacer", ID: c.nextID("Spacer"), Props: map[string]interface{}{}}
	children := []models.NodeJSON{spacer, nodeCopy} // pin right: spring on the left
	if side < 0 {                                   // pin left: spring on the right
		children = []models.NodeJSON{nodeCopy, spacer}
	}
	wrapper := models.NodeJSON{
		Type:     "Container",
		ID:       c.nextID("Container"),
		Props:    map[string]interface{}{"layout": "Horizontal"},
		Children: children,
	}
	c.doc.RemoveByID(nodeID)
	if !c.doc.InsertChild(parentID, idx, wrapper) {
		return false
	}
	c.Reset(c.doc)
	if c.doc.FindByID(nodeID) != nil {
		c.setSelected(nodeID)
	}
	return true
}

// manhattanDist is the L1 distance between two canvas points.
func manhattanDist(a, b render.Point) int {
	dx := a.X - b.X
	if dx < 0 {
		dx = -dx
	}
	dy := a.Y - b.Y
	if dy < 0 {
		dy = -dy
	}
	return dx + dy
}

// clampHint clamps v to [max(1, lo), hi] where lo/hi being 0 means "no
// bound on that side" (matching the SizeHints zero-as-unset convention
// used by hintIntField and applyHintsProps).
func clampHint(v, lo, hi int) int {
	floor := 1
	if lo > floor {
		floor = lo
	}
	if v < floor {
		v = floor
	}
	if hi > 0 && v > hi {
		v = hi
	}
	return v
}

// setHintsProp writes a hints sub-key on doc.Props, creating the parent
// maps lazily. Mirrors getHintsMap from inspector.go but takes the value
// directly and treats writes as authoritative (not delete-on-zero,
// because the drag never produces zero — clampHint floors at 1).
func setHintsProp(doc *models.NodeJSON, key string, value int) {
	if doc.Props == nil {
		doc.Props = map[string]interface{}{}
	}
	hm, _ := doc.Props[hintsKey].(map[string]interface{})
	if hm == nil {
		hm = map[string]interface{}{}
		doc.Props[hintsKey] = hm
	}
	hm[key] = value
}

// AcceptedTypes (DropTarget): palette drops and file-explorer drops.
// Canvas-node moves do not go through the drag controller — they're handled
// entirely by the canvas-level press/move/release path
// (movePressID → moveDragOver → commitMoveDrag).
func (c *Canvas) AcceptedTypes() []string { return []string{PaletteMime, FileDropMime} }

// Canvas is a full DropTarget: the compile-time proof keeps a method rename
// from silently dropping it out of the dnd contract (see dnd-contract).
var _ dnd.DropTarget = (*Canvas)(nil)

// resolveDropType maps a drag payload to the widget type to instantiate.
// Palette drags already carry the type as a string. File-explorer drags
// carry []files.FileEntry; a single .glimmer.go file resolves to its
// receiver type (e.g. "login_form.glimmer.go" → "LoginForm") when the
// registry knows it. Anything else reports ok=false so the caller rejects
// the drop.
func (c *Canvas) resolveDropType(payload any) (string, bool) {
	if typ, ok := payload.(string); ok {
		if typ == "" || c.registry.Get(typ) == nil {
			return "", false
		}
		return typ, true
	}
	entries, ok := payload.([]files.FileEntry)
	if !ok || len(entries) != 1 {
		return "", false
	}
	e := entries[0]
	if e.IsDir || !strings.HasSuffix(e.Path, ".glimmer.go") {
		return "", false
	}
	if base := filepath.Base(e.Path); base == ".glimmer.go" || base == "" {
		return "", false
	}
	typ := models.DeriveReceiverTypeName(e.Path)
	if typ == "" || typ == "Root" || c.registry.Get(typ) == nil {
		return "", false
	}
	return typ, true
}

// OnDragEnter applies the drag-time padding frames so containers expose their
// drop frames before the first OnDragOver resolves a target. Also called (with
// a nil event) by the heatmap tool so its figures reflect the mid-drag layout.
func (c *Canvas) OnDragEnter(_ *core.DragEvent) { c.applyDragFrames() }

// OnDragOver accepts the drop and highlights any Container node the cursor
// is over so the user can see where the widget will be nested. It also
// computes a "ghost" rect — an outline of the size the dropped widget
// would occupy if released here — so the user gets a physical preview
// instead of a single pin-prick.
func (c *Canvas) OnDragOver(ev *core.DragEvent) {
	typ, ok := c.resolveDropType(ev.Payload)
	if !ok {
		ev.Accept = false
		if c.dragGhost != nil {
			c.removeGhostFromLayout()
			c.dragGhost = nil
			c.dropGhost = render.Rect{}
			c.relayout()
			c.Repaint()
		}
		return
	}
	ev.Accept = true
	// Innermost droppable container under the cursor, then the midpoint slot
	// within it. No edge escape — parent padding frames (applied for the
	// duration of the drag) make each nesting level a hittable region, so the
	// plain geometric hit-test resolves which level the drop lands in.
	target, idx := c.resolveDrop(ev.Pos, "")
	if target != c.dropTarget || typ != c.dropType || idx != c.dropIndex {
		typeChanged := typ != c.dropType
		c.dropTarget = target
		c.dropType = typ
		c.dropIndex = idx
		// Insert (or move) an inline placeholder so the existing siblings
		// physically shift to make room — matching the canvas-move drag's
		// behavior. The placeholder hosts a freshly-constructed instance
		// of typ so the user sees the actual widget rendered in place,
		// tinted to mark it as the in-progress drop. The static dropGhost
		// rect is left empty: the inline ghost is the destination preview.
		c.removeGhostFromLayout()
		if c.dragGhost == nil || typeChanged {
			preview := c.buildPreviewWidget(typ)
			if preview == nil {
				c.dragGhost = nil
				c.dropGhost = render.Rect{}
				c.Repaint()
				return
			}
			c.dragGhost = newDragGhostWithPreview(preview)
		}
		// Open a starved stepper step to fit the preview before placing it,
		// so the drop target is the roomy step rather than a floor strip the
		// cursor escapes with a ±15px move. updateDropExpansion is a no-op
		// outside steppers and in roomy ones; insertGhostAt's relayout below
		// picks the room up.
		c.updateDropExpansion(target, typ)
		c.insertGhostAt(target, idx)
		c.relayout()
		if c.dragGhostParentID != "" {
			// Inline preview is live in the layout — it is the cue.
			c.dropGhost = render.Rect{}
		} else {
			// No live host to hold the preview (the cursor is over empty canvas
			// outside any container, or the target container arranges children
			// itself and never rendered the ghost). Fall back to the slot rect
			// and park the preview there — Draw paints it floating at the
			// landing spot, so the user still sees the widget, not a bare
			// outline.
			c.dropGhost, _ = c.computeDropGhost(c.ghostParentOrRoot(target), typ, idx)
			c.parkGhostAtDropRect()
		}
		c.Repaint()
	}
	// Tell the DragController whether an inline preview is currently
	// in the live layout — when it is, the controller suppresses the
	// cursor-following ghost so the user only sees one affordance. The
	// preview lives in the layout iff insertGhostAt actually placed
	// the dragGhost into a live parent (dragGhostParentID is set on
	// successful insert, cleared by removeGhostFromLayout).
	ev.PreviewPainted = c.dragGhost != nil && c.dragGhostParentID != ""
}

func (c *Canvas) OnDragLeave(_ *core.DragEvent) {
	if c.dropMoveID != "" {
		// Canvas-move drag left the canvas without dropping: restore the
		// hidden node so the layout isn't left with a missing widget.
		c.clearMoveDrag()
		return
	}
	if c.dropTarget != "" || c.dropType != "" {
		c.dropTarget = ""
		c.dropType = ""
		c.dropIndex = 0
		c.dropGhost = render.Rect{}
		// Palette-drop inline ghost: remove and reflow so the existing
		// siblings collapse back to their pre-drag positions.
		if c.dragGhost != nil {
			c.removeGhostFromLayout()
			c.dragGhost = nil
			c.relayout()
		}
		c.clearDragFrames()
		c.Repaint()
		return
	}
	c.clearDragFrames()
}

// docOrderSiblings returns the CanvasNodes that are direct children of
// parentID, in document order. Used for both insertion-index detection
// and ghost positioning so the visual hint matches the eventual layout.
func (c *Canvas) docOrderSiblings(parentID string) []*CanvasNode {
	var parent *models.NodeJSON
	if parentID == "" || parentID == c.doc.Root.ID {
		parent = &c.doc.Root
	} else {
		parent = c.doc.FindByID(parentID)
	}
	if parent == nil {
		return nil
	}
	out := make([]*CanvasNode, 0, len(parent.Children))
	for i := range parent.Children {
		if cn := c.FindCanvasNode(parent.Children[i].ID); cn != nil {
			out = append(out, cn)
		}
	}
	return out
}

// docOrderSiblingsExcluding is docOrderSiblings with one node filtered out —
// the node being move-dragged, so a count is in post-removal (destination)
// space. Pass "" to keep them all.
func (c *Canvas) docOrderSiblingsExcluding(parentID, excludeID string) []*CanvasNode {
	sibs := c.docOrderSiblings(parentID)
	if excludeID == "" {
		return sibs
	}
	out := sibs[:0:0]
	for _, s := range sibs {
		if s.NodeID != excludeID {
			out = append(out, s)
		}
	}
	return out
}

// parentLayoutVertical reports whether the parent (or canvas, if
// parentID is empty / root) lays out its children vertically. The
// canvas is always vertical; child Containers honor their "layout"
// prop, defaulting to Vertical (the catalog default) when missing or
// "None".
func (c *Canvas) parentLayoutVertical(parentID string) bool {
	if parentID == "" {
		return true
	}
	if p := c.doc.FindByID(parentID); p != nil {
		switch v, _ := p.Props["layout"].(string); v {
		case "Horizontal", "Wrap":
			return false
		}
	}
	return true
}

// parentLayoutGrid reports whether parentID's container lays its children out
// on a Grid. Grid is a 2D layout, so its drop logic (gridDropIndex) maps both
// cursor axes to a cell rather than collapsing one axis like the
// vertical/horizontal scan does.
func (c *Canvas) parentLayoutGrid(parentID string) bool {
	if parentID == "" {
		return false
	}
	p := c.doc.FindByID(parentID)
	if p == nil {
		return false
	}
	v, _ := p.Props["layout"].(string)
	return v == "Grid"
}

// gridDropIndex maps the cursor to a row-major insertion index for a Grid
// parent: the row is chosen by Y, the column by X, so the drop slot follows the
// cell under the cursor. siblings are in row-major doc order. A cell's left
// half targets its own slot (insert before it); the right half falls through to
// the next cell, and a cursor below a row falls through to the next row.
func gridDropIndex(siblings []*CanvasNode, cursor render.Point, excludeID string) int {
	idx := 0
	for _, s := range siblings {
		if s.NodeID == excludeID {
			continue
		}
		b := s.Bounds()
		if cursor.Y < b.Y {
			return idx // above this cell's row entirely
		}
		if cursor.Y < b.Y+b.H && cursor.X < b.X+b.W/2 {
			return idx // within this row, left of the cell's midpoint
		}
		idx++
	}
	return idx
}

// resolveDrop is the single drop resolution used by the live drop path
// (OnDragOver / moveDragOver / OnDrop) and the read-only ProbeDrop: the target
// is the innermost droppable container whose bounds contain pos, and the slot
// is the midpoint scan within it. There is no edge escape — for the duration of
// a drag every container reserves a padding frame around its children (see
// applyDragFrames), so each nesting level is itself a hittable region and the
// plain geometric hit-test resolves which level the drop lands in.
//
// excludeID skips a node during both the hit-test and the slot scan: pass the
// dragged node on a canvas-move so the result is in post-removal (destination)
// space; pass "" for palette drops. A point over no droppable container
// resolves to the document root.
func (c *Canvas) resolveDrop(pos render.Point, excludeID string) (parentID string, index int) {
	// Walk in reverse insertion order so a nested container (added later) wins
	// over its ancestor when both bounds contain the cursor.
	target := ""
	for i := len(c.nodes) - 1; i >= 0; i-- {
		n := c.nodes[i]
		if n.NodeID == excludeID {
			continue
		}
		if !c.isDropTarget(n.NodeID) {
			continue
		}
		// One visibility rule: an inactive TabView page, an inactive
		// StackedWidget page, a collapsed Accordion body, a Stepper step
		// not shown, and a row scrolled outside its viewport are all the
		// same case — not reachable through Children() or outside the
		// viewport intersection — so they never claim a drop.
		if !c.hittableForDrop(n, pos) {
			continue
		}
		target = n.NodeID
		break
	}
	if target == "" {
		// Over the gutter, or this page's root is a non-droppable project
		// widget: the document root is the implicit drop target.
		target = c.doc.Root.ID
	}
	return target, c.computeDropIndex(target, pos, excludeID)
}

// isDropTarget reports whether nodeID's container can directly receive a
// dropped child. A container qualifies when its catalog entry AcceptsChildren
// and it is not a "managed" container whose children are fixed slots rather
// than free siblings — a Splitter (exactly two panes) or a tab host (TabView /
// SidebarTabs, whose children are pages). Drops fall through a managed
// container to a pane / page or an ancestor, which is what keeps a tab host
// from spawning a stray tab on a content drop.
//
// A Splitter is the exception with a nuance: while it still has an empty pane
// (fewer than two children) it IS a direct drop target, so a drop over the
// empty half fills the next pane — matching how splitters are authored (each
// pane a direct widget, no wrapper Container). Once both panes are filled it
// drops out as a target, so a drop falls through to a pane or an ancestor and
// the splitter never gains a forbidden third child.
func (c *Canvas) isDropTarget(nodeID string) bool {
	// The open document's root is the page itself, and it always hosts the
	// page's children — materializeNode builds it as a plain child-hosting
	// shell (the isRootProjectWidget branch) whatever its type is. Its catalog
	// entry answers a different question: whether the type is droppable-into as
	// an EMBEDDED atom somewhere else in the project. A page type is registered
	// both ways — projectwidgets.RegisterAll makes it an opaque atom, and
	// RegisterRootType keeps whichever entry landed first — so reading the
	// entry here made the open page a non-target, and applyDragFrames then gave
	// it no frame. A page whose children cover it was left with no region
	// meaning "drop at page level" at all.
	if nodeID == c.doc.Root.ID {
		return true
	}
	docNode := c.doc.FindByID(nodeID)
	if docNode == nil {
		return false
	}
	entry := c.registry.Get(docNode.Type)
	if entry == nil || !entry.AcceptsChildren {
		return false
	}
	if docNode.Type == "Splitter" {
		return len(docNode.Children) < 2
	}
	if cn := c.FindCanvasNode(nodeID); cn != nil {
		if _, isTabHost := cn.Widget.(nodeops.TabContainer); isTabHost {
			return false
		}
		// A Stepper is a managed container like a tab host: every step owns a
		// real Container node, and a drop falls through into the step being
		// shown. Aiming at the rail instead used to insert a step at whichever
		// slot the cursor picked, which worked at the two ends and was fiddly
		// in the middle — a rail slot is a couple of dozen pixels wide and the
		// step it names is not the one on screen. Steps are added, removed and
		// renamed from the inspector's header gear, the same single entry point
		// the other collection widgets use; the rail band itself falls through
		// to the parent, so a drop there lands beside the Stepper.
		if _, isStepHost := cn.Widget.(nodeops.StepContainer); isStepHost {
			return false
		}
		if _, isAppShell := cn.Widget.(*inputs.AppShell); isAppShell {
			return false
		}
		// A StackedWidget is the same one-at-a-time shape with no rail at
		// all: the active page already covers the whole stack, so the
		// innermost droppable under the cursor is that page whenever it can
		// host children. Letting the stack itself take the drop appended a
		// new (hidden) page whenever the shown page was a leaf — an
		// invisible landing for a gesture aimed at visible content.
		if _, isStack := cn.Widget.(*inputs.StackedWidget); isStack {
			return false
		}
		// A collapsed Accordion's body is hidden: a drop routed into it
		// would land in a container the user cannot see. The accordion
		// falls out as a target while collapsed (fresh accordions are born
		// expanded, so filling one still works); expanding re-arms it.
		// Mid-collapse animation still shows the body, but a 6-frame
		// window is not a drop affordance — closed means closed.
		if acc, isAcc := cn.Widget.(*inputs.Accordion); isAcc {
			if !acc.Expanded {
				return false
			}
		}
		// A RadioButton is never a *direct* drop target. In the Card variant it is
		// a managed container like a tab host: each option owns a real Container
		// node (see ensureCardContainers), and a drop falls through into whichever
		// card's Container the cursor is over — so those containers behave exactly
		// like any other container (selectable, empty-placeholder, droppable). A
		// Ring / Box radio is a plain leaf.
		if _, isRadio := cn.Widget.(*inputs.RadioButton); isRadio {
			return false
		}
	}
	return true
}

// dragFramePad is the minimum padding (px) every droppable container is
// inflated to while a drag is in flight, so each container exposes a frame
// around its children that is itself a hittable drop region for that container.
// The frame is what lets a drop land at any nesting level in one gesture,
// without an edge-escape heuristic (see resolveDrop / drop-region doc §4.4).
// Deliberately fixed px, not theme spacing: it is hit slop — the drop region
// must stay grabbable at any zoom and any theme — not an inset.
const dragFramePad = 16 // conformance:ignore custom-spacing -- hit-slop drop region, must not scale with the theme

// effectivePadder is a widget that reports the padding it lays its children out
// with. A glimmer Container owns its padding (Variant-derived + per-instance
// style) rather than exposing it on Widget.Style() or a theme table, so the
// drop-zone geometry and drag frames query it here to stay in sync with layout.
type effectivePadder interface{ EffectivePadding() render.Box }

// applyDragFrames inflates every droppable container's padding to at least
// dragFramePad for the duration of a drag, so children inset and each level's
// frame becomes a hittable drop region. Each inflated container's prior
// explicit style (possibly nil) is saved for clearDragFrames to restore. The
// inflation is a transient drag affordance — it never touches the document, so
// committing a drop or cancelling restores the authored padding. Idempotent.
// Managed containers (Splitter / tab hosts) are skipped: they aren't drop
// targets and arrange their children themselves.
func (c *Canvas) applyDragFrames() {
	if c.dragFramesActive {
		return
	}
	c.dragFramesActive = true
	c.savedFrameStyles = map[string]*render.Style{}
	c.savedSplitRatios = map[string]float64{}
	// Snapshot every live wrapper's floor before the drag inflates anything:
	// the preview raises inner minimums and mirrorIntrinsicMin lifts them
	// onto the wrapper (raise-only), so the restore in clearDragFrames is
	// what lets an aborted drag leave bounds byte-identical.
	c.savedWrapperMin = map[string]render.Size{}
	for _, n := range c.nodes {
		if b := n.Base(); b != nil {
			c.savedWrapperMin[n.NodeID] = b.Hints.Min
		}
	}
	changed := false
	for _, n := range c.nodes {
		if !c.isDropTarget(n.NodeID) {
			continue
		}
		// The single visibility rule: a hidden page or collapsed body is
		// not reachable through Children(), so inflating a frame for it
		// would only re-expose a drop region the hit-test can never pick.
		if !c.nodeReachable(n) {
			continue
		}
		// A Splitter arranges its panes from its own bounds and never insets by
		// padding, so a frame here would be invisible bookkeeping. Its slots are
		// the panes; the level above it is reached through that parent's frame.
		// What it needs instead is a boundary that holds still — see pinSplit.
		if sp, isSplit := n.Widget.(*inputs.Splitter); isSplit {
			if c.pinSplit(n.NodeID, sp) {
				changed = true
			}
			continue
		}
		base := n.Widget.Base()
		if base == nil {
			continue
		}
		var cur render.Box
		if pp, ok := n.Widget.(effectivePadder); ok {
			cur = pp.EffectivePadding() // Container owns its padding; honour it as the frame floor
		} else if eff := base.EffectiveStyle(); eff != nil {
			cur = eff.Padding
		}
		framed := render.Box{
			Left:   max(cur.Left, dragFramePad),
			Top:    max(cur.Top, dragFramePad),
			Right:  max(cur.Right, dragFramePad),
			Bottom: max(cur.Bottom, dragFramePad),
		}
		if framed == cur {
			continue // already roomy enough
		}
		c.savedFrameStyles[n.NodeID] = base.Style()
		ns := cloneStyle(base.Style())
		ns.Padding = framed
		base.SetStyle(ns)
		changed = true
	}
	if changed {
		c.relayout()
	}
}

// pinSplit freezes an auto splitter's pane boundary for the duration of a drag,
// reporting whether it changed anything.
//
// An auto splitter (Ratio 0) derives its split from the panes' preferred sizes.
// That makes the boundary a function of the pane CONTENT — and the inline drop
// preview is content: dropping the placeholder into the empty pane re-derives
// the split against a stand-in a few pixels wide, so the pane the cursor is
// aiming at collapses and the boundary slides across the cursor. The next frame
// then resolves the cursor into the OTHER pane, moves the preview there, and the
// boundary swings back — the preview flips pane to pane every frame and the drop
// lands in whichever pane the release happened to catch.
//
// Pinning the split the splitter had when the drag began makes the pane under
// the cursor the pane that receives the drop. clearDragFrames restores the
// authored Ratio, so the document never sees the pin.
func (c *Canvas) pinSplit(nodeID string, sp *inputs.Splitter) bool {
	if sp.Ratio > 0 {
		return false // already an explicit split: the boundary can't drift
	}
	c.savedSplitRatios[nodeID] = sp.Ratio
	sp.Ratio = sp.CurrentRatio()
	return true
}

// updateDropExpansion holds open the stepper step a palette drag hovers so
// the inline preview fits inside it. A starved vertical stepper lays its
// active content out at the one-rail-row floor (see the glimmer floor in
// layoutVertical): the drop target is then a ~24px strip, a ±15px cursor move
// already escapes to the root, and the preview bounces in and out while the
// user hunts the strip. Growing the stepper to its natural height plus the
// preview's turns the strip into a fat target that holds the cursor.
//
// This is the same transient-accommodation shape as applyDragFrames: live
// widgets only, document untouched, restored by clearDropExpansion on every
// path clearDragFrames covers (leave, drop, move teardown, Reset). It runs
// after the preview is built (so an expansion always has a ghost, and every
// exit path relayouts) and before insertGhostAt (so that relayout uses the
// room). Only compressed steppers expand — a roomy stepper already fits the
// preview through its normal leftover budget, and growing it would make the
// page breathe on every flyover. A Fixed-height stepper (Min == Max) keeps
// its authored size: the expansion must not break that pairing.
func (c *Canvas) updateDropExpansion(targetID, typ string) {
	want := c.dropExpansionStepperID(targetID)
	if want != c.dropExpandID {
		c.clearDropExpansion()
	}
	if want == "" || c.dropExpandID != "" {
		return
	}
	stCN := c.FindCanvasNode(want)
	if stCN == nil || stCN.Base() == nil {
		return
	}
	hints := stCN.Base().Hints
	if hints.Max.H > 0 && hints.Min.H == hints.Max.H {
		return // authored Fixed height: not ours to grow
	}
	_, ghostH, ok := c.naturalSizeForType(typ)
	if !ok || ghostH <= 0 {
		return
	}
	width := stCN.Bounds().W
	if width <= 0 {
		width = c.Bounds().W
	}
	nat := stCN.Widget.Measure(render.Constraints{MaxW: width, MaxH: 100000})
	if stCN.Bounds().H >= nat.H {
		return // roomy: the normal leftover budget already fits the preview
	}
	c.dropExpandID = want
	c.savedDropExpandHints = hints
	hints.Min.H = nat.H + ghostH
	stCN.Base().Hints = hints
}

// dropExpansionStepperID returns the nearest Stepper node containing targetID
// (targetID itself included), or "" when the drop isn't inside a stepper.
func (c *Canvas) dropExpansionStepperID(targetID string) string {
	for id := targetID; id != ""; {
		if n := c.doc.FindByID(id); n != nil && n.Type == "Stepper" {
			return id
		}
		id = canvasDocFindParentID(&c.doc.Root, id)
	}
	return ""
}

// clearDropExpansion restores the stepper accommodation updateDropExpansion
// set. No-op when no expansion is active. Callers relayout (the OnDragOver
// flow relayouts via insertGhostAt, leave/drop/move teardown via their own
// paths and clearDragFrames' trailing relayout).
func (c *Canvas) clearDropExpansion() {
	if c.dropExpandID == "" {
		return
	}
	if stCN := c.FindCanvasNode(c.dropExpandID); stCN != nil && stCN.Base() != nil {
		stCN.Base().Hints = c.savedDropExpandHints
	}
	c.dropExpandID = ""
}

// clearDragFrames restores the padding applyDragFrames inflated and the pane
// splits it pinned. No-op when no frames are active (including after Reset,
// which clears the state and rebuilds the widgets from the document anyway).
func (c *Canvas) clearDragFrames() {
	c.clearDropExpansion()
	if !c.dragFramesActive {
		return
	}
	for id, prior := range c.savedFrameStyles {
		if cn := c.FindCanvasNode(id); cn != nil {
			if base := cn.Widget.Base(); base != nil {
				base.SetStyle(prior)
			}
		}
	}
	for id, prior := range c.savedSplitRatios {
		if cn := c.FindCanvasNode(id); cn != nil {
			if sp, ok := cn.Widget.(*inputs.Splitter); ok {
				sp.Ratio = prior
			}
		}
	}
	c.dragFramesActive = false
	c.savedFrameStyles = nil
	c.savedSplitRatios = nil
	for id, prior := range c.savedWrapperMin {
		if cn := c.FindCanvasNode(id); cn != nil {
			if b := cn.Base(); b != nil {
				b.Hints.Min = prior
			}
		}
	}
	c.savedWrapperMin = nil
	c.relayout()
}

// cloneStyle returns a shallow copy of s (or a fresh zero Style when s is nil)
// so applyDragFrames can set Padding without mutating the widget's shared style.
func cloneStyle(s *render.Style) *render.Style {
	if s == nil {
		return &render.Style{}
	}
	cp := *s
	return &cp
}

// splitterDropIndex maps a cursor to one of a Splitter's two pane slots. The
// scan runs over the pane rects (Splitter.PaneRects) rather than the children's
// bounds, because a splitter's slots exist whether or not they hold a widget:
// on an empty or half-filled splitter the children carry no bounds to bisect,
// yet both halves are there to aim at. Otherwise it is the same rule as any
// other container - the cursor's side of the boundary picks the slot, and
// landing on the leading half of an occupied pane inserts before it, pushing
// the sitting pane across.
//
// The slot is clamped to the post-removal child count because the document
// addresses panes positionally (children[0] is First), so it cannot express a
// filled Second over an empty First. Aiming at the empty right half of an empty
// splitter therefore still fills First, and the inline preview shows it landing
// there rather than promising a pane the drop can't deliver.
func (c *Canvas) splitterDropIndex(parentID string, p *models.NodeJSON, cursor render.Point, excludeID string) int {
	filled := 0
	for i := range p.Children {
		if p.Children[i].ID != excludeID {
			filled++
		}
	}
	cn := c.FindCanvasNode(parentID)
	if cn == nil {
		return filled
	}
	sp, ok := cn.Widget.(*inputs.Splitter)
	if !ok {
		return filled
	}
	if idx := sp.PaneIndexAt(cursor); idx < filled {
		return idx
	}
	return filled
}

// computeDropIndex returns the sibling index at which the dragged widget
// would be inserted given a cursor position. excludeID skips a specific
// sibling during the scan — pass the node being moved so its stale
// pre-drag bounds don't corrupt the index calculation. Pass "" for
// palette drops where no node is being relocated. An empty parent always
// returns 0.
func (c *Canvas) computeDropIndex(parentID string, cursor render.Point, excludeID string) int {
	if parentID == "" {
		// No drop target → drop is on the canvas itself.
		parentID = c.doc.Root.ID
	}
	if p := c.doc.FindByID(parentID); p != nil && p.Type == "Splitter" {
		return c.splitterDropIndex(parentID, p, cursor, excludeID)
	}
	// A container that plugs children into its own slots ignores an insertion
	// index (see indexedInsertParent): its AddChild appends, and instantiate
	// matches that in the document. Report the append slot so the preview, the
	// resolved index and the committed position all agree — a cursor-chosen slot
	// here would be a promise the commit could not keep.
	if !c.indexedInsertParent(parentID) {
		return len(c.docOrderSiblingsExcluding(parentID, excludeID))
	}
	siblings := c.docOrderSiblings(parentID)
	if len(siblings) == 0 {
		return 0
	}
	if c.parentLayoutGrid(parentID) {
		return gridDropIndex(siblings, cursor, excludeID)
	}
	vertical := c.parentLayoutVertical(parentID)
	idx := 0
	for _, s := range siblings {
		if s.NodeID == excludeID {
			continue
		}
		b := s.Bounds()
		// Slot boundary is the sibling's midpoint on the layout axis: the
		// leading half inserts before it, the trailing half after. A pixel
		// threshold (the old "before"-biased dropFuzz band) doesn't scale —
		// on a short widget a fixed band swallows the whole thing — so a
		// proportional midpoint keeps the two halves balanced at any size.
		if vertical {
			if cursor.Y < b.Y+b.H/2 {
				return idx
			}
		} else {
			if cursor.X < b.X+b.W/2 {
				return idx
			}
		}
		idx++
	}
	return idx
}

// computeDropGhost returns the rect a freshly-dropped widget of `typ`
// would occupy if inserted at `index` inside `parentID`, plus an
// optional "would-be" parent rect when the drop would force the parent to
// grow to fit the new child.
//
// The ghost is always clamped to live inside the parent: when the
// natural size of the dropped widget overflows the parent's content
// rect, the second return value (expandedParent) is set to the parent
// rect grown along the overflow axis so the caller can paint a
// "container would look like this" preview. expandedParent is the
// zero-rect when the parent already contains the ghost.
//
// parentID == "" or root means the drop goes onto the canvas itself.
// Falls back to empty rects (no preview) when the type is unknown or
// the parent is missing — callers should gate their draw on
// rect.IsEmpty().
func (c *Canvas) computeDropGhost(parentID, typ string, index int) (ghost, expandedParent render.Rect) {
	w, h, ok := c.naturalSizeForType(typ)
	if !ok {
		return render.Rect{}, render.Rect{}
	}
	return c.computeDropGhostWithSize(parentID, w, h, index)
}

// buildPreviewWidget constructs a fresh instance of typ using the
// catalog's default props — the same path c.instantiate uses for a real
// drop. The returned widget is meant for the inline palette ghost: it
// is not a CanvasNode, not in c.nodes, and never participates in
// selection or undo. Returns nil when the type is unknown.
// applyPreviewDesignerHooks is called so widgets that hide their
// runtime visual until the canvas enables it (Spacer's dashed border)
// still render in the preview.
func (c *Canvas) buildPreviewWidget(typ string) core.Widget {
	w := c.constructAsDropped(typ, "__preview__")
	if w != nil {
		c.applyPreviewDesignerHooks(w)
	}
	return w
}

// constructAsDropped builds a detached widget that matches what a palette drop
// of typ produces: the catalog's default props AND its seeded children. The
// seeds are what make a child-hosted widget visible at all — a Stepper without
// them measures 0x0, so the inline preview never becomes live (ghostIsLive
// requires real bounds) and the user drags a blank outline around.
//
// The result is a plain widget tree, not CanvasNodes, so the seeds attach
// through the host's own child vocabulary rather than instantiate's document
// routing. Returns nil when typ is unknown or fails to construct.
func (c *Canvas) constructAsDropped(typ, id string) core.Widget {
	if typ == "" {
		return nil
	}
	entry := c.registry.Get(typ)
	if entry == nil {
		return nil
	}
	w := sourcetrip.Construct(entry.ConstructKey(), id, c.registry.DefaultProps(typ))
	if w == nil {
		return nil
	}
	for i, seed := range c.registry.DefaultChildren(typ) {
		if seed.Type == "" || seed.Type == typ {
			continue
		}
		seedEntry := c.registry.Get(seed.Type)
		if seedEntry == nil {
			continue
		}
		child := sourcetrip.Construct(seedEntry.ConstructKey(), fmt.Sprintf("%s_seed_%d", id, i), seed.Props)
		if child == nil {
			continue
		}
		if sc, ok := w.(nodeops.StepContainer); ok {
			sc.AddStep(StepLabelAt(i), child)
			continue
		}
		if as, ok := w.(*inputs.AppShell); ok {
			as.AddPage(nodeops.AppShellPageTitle(i), "", child)
			continue
		}
		w.AddChild(child)
	}
	return w
}

// naturalSizeForType returns the natural (measured) size of a fresh
// instance of typ, used both by the static drop-ghost rect computation
// and by the inline palette-ghost path. ok is false when the type is
// unknown or fails to construct. Width/height fall back to (80, 32)
// when the widget measures to a zero dimension.
func (c *Canvas) naturalSizeForType(typ string) (w, h int, ok bool) {
	if typ == "" {
		return 0, 0, false
	}
	entry := c.registry.Get(typ)
	if entry == nil {
		return 0, 0, false
	}
	probe := c.constructAsDropped(typ, "__ghost__")
	if probe == nil {
		return 0, 0, false
	}
	natural := probe.Measure(render.Constraints{MaxW: 800, MaxH: 800})
	w, h = natural.W, natural.H
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 32
	}
	return w, h, true
}

// computeMoveGhost returns the ghost rect for a canvas-move drag using the
// actual rendered bounds of the moving node rather than the widget's natural
// size (which is what computeDropGhost uses for palette drops).
func (c *Canvas) computeMoveGhost(nodeID, parentID string, index int) (ghost, expandedParent render.Rect) {
	cn := c.FindCanvasNode(nodeID)
	if cn == nil {
		return render.Rect{}, render.Rect{}
	}
	b := cn.Bounds()
	w, h := b.W, b.H
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 32
	}
	return c.computeDropGhostWithSize(parentID, w, h, index)
}

// computeDropGhostWithSize is the shared geometry body for both palette drops
// (computeDropGhost) and canvas-node moves (computeMoveGhost). It computes
// where a widget of naturalW×naturalH would be placed at index inside parentID
// and whether the parent would need to grow to contain it.
func (c *Canvas) computeDropGhostWithSize(parentID string, naturalW, naturalH, index int) (ghost, expandedParent render.Rect) {
	// Compute the parent's content rect (bounds minus padding). Top-
	// level drops use the canvas itself as the parent.
	var parentBounds render.Rect
	var pad render.Box
	if parentID == "" {
		// Safety fallback: cursor outside all containers — use canvas bounds.
		parentBounds = c.Bounds()
		if st := c.Style(); st != nil {
			pad = st.Padding
		}
	} else {
		parentCN := c.FindCanvasNode(parentID)
		if parentCN == nil {
			return render.Rect{}, render.Rect{}
		}
		parentBounds = parentCN.Bounds()
		// A Container owns its padding (Variant-derived + any per-instance style),
		// so ask it directly; other widgets fall back to their Style() padding.
		if pp, ok := parentCN.Widget.(effectivePadder); ok {
			pad = pp.EffectivePadding()
		} else if st := parentCN.Widget.Style(); st != nil && (st.Padding != render.Box{}) {
			pad = st.Padding
		}
	}

	inner := render.Rect{
		X: parentBounds.X + pad.Left,
		Y: parentBounds.Y + pad.Top,
		W: max(0, parentBounds.W-pad.Left-pad.Right),
		H: max(0, parentBounds.H-pad.Top-pad.Bottom),
	}
	if inner.W <= 0 || inner.H <= 0 {
		return render.Rect{}, render.Rect{}
	}

	siblings := c.docOrderSiblings(parentID)
	vertical := c.parentLayoutVertical(parentID)
	// spacing is the screen-px gap computeDropGhostWithSize leaves between
	// document siblings when placing the drop ghost. Deliberately fixed, not
	// theme spacing: the canvas lays the preview out in screen px by design.
	const spacing = 8 // conformance:ignore custom-spacing -- screen-px canvas layout gap, not theme spacing
	if index < 0 {
		index = 0
	}
	if index > len(siblings) {
		index = len(siblings)
	}

	if vertical {
		// Cross axis: width. Main axis: height.
		var crossOverflow int
		if naturalW > inner.W {
			crossOverflow = naturalW - inner.W
		}
		var y int
		switch {
		case index == 0:
			y = inner.Y
		case index >= len(siblings):
			last := siblings[len(siblings)-1].Bounds()
			y = last.Y + last.H + spacing
		default:
			prev := siblings[index-1].Bounds()
			y = prev.Y + prev.H + spacing
		}
		ghost = render.Rect{X: inner.X, Y: y, W: naturalW, H: naturalH}
		var mainOverflow int
		if ghostBottom := y + naturalH; ghostBottom > inner.Y+inner.H {
			mainOverflow = ghostBottom - (inner.Y + inner.H)
		}
		if mainOverflow > 0 || crossOverflow > 0 {
			expandedParent = render.Rect{
				X: parentBounds.X, Y: parentBounds.Y,
				W: parentBounds.W + crossOverflow,
				H: parentBounds.H + mainOverflow,
			}
		}
		return ghost, expandedParent
	}

	// Horizontal layout: cross axis is height, main axis is width.
	var crossOverflow int
	if naturalH > inner.H {
		crossOverflow = naturalH - inner.H
	}
	var x int
	switch {
	case index == 0:
		x = inner.X
	case index >= len(siblings):
		last := siblings[len(siblings)-1].Bounds()
		x = last.X + last.W + spacing
	default:
		prev := siblings[index-1].Bounds()
		x = prev.X + prev.W + spacing
	}
	ghost = render.Rect{X: x, Y: inner.Y, W: naturalW, H: naturalH}
	var mainOverflow int
	if ghostRight := x + naturalW; ghostRight > inner.X+inner.W {
		mainOverflow = ghostRight - (inner.X + inner.W)
	}
	if mainOverflow > 0 || crossOverflow > 0 {
		expandedParent = render.Rect{
			X: parentBounds.X, Y: parentBounds.Y,
			W: parentBounds.W + mainOverflow,
			H: parentBounds.H + crossOverflow,
		}
	}
	return ghost, expandedParent
}

// OnDrop handles palette and file-explorer drops (instantiate). The
// dragover-computed insertion index is honored so dropping "above" an
// existing sibling places the widget before it. Canvas-node moves are NOT
// handled here — they run through the canvas-level press/move/release path,
// not the drag controller.
func (c *Canvas) OnDrop(ev *core.DropEvent) bool {
	typ, ok := c.resolveDropType(ev.Payload)
	if !ok || c.locked {
		return false
	}
	parentID := c.doc.Root.ID
	idx := c.dropIndex
	// An OnDrop without a preceding OnDragOver (tests, programmatic drops) has
	// no live drop state, so resolve target+slot from the drop position. When a
	// dragover already ran, trust its dropTarget/dropIndex (which the inline
	// preview showed).
	if c.dropTarget != "" {
		parentID = c.dropTarget
	} else if ev.Pos.X != 0 || ev.Pos.Y != 0 {
		parentID, idx = c.resolveDrop(ev.Pos, "")
	}
	c.dropTarget = ""
	c.dropType = ""
	c.dropIndex = 0
	c.dropGhost = render.Rect{}
	// Remove the inline ghost before instantiate so the live tree matches
	// the doc state at the moment of insertion. instantiate + relayout
	// below put the real widget in the ghost's slot.
	if c.dragGhost != nil {
		c.removeGhostFromLayout()
		c.dragGhost = nil
	}
	// Restore authored padding before instantiating so the committed layout uses
	// it, not the inflated drag frames.
	c.clearDragFrames()
	// Clone pre-state before the fallible instantiate; record the undo step
	// only on success so a rejected drop pushes no entry.
	pre := c.doc.Clone()
	cn := c.instantiate(typ, c.registry.DefaultProps(typ), parentID, idx)
	if cn == nil {
		return false
	}
	// A drop into a DockArea arrives as a new (inactive) tab — select it so
	// the widget lands visible instead of hidden behind the active tab.
	c.revealDockPanel(cn)
	c.RecordSnapshot(pre, "Add widget")
	c.relayout()
	c.FireMutate()
	c.Repaint()
	return true
}

// moveNode relocates nodeID to newParentID at newIndex in the document tree,
// then rebuilds the canvas and re-selects the moved node.
func (c *Canvas) moveNode(nodeID, newParentID string, newIndex int) bool {
	if c.locked {
		return false
	}
	if nodeID == c.doc.Root.ID {
		return false
	}
	if nodeID == newParentID || canvasMoveNodeInSubtree(c.doc, nodeID, newParentID) {
		return false
	}
	// Verify the destination exists before removing anything: InsertChild
	// only fails on an unknown parent, and removing first would lose the
	// node on that path.
	if c.doc.FindByID(newParentID) == nil {
		return false
	}
	// Deep-copy the subtree before removing it (RemoveByID drops the data).
	snapshot := c.doc.Clone()
	nodeCopyPtr := snapshot.FindByID(nodeID)
	if nodeCopyPtr == nil {
		return false
	}
	nodeCopy := *nodeCopyPtr
	origParentID := canvasDocFindParentID(&c.doc.Root, nodeID)
	origIndex := -1
	if origParent := c.doc.FindByID(origParentID); origParent != nil {
		for i := range origParent.Children {
			if origParent.Children[i].ID == nodeID {
				origIndex = i
				break
			}
		}
	}

	// newIndex is a destination-space index: the slot in the parent's child
	// list AFTER nodeID has been removed (which is exactly what the drag
	// preview computed, via computeDropIndex / siblingInsertIndex excluding
	// the dragged node). Remove first, then insert there — no off-by-one
	// compensation, or a forward same-parent move would land back at start.
	c.doc.RemoveByID(nodeID)
	if !c.doc.InsertChild(newParentID, newIndex, nodeCopy) {
		// Destination vanished between the pre-check and now; restore the
		// node where it was rather than losing the subtree.
		_ = c.doc.InsertChild(origParentID, origIndex, nodeCopy)
		return false
	}
	// Dragging a tile out of a structural column can leave that column empty;
	// an empty layout-only wrapper is dead weight, so drop it.
	c.pruneEmptyStructuralContainers()

	// Reset rebuilds the full widget tree from the updated doc.
	c.Reset(c.doc)
	if c.doc.FindByID(nodeID) != nil {
		c.setSelected(nodeID)
	}
	// A move into a DockArea docks as a new (inactive) tab — select it so
	// the moved widget lands visible, mirroring OnDrop.
	c.revealDockPanel(c.FindCanvasNode(nodeID))
	c.relayout()
	return true
}

// pruneEmptyStructuralContainers deletes structural wrappers (see
// structuralIDPrefix) that have no children. A structural node is an invisible
// layout-only column, so an empty one is pure dead weight — and would otherwise
// linger as a dashed placeholder the user can't even select. Loops because
// removing one empty wrapper could, in principle, empty its parent.
func (c *Canvas) pruneEmptyStructuralContainers() {
	for {
		victim := ""
		var walk func(n *models.NodeJSON)
		walk = func(n *models.NodeJSON) {
			for i := range n.Children {
				ch := &n.Children[i]
				if victim != "" {
					return
				}
				if isStructuralID(ch.ID) && len(ch.Children) == 0 {
					victim = ch.ID
					return
				}
				walk(ch)
			}
		}
		walk(&c.doc.Root)
		if victim == "" {
			return
		}
		c.doc.RemoveByID(victim)
		// Drop the live node too so callers that relayout (Delete) — not just
		// those that Reset (moveNode) — see it disappear.
		if cn := c.FindCanvasNode(victim); cn != nil {
			c.removeNodeAndChildren(cn)
		}
	}
}

// canvasMoveNodeInSubtree reports whether queryID is a descendant of
// ancestorID in doc. Used to prevent dropping a node into its own subtree.
func canvasMoveNodeInSubtree(doc *models.Document, ancestorID, queryID string) bool {
	anc := doc.FindByID(ancestorID)
	if anc == nil {
		return false
	}
	return canvasDocHasDescendant(anc, queryID)
}

func canvasDocHasDescendant(n *models.NodeJSON, id string) bool {
	for i := range n.Children {
		if n.Children[i].ID == id {
			return true
		}
		if canvasDocHasDescendant(&n.Children[i], id) {
			return true
		}
	}
	return false
}

// canvasDocFindParentID returns the ID of the node that directly contains
// targetID, or "" if not found.
func canvasDocFindParentID(node *models.NodeJSON, targetID string) string {
	for i := range node.Children {
		if node.Children[i].ID == targetID {
			return node.ID
		}
		if found := canvasDocFindParentID(&node.Children[i], targetID); found != "" {
			return found
		}
	}
	return ""
}

// countDocID counts how many nodes in the subtree carry id. Used by
// RenameNode's pre-mutated path, where the doc already holds newID and a
// count above one means another widget owns it.
func countDocID(node *models.NodeJSON, id string) int {
	n := 0
	if node.ID == id {
		n++
	}
	for i := range node.Children {
		n += countDocID(&node.Children[i], id)
	}
	return n
}

// relayout re-runs the canvas's own layout pass so newly added children
// pick up bounds. AddChild on BaseWidget does not auto-Arrange, so without
// this the dropped widget would render at (0,0,0,0).
func (c *Canvas) relayout() {
	b := c.Bounds()
	if b.W > 0 && b.H > 0 {
		c.Layout(b)
	}
	// Nodes shift on re-flow; keep the formatting bar parked above its node.
	c.positionEditorToolbar()
}

// instantiate is the shared body between OnDrop (palette) and Duplicate.
// parentID is the document node ID to nest under; use doc.Root.ID for
// top-level placement. index is the sibling slot to insert into;
// pass -1 (or any value past the end) to append.
//
// For plain Containers and the canvas itself we honor the index by
// splicing into BaseWidget.children at the right position. Specialized
// indexedInsertParent reports whether parentID's live widget honors an indexed
// child insert, so a document index maps 1:1 to the live tree. The widget
// answers for itself: a container that keeps children in its own slots declares
// core.ChildHost and says whether its InsertChild lands at the requested slot (a
// Splitter's panes, a Dialog's body, a Stepper's rail) or appends regardless (a
// TabView's rail, a DockArea's split tree). A widget that is not a ChildHost
// keeps its children in BaseWidget's own ordered list, which honors an index.
//
// This used to be a hardcoded list of concrete types here, which meant a new
// glimmer container silently got the wrong answer — the document recording a
// slot the live tree never used, and the two disagreeing after the next reload.
func (c *Canvas) indexedInsertParent(parentID string) bool {
	cn := c.FindCanvasNode(parentID)
	if cn == nil {
		return true // unknown (root / page shell) → assume indexed
	}
	if _, ok := cn.Widget.(*inputs.AppShell); ok {
		return false
	}
	if host, ok := cn.Widget.(core.ChildHost); ok {
		return host.HonorsChildIndex()
	}
	return true
}

func (c *Canvas) instantiate(typ string, props map[string]interface{}, parentID string, index int) *CanvasNode {
	entry := c.registry.Get(typ)
	if entry == nil || c.locked {
		return nil
	}
	// Recover from a corrupt state where the root CanvasNode is missing
	// (e.g. an earlier session deleted it before that path was guarded).
	// Without this, the new widget would be inserted into the doc but
	// never attached to a live parent, so it would silently disappear.
	if c.FindCanvasNode(c.doc.Root.ID) == nil {
		c.Reset(c.doc)
	}
	id := c.nextID(typ)
	node := models.NodeJSON{Type: typ, ID: id, Props: props}
	// Slot-based parents (Accordion, Drawer, DockArea, TabView) ignore an
	// insertion index — their live AddChild appends into internal slots. Match
	// that in the document so the saved child order equals what's on screen;
	// inserting at `index` would diverge and silently reorder on reload.
	if parentID != "" && parentID != c.doc.Root.ID && !c.indexedInsertParent(parentID) {
		if p := c.doc.FindByID(parentID); p != nil {
			index = len(p.Children)
		}
	}
	if !c.doc.InsertChild(parentID, index, node) {
		return nil
	}
	w := sourcetrip.Construct(entry.ConstructKey(), id, props)
	if w == nil {
		return nil
	}
	// The designer paints its own selection-time resize handle on the
	// selected canvas node. Force-clear runtime Resizable on the live
	// widget so users don't see two handles stacked at the SE corner.
	// The doc-side prop ("Resizable") is unaffected, so Emit and
	// stand-alone runs honor what the user set.
	if base := w.Base(); base != nil {
		base.Resizable = false
	}
	c.applyDesignSurface(w)
	parentNodeID := parentID
	cn := newCanvasNodeImpl(&node, w,
		func(selID string) { c.armClickSelection(selID) },
		c.handleContextMenu,
		parentNodeID,
	)
	cn.isContainer = c.nodeAcceptsChildren(typ, w)
	cn.deferToOverlay = c.overlayDrawing
	c.attachOpenSourceHandler(cn, typ)
	// Mirror hints onto the CanvasNode wrapper. Layouts that arrange
	// canvas children read their immediate child's Base().Hints — which
	// is the wrapper's BaseWidget, not the wrapped widget's. Without
	// this, StretchH/V, Min, Max, and Preferred set on the inner widget
	// are invisible to the parent layout, so distributeStretch /
	// shrinkProportional never see them and the user's "make middle
	// stretch" never takes effect.
	//
	// Seed from the inner widget first so constructor defaults (e.g.
	// Spacer.SetStretch(1,1)) are visible to the parent layout even when
	// props carries no explicit "hints" override. ApplyHints then applies
	// any user-specified overrides on top.
	if innerBase := w.Base(); innerBase != nil {
		cn.Base().Hints = innerBase.Hints
	}
	sourcetrip.ApplyHints(cn, props)
	c.installDesignerHooks(cn)
	c.installMovePressHook(cn)
	c.nodes = append(c.nodes, cn)
	if parentNodeID == "" {
		c.BaseWidget.InsertChild(cn, index)
		// Re-point parent to *Canvas so the drop-target parent walk finds
		// the DropTarget interface, not the embedded *BaseWidget.
		cn.SetParent(c)
	} else {
		// Nest the new CanvasNode inside the parent container's live widget
		// so the container's layout arranges it.
		attached := false
		for _, parentCN := range c.nodes {
			if parentCN.NodeID == parentID {
				attached = true
				// Only the hosts with *document* bookkeeping need a case
				// here: a tab's label lives in Props["tabLabels"], a step's
				// on the child node, a radio card's target index on the
				// child props. Placing the child in the live tree is not
				// widget-specific — insertLiveChild asks the widget.
				switch pw := parentCN.Widget.(type) {
				case *inputs.TabView:
					parent := c.doc.FindByID(parentID)
					label := nodeops.NextTabLabel(parent)
					parent.Props["tabLabels"] = append(nodeops.GetTabLabels(parent), label)
					pw.AddTab(label, cn)
				case *inputs.Stepper:
					// Each child is a step; its label rides on the child node
					// (Props["stepLabel"]) — no parent array to keep aligned.
					label := ""
					if parent := c.doc.FindByID(parentID); parent != nil {
						label = NextStepLabel(parent)
					}
					if child := c.doc.FindByID(cn.NodeID); child != nil {
						if child.Props == nil {
							child.Props = map[string]interface{}{}
						}
						child.Props["stepLabel"] = label
					}
					pw.InsertStep(index, label, cn)
				case *inputs.AppShell:
					// Each child is a page; its title rides on the helper
					// (no parent array to keep aligned). Append by design.
					title := ""
					if parent := c.doc.FindByID(parentID); parent != nil {
						title = nodeops.AppShellPageTitle(len(parent.Children) - 1)
					}
					pw.AddPage(title, "", cn)
				case *inputs.RadioButton:
					// Card radio: route the drop into the option container the
					// cursor picked (cardIndex, stamped onto the child props in
					// OnDrop). A Ring / Box radio isn't a drop target, but guard
					// anyway and fall back to the generic slot fill.
					if pw.Variant() == inputs.RadioCard {
						idx := 0
						if child := c.doc.FindByID(cn.NodeID); child != nil {
							idx = cardIndexOf(*child)
						}
						pw.AddCardChild(idx, cn)
					} else {
						pw.AddChild(cn)
					}
				default:
					insertLiveChild(pw, cn, index)
				}
				break
			}
		}
		if !attached {
			// The document has a node the live tree has never built (see
			// materializeNewChildren). Writing the child anyway would leave the
			// document holding a widget that is on no screen and in no layout —
			// a half-committed drop that only shows up after a reload. Undo the
			// document write and refuse instead.
			c.doc.RemoveByID(id)
			c.removeNodeAndChildren(cn)
			return nil
		}
	}
	c.seedDefaultChildren(cn, typ)
	return cn
}

// insertLiveChild places child inside the live parent widget at index. A
// container that keeps children in its own slots declares core.ChildHost and
// routes InsertChild there (appending when its slots have no meaningful order);
// everything else keeps them in BaseWidget's ordered list, whose promoted
// InsertChild is the right call. The fallback to AddChild covers a parent that
// is neither — it can still take a child, just not at a chosen slot.
//
// The document side of the same decision is indexedInsertParent, which asks the
// same widget the same question, so the two never drift apart.
func insertLiveChild(parent core.Widget, child core.Widget, index int) {
	if host, ok := parent.(core.ChildHost); ok {
		host.InsertChild(child, index)
		return
	}
	if ins, ok := parent.(indexedChildInserter); ok {
		ins.InsertChild(child, index)
		return
	}
	parent.AddChild(child)
}

// seedDefaultChildren instantiates the catalog's child seeds for typ under the
// freshly-created cn (see catalog.Registry.DefaultChildren). A widget whose
// content lives in child nodes rather than a scalar prop drops empty otherwise
// — an empty Stepper measures 0x0, so it lands invisible and unselectable.
//
// Each seed goes through instantiate itself, so the host's own child routing
// runs (a Stepper's AddStep stamps the child's Props["stepLabel"]) and every
// seeded child is an ordinary selectable, deletable, round-trippable node.
func (c *Canvas) seedDefaultChildren(cn *CanvasNode, typ string) {
	for _, seed := range c.registry.DefaultChildren(typ) {
		// A type that seeded itself would recurse until the stack ran out.
		if seed.Type == "" || seed.Type == typ {
			continue
		}
		// Re-find the parent each pass: the previous insert reallocated its
		// child slice, and the append slot moves with it.
		idx := 0
		if parent := c.doc.FindByID(cn.NodeID); parent != nil {
			idx = len(parent.Children)
		}
		c.instantiate(seed.Type, cloneSeedProps(seed.Props), cn.NodeID, idx)
	}
}

// cloneSeedProps copies a seed's props map. The catalog hands out one shared
// map per seed, and the copy becomes the node's own Props — which the
// inspector, the drag frames, and the label stamping all mutate in place.
func cloneSeedProps(props map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(props))
	for k, v := range props {
		out[k] = v
	}
	return out
}

// applyDesignSurface puts a widget that is invisible until triggered at runtime
// into its design-time inline rendering. A Dialog is the case that matters: a
// closed one draws nothing and reports no children, so on the canvas it would be
// an unselectable hole that accepts drops and shows none of them.
//
// The flag lives only on the live widget — the document keeps whatever the user
// authored, so codegen and the running app still get a modal.
func (c *Canvas) applyDesignSurface(w core.Widget) {
	if dm, ok := w.(interface{ SetDesignMode(bool) }); ok {
		dm.SetDesignMode(true)
	}
}

// revealDockPanel selects the dock tab holding the freshly-dropped node so
// the drop lands visible. DockArea.AddPanel appends every drop as a new
// (inactive) tab — without activation the widget sits in a hidden tab and
// the drop reads as "nothing happened". No-op when the node is not docked.
func (c *Canvas) revealDockPanel(cn *CanvasNode) {
	if cn == nil {
		return
	}
	for _, n := range c.nodes {
		area, ok := n.Widget.(*dock.DockArea)
		if !ok {
			continue
		}
		for _, root := range area.Children() {
			if g := dockGroupHolding(root, core.Widget(cn)); g != nil {
				for _, p := range g.Panels() {
					if p.Content == core.Widget(cn) {
						g.SelectPanel(p)
						return
					}
				}
			}
		}
	}
}

// dockGroupHolding returns the DockGroup under root whose panels host w.
func dockGroupHolding(root, w core.Widget) *dock.DockGroup {
	if root == nil {
		return nil
	}
	if g, ok := root.(*dock.DockGroup); ok {
		for _, p := range g.Panels() {
			if p.Content == w {
				return g
			}
		}
		return nil
	}
	if sp, ok := root.(*inputs.Splitter); ok {
		if g := dockGroupHolding(sp.First, w); g != nil {
			return g
		}
		return dockGroupHolding(sp.Second, w)
	}
	for _, k := range root.Children() {
		if g := dockGroupHolding(k, w); g != nil {
			return g
		}
	}
	return nil
}

// FindCanvasNode returns the CanvasNode for the given ID, or nil.
func (c *Canvas) FindCanvasNode(id string) *CanvasNode {
	for _, n := range c.nodes {
		if n.NodeID == id {
			return n
		}
	}
	return nil
}

// removeNodeAndChildren recursively removes cn and all its nested
// descendants from c.nodes and from their parent widgets.
func (c *Canvas) removeNodeAndChildren(cn *CanvasNode) {
	// Collect direct children before mutating c.nodes.
	var children []*CanvasNode
	for _, n := range c.nodes {
		if n.ParentNodeID == cn.NodeID {
			children = append(children, n)
		}
	}
	for _, child := range children {
		c.removeNodeAndChildren(child)
	}
	// Remove from c.nodes.
	for i, n := range c.nodes {
		if n == cn {
			c.nodes = append(c.nodes[:i], c.nodes[i+1:]...)
			break
		}
	}
	// Detach from parent widget.
	if cn.ParentNodeID == "" {
		c.BaseWidget.RemoveChild(cn)
	} else if parentCN := c.FindCanvasNode(cn.ParentNodeID); parentCN != nil {
		parentCN.Widget.RemoveChild(cn)
	}
}

// Delete removes the node with id (and any nested children) from the
// canvas and document. Returns true if a matching node was found.
func (c *Canvas) Delete(id string) bool {
	if id == "" || c.locked {
		return false
	}
	// The root is structural — every doc has exactly one. Removing it
	// leaves the canvas with no parent for future drops, so refuse.
	if id == c.doc.Root.ID {
		return false
	}
	if c.doc.FindByID(id) == nil {
		return false
	}
	pre := c.doc.Clone()
	// Snapshot the ids about to disappear (the node + descendants) so wires and
	// dataset bindings that reference any of them can be pruned. Otherwise a
	// dangling wire/filter regenerates into the .glimmer.go and breaks the build.
	var deleted map[string]bool
	if node := c.doc.FindByID(id); node != nil {
		deleted = models.SubtreeIDs(node)
	}
	removed := c.doc.RemoveByID(id)
	parentID := ""
	if cn := c.FindCanvasNode(id); cn != nil {
		parentID = cn.ParentNodeID
		c.removeNodeAndChildren(cn)
	}
	// Rebuild managed hosts (TabView / Stepper / AppShell / card radio)
	// so their rail / pages / steps stay in sync with the document.
	if parentID != "" {
		if pcn := c.FindCanvasNode(parentID); pcn != nil {
			switch pcn.Widget.(type) {
			case nodeops.TabContainer, nodeops.StepContainer, *inputs.AppShell:
				c.refreshNodeWidget(parentID)
			}
			if _, ok := radioCardHost(pcn.Widget); ok {
				c.refreshNodeWidget(parentID)
			}
		}
	}
	if removed {
		c.doc.PruneRefs(deleted)
		// Deleting the last tile in a structural column leaves an empty
		// layout-only wrapper; drop it too.
		c.pruneEmptyStructuralContainers()
	}
	if c.selected == id {
		c.selected = ""
		c.lastClickedID = ""
		if c.onSelect != nil {
			c.onSelect("")
		}
	}
	c.relayout()
	if removed {
		c.RecordSnapshot(pre, "Delete widget")
		c.FireMutate()
	}
	c.Repaint()
	return removed
}

// convertTargets is the set of container types ConvertNodeType allows. All
// accept an arbitrary number of children, so the existing children survive
// a conversion without needing child-count fixups (Splitter/Collapsible/
// ScrollArea would need that and are deliberately excluded for now).
// Accordion qualifies: authored children land in its body container.
var convertTargets = []string{"Container", "BaseWidget", "Accordion", "StackedWidget", "TabView"}

// rootOnlyConvertTargets are convert targets offered only when the node is the
// document root. Dialog is here rather than in convertTargets because a Dialog
// is a document-root authoring surface: it renders inline (DesignMode) and
// emits as a page struct embedding *dialogs.Dialog. Offered as a child it would
// be an overlay with no trigger and no inline paint, so it's root-only.
var rootOnlyConvertTargets = []string{"Dialog"}

// convertTargetsFor returns the in-place convert targets allowed for the node
// with id: the common set, plus the root-only set when id is the document root.
func (c *Canvas) convertTargetsFor(id string) []string {
	if id == c.doc.Root.ID {
		return append(append([]string(nil), convertTargets...), rootOnlyConvertTargets...)
	}
	return convertTargets
}

// stacksOneChild reports whether a convert target shows only one child at a
// time — TabView's content area is a StackedWidget, and a bare StackedWidget
// shows only its active page. ConvertNodeType wraps a multi-child Container's
// content into a single first tab/page for these so nothing hides behind the
// rail.
func stacksOneChild(typ string) bool {
	return typ == "TabView" || typ == "StackedWidget"
}

// ConvertTargets returns the container-family types a node can be converted to
// in place (each accepts arbitrary children, so existing children survive the
// swap). The inspector's type header offers these as a dropdown when the
// selected widget is one of them. Returns a copy so callers can't mutate the
// canonical set.
func ConvertTargets() []string { return append([]string(nil), convertTargets...) }

// wrapRootInStack handles a root → stacking-container conversion by nesting,
// not retyping: it moves the root's existing children onto a wrapper page, then
// makes a new stacking container (e.g. TabView) — holding that wrapper as its
// first tab — the root's sole child. The root keeps its own (page-struct) type,
// the only shape the Build emitter can represent, so the tabbed body survives a
// save/load round-trip.
func (c *Canvas) wrapRootInStack(root *models.NodeJSON, newType string) {
	// The first tab's page. When the root's content is already a single
	// Container, reuse it directly (no redundant wrapper); otherwise wrap all
	// children in a fresh Container carrying the root's content arrangement.
	var tabPage models.NodeJSON
	if len(root.Children) == 1 && root.Children[0].Type == "Container" {
		tabPage = root.Children[0]
	} else {
		tabPage = models.NodeJSON{
			Type:     "Container",
			ID:       c.nextID("Container"),
			Props:    map[string]interface{}{},
			Children: root.Children,
		}
		if root.Props != nil {
			if v, ok := root.Props["layout"]; ok {
				tabPage.Props["layout"] = v
			}
			if v, ok := root.Props["spacing"]; ok {
				tabPage.Props["spacing"] = v
			}
		}
	}
	stack := models.NodeJSON{
		Type: newType,
		ID:   c.nextID(newType),
		Props: map[string]interface{}{
			// Fill the page so the tabbed body occupies the whole canvas.
			hintsKey: map[string]interface{}{"stretchH": 1, "stretchV": 1},
		},
		Children: []models.NodeJSON{tabPage},
	}
	if newType == "TabView" {
		stack.Props["tabLabels"] = []string{"Tab 1"}
		stack.Props["tabKinds"] = []string{nodeops.TabKindTab}
	}
	root.Children = []models.NodeJSON{stack}
	// The root now holds a single stacking child that must fill the page. A
	// Vertical layout (default AlignStretch cross-axis) + the child's stretch
	// hints make it fill both axes; without this a "None"-layout root leaves the
	// TabView at its natural size and the tab rail collapses into a corner.
	if root.Props == nil {
		root.Props = map[string]interface{}{}
	}
	root.Props["layout"] = "Vertical"
	delete(root.Props, "spacing")
}

// ConvertNodeType swaps a node's Type in place and re-materializes the
// canvas so the live widget tree matches. Selection is preserved across
// the rebuild. Returns false if the node doesn't exist, the target isn't
// a supported container, or the node is already that type.
//
// Currently used to convert root when children cover it entirely and the
// user wants to swap its container kind (Container → TabView, etc.).
func (c *Canvas) ConvertNodeType(id, newType string) bool {
	if id == "" || newType == "" {
		return false
	}
	node := c.doc.FindByID(id)
	if node == nil || node.Type == newType {
		return false
	}
	supported := false
	for _, t := range c.convertTargetsFor(id) {
		if t == newType {
			supported = true
			break
		}
	}
	if !supported {
		return false
	}
	pre := c.doc.Clone()
	// The page root is the page struct itself — it emits as the Build receiver,
	// so it cannot become a TabView/StackedWidget: emitRootInto would drop the
	// tab structure and re-add the pages as plain children ("the first tab
	// disappears" on reload). For a root → stacking conversion, nest a new
	// stacking container inside the root holding the existing content as its
	// first tab; that round-trips through emitNode's AddTab path.
	if id == c.doc.Root.ID && stacksOneChild(newType) {
		c.wrapRootInStack(node, newType)
		keep := c.selected
		c.Reset(c.doc)
		if keep != "" {
			c.selected = keep
			if c.onSelect != nil {
				c.onSelect(keep)
			}
		}
		c.RecordSnapshot(pre, "Convert widget")
		c.FireMutate()
		return true
	}
	node.Type = newType
	// "layout" and "spacing" are meaningful on a layout host (Container,
	// BaseWidget, Dialog). Carrying them onto a one-child stacking container
	// (TabView/StackedWidget) would round-trip as broken setters and confuse
	// the inspector, so strip them there and re-home them onto the tab body
	// that inherits the children (the wrap below).
	var carriedLayout, carriedSpacing interface{}
	hadLayout, hadSpacing := false, false
	if stacksOneChild(newType) {
		if node.Props != nil {
			carriedLayout, hadLayout = node.Props["layout"]
			carriedSpacing, hadSpacing = node.Props["spacing"]
			delete(node.Props, "layout")
			delete(node.Props, "spacing")
		}
	}
	// A TabView/StackedWidget shows one child at a time — each child is a
	// separate tab/page. Converting a multi-child Container in place would
	// scatter its content across one tab per child, so everything but the
	// first child hides behind the rail (the user reads this as "the page got
	// cleared"). Instead, move the existing children onto a single first tab
	// so the whole page is preserved; the carried layout/spacing keeps their
	// original arrangement on that tab.
	if stacksOneChild(newType) && len(node.Children) > 1 {
		wrapper := models.NodeJSON{
			Type:     "Container",
			ID:       c.nextID("Container"),
			Props:    map[string]interface{}{},
			Children: node.Children,
		}
		if hadLayout {
			wrapper.Props["layout"] = carriedLayout
		}
		if hadSpacing {
			wrapper.Props["spacing"] = carriedSpacing
		}
		node.Children = []models.NodeJSON{wrapper}
		if newType == "TabView" {
			if node.Props == nil {
				node.Props = map[string]interface{}{}
			}
			node.Props["tabLabels"] = []string{"Tab 1"}
			node.Props["tabKinds"] = []string{nodeops.TabKindTab}
		}
	}
	keep := c.selected
	c.Reset(c.doc)
	if keep != "" {
		c.selected = keep
		if c.onSelect != nil {
			c.onSelect(keep)
		}
	}
	c.RecordSnapshot(pre, "Convert widget")
	c.FireMutate()
	return true
}

// Duplicate deep-clones the node with id — including all of its descendants
// and their props — and inserts the copy as the original's next sibling.
// Every node in the copy gets a fresh unique id so edits to the duplicate
// never bleed into the original. The document root can't be duplicated.
// Returns false when id is unknown or is the root.
func (c *Canvas) Duplicate(id string) bool {
	if id == c.doc.Root.ID || c.locked {
		return false
	}
	src := c.doc.FindByID(id)
	if src == nil {
		return false
	}
	parentID := canvasDocFindParentID(&c.doc.Root, id)
	if parentID == "" {
		return false
	}
	parent := c.doc.FindByID(parentID)
	if parent == nil {
		return false
	}
	// Land the copy directly after the original among its siblings.
	idx := len(parent.Children)
	for i := range parent.Children {
		if parent.Children[i].ID == id {
			idx = i + 1
			break
		}
	}

	// Deep-copy the whole subtree, then re-id every node so the copy shares no
	// ids with the source (props are already independent via CloneNode).
	clone := models.CloneNode(*src)
	c.reassignNodeIDs(&clone)

	pre := c.doc.Clone()
	if !c.doc.InsertChild(parentID, idx, clone) {
		return false
	}
	c.RecordSnapshot(pre, "Duplicate widget")
	// Reset rebuilds the live tree from the updated doc so the copy and all of
	// its descendants materialise in document order (same approach moveNode
	// uses for a subtree relocation). It clears the selection, so re-select the
	// copy afterwards and notify the host.
	c.Reset(c.doc)
	c.setSelected(clone.ID)
	c.FireMutate()
	return true
}

// BringForward moves the node one place later among its siblings (order is
// z-order). Returns false for the root, unknown ids, and the last sibling.
func (c *Canvas) BringForward(id string) bool {
	if id == c.doc.Root.ID {
		return false
	}
	parentID := canvasDocFindParentID(&c.doc.Root, id)
	if parentID == "" {
		return false
	}
	parent := c.doc.FindByID(parentID)
	if parent == nil {
		return false
	}
	idx := -1
	for i := range parent.Children {
		if parent.Children[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 || idx >= len(parent.Children)-1 {
		return false
	}
	pre := c.doc.Clone()
	node := parent.Children[idx]
	parent.Children = append(parent.Children[:idx], parent.Children[idx+1:]...)
	parent.Children = append(parent.Children[:idx+1], append([]models.NodeJSON{node}, parent.Children[idx+1:]...)...)
	c.RecordSnapshot(pre, "Bring forward widget")
	c.Reset(c.doc)
	c.setSelected(id)
	c.FireMutate()
	return true
}

// SendBack moves the node one place earlier among its siblings (order is
// z-order). Returns false for the root, unknown ids, and the first sibling.
func (c *Canvas) SendBack(id string) bool {
	if id == c.doc.Root.ID {
		return false
	}
	parentID := canvasDocFindParentID(&c.doc.Root, id)
	if parentID == "" {
		return false
	}
	parent := c.doc.FindByID(parentID)
	if parent == nil {
		return false
	}
	idx := -1
	for i := range parent.Children {
		if parent.Children[i].ID == id {
			idx = i
			break
		}
	}
	if idx <= 0 {
		return false
	}
	pre := c.doc.Clone()
	node := parent.Children[idx]
	parent.Children = append(parent.Children[:idx], parent.Children[idx+1:]...)
	// insert at idx-1
	parent.Children = append(parent.Children[:idx-1], append([]models.NodeJSON{node}, parent.Children[idx-1:]...)...)
	c.RecordSnapshot(pre, "Send back widget")
	c.Reset(c.doc)
	c.setSelected(id)
	c.FireMutate()
	return true
}

// reassignNodeIDs walks subtree depth-first and replaces every node's id with a
// fresh unique one. nextID collision-checks against the live doc and bumps a
// monotonic counter, so the ids assigned across the walk are distinct from each
// other and from every existing node. Used by Duplicate on a detached clone.
func (c *Canvas) reassignNodeIDs(n *models.NodeJSON) {
	n.ID = c.nextID(n.Type)
	for i := range n.Children {
		c.reassignNodeIDs(&n.Children[i])
	}
}

// handleContextMenu pops up the Delete/Duplicate menu next to the cursor
// position when a canvas node is right-clicked.
func (c *Canvas) handleContextMenu(id string, pos render.Point) {
	if c.locked {
		return
	}
	// Structural wrappers aren't user-facing: a right-click resolves to the
	// nearest real ancestor, same as a left-click selection.
	id = c.nearestSelectable(id)
	c.selected = id
	c.lastClickedID = id
	if c.onSelect != nil {
		c.onSelect(id)
	}
	var items []menus.MenuItem
	if id == c.doc.Root.ID {
		// Root can't be deleted or duplicated — only converted to a
		// different container kind. Skip the menu if no convert target
		// applies (current type is the only supported one).
		items = c.convertMenuItems(id)
	} else {
		// The reliable, discoverable entry to the binding wizard for a data
		// widget — the same action as the floating gear, but not dependent on
		// its size or placement. Only shown when the host installed the hook.
		if c.OpenBindingWizard != nil {
			if node := c.doc.FindByID(id); node != nil && c.bindingWizardTargetable(node) {
				bindID := id
				items = append(items, menus.MenuItem{
					Label:    c.bindingWizardLabel(node),
					IconName: theme.IconSettings,
					OnClick:  func() { c.OpenBindingWizard(bindID) },
				})
			}
			// A step page's own menu configures the page — but the rail it
			// belongs to is configured one level up, and rail clicks select
			// step content, so the stepper itself is hard to target. Offer it
			// directly: steps syncing to a workflow is the far more common
			// intent than stamping a dataset onto one step's content.
			if parent := c.stepperParentOf(id); parent != "" {
				pid := parent
				items = append(items, menus.MenuItem{
					Label:    "Configure stepper…",
					IconName: theme.IconSettings,
					OnClick:  func() { c.OpenBindingWizard(pid) },
				})
			}
		}
		items = append(items,
			menus.MenuItem{Label: "Duplicate", OnClick: func() { c.Duplicate(id) }},
		)
		parentID := canvasDocFindParentID(&c.doc.Root, id)
		parent := c.doc.FindByID(parentID)
		idx := -1
		if parent != nil {
			for i := range parent.Children {
				if parent.Children[i].ID == id {
					idx = i
					break
				}
			}
		}
		canBring := parent != nil && idx >= 0 && idx < len(parent.Children)-1
		canSend := parent != nil && idx > 0
		if canBring {
			items = append(items, menus.MenuItem{Label: "Bring forward", OnClick: func() { c.BringForward(id) }})
		}
		if canSend {
			items = append(items, menus.MenuItem{Label: "Send back", OnClick: func() { c.SendBack(id) }})
		}
		items = append(items,
			menus.MenuItem{Label: "Delete", OnClick: func() { c.Delete(id) }},
		)
	}
	if len(items) == 0 {
		return
	}
	c.contextMenu = inputs.NewMenu("canvas-ctx", items)
	c.contextMenu.SetParent(c)
	c.contextMenu.Show(pos)
}

// convertMenuItems returns "Convert to <Type>" entries for every supported
// target other than the node's current type.
func (c *Canvas) convertMenuItems(id string) []menus.MenuItem {
	node := c.doc.FindByID(id)
	if node == nil {
		return nil
	}
	var items []menus.MenuItem
	for _, t := range c.convertTargetsFor(id) {
		if t == node.Type {
			continue
		}
		target := t
		items = append(items, menus.MenuItem{
			Label:   "Convert to " + target,
			OnClick: func() { c.ConvertNodeType(id, target) },
		})
	}
	return items
}

func (c *Canvas) nextID(typ string) string {
	for {
		c.autoIDSeq++
		candidate := fmt.Sprintf("%s%d", typ, c.autoIDSeq)
		if c.doc.FindByID(candidate) == nil {
			return candidate
		}
	}
}

// MintID exposes the doc-unique ID allocator so a host (the inspector's
// child-node option editor) can stamp fresh child nodes that won't collide with
// existing IDs. Same allocation as instantiate uses.
func (c *Canvas) MintID(prefix string) string { return c.nextID(prefix) }

// NewChildNode builds a fresh child node of typ, ready to be spliced into a
// host's Children: a document-unique ID plus the catalog's default props for
// that type. It is the same starting node a palette drop produces, which is the
// point — a step added from the inspector and a step added by dragging one in
// must be the same thing afterwards, or one of them renders and the other
// doesn't. (A Container with no "layout" has no engine, so its children can't
// be measured and it collapses to a thin strip.)
//
// Exposed for any surface that grows a host by adding child nodes; the
// inspector's collection editor is the current caller.
func (c *Canvas) NewChildNode(typ string) models.NodeJSON {
	return models.NodeJSON{
		Type:  typ,
		ID:    c.nextID(typ),
		Props: c.registry.DefaultProps(typ),
	}
}

// Selected returns the currently selected node ID (empty if none).
func (c *Canvas) Selected() string { return c.selected }

// setSelected selects id outright — no ancestor walk. This is the programmatic
// path: a drop, a duplicate, a move, the inspector. It resets lastClickedID so
// the user's next click on the newly-selected node selects it rather than
// immediately stepping up to its parent.
func (c *Canvas) setSelected(id string) {
	id = c.nearestSelectable(id)
	if c.locked {
		id = ""
	}
	c.showPartOf(id)
	c.selected = id
	c.lastClickedID = ""
	if c.onSelect != nil {
		c.onSelect(c.selected)
	}
	// The formatting bar follows selection (not focus): toolbar clicks
	// move focus off the editor, so a focus-bound bar would vanish
	// mid-click before Apply runs.
	c.syncEditorToolbar()
	c.Repaint()
}

// armClickSelection records the hit target of a left press and gives the press
// immediate feedback, WITHOUT advancing the ancestor walk. The walk is a
// click gesture, and at mouse-down a click is indistinguishable from the start
// of a drag — resolving it here is what used to escalate selection to the
// parent the instant you pressed an already-selected widget to drag it.
// commitClickSelection finishes the gesture on release, and only when it
// stayed a click.
//
// The press selects outright when it lands outside the current selection's
// ancestor chain: the ring belongs on the thing you are about to drag, and
// waiting for the release would make every selection feel a frame late. A
// press INSIDE the chain is left alone — that is either the already-selected
// node (nothing to change) or a repeat click part-way up the walk, and
// re-selecting the leaf there would reset the walk the release is about to
// advance.
func (c *Canvas) armClickSelection(clickedID string) {
	c.pendingClickID = clickedID
	if !c.isAncestor(c.selected, c.nearestSelectable(clickedID)) {
		c.setSelected(clickedID)
	}
}

// commitClickSelection resolves a press that stayed a click. Callers that
// consumed the gesture as something else (a drag, a resize) call
// discardClickSelection instead, so the walk never advances on a gesture the
// user did not mean as a click.
func (c *Canvas) commitClickSelection() {
	id := c.pendingClickID
	c.pendingClickID = ""
	if id != "" {
		c.selectFromClick(id)
	}
}

// discardClickSelection drops a pending press without selecting anything.
func (c *Canvas) discardClickSelection() { c.pendingClickID = "" }

// selectFromClick changes the selection in response to a completed click.
// clickedID is the deepest CanvasNode the dispatcher hit. Clicking the same hit
// target repeatedly walks up the ancestor chain — useful when a parent is fully
// covered by its children. Clicking a different target resets the chain.
func (c *Canvas) selectFromClick(clickedID string) {
	// Structural wrappers (see structuralIDPrefix) aren't user-selectable; a
	// click on one resolves to its nearest real ancestor.
	clickedID = c.nearestSelectable(clickedID)
	if c.lastClickedID == clickedID && c.isAncestor(c.selected, clickedID) {
		// Same hit target as last click and the selection is on its
		// ancestor chain — walk up one level. When already at the topmost
		// ancestor (no ParentNodeID), wrap back to the clicked leaf so
		// repeated clicks cycle through the chain instead of stalling at
		// the root.
		if parent, ok := c.selectionParent(c.selected); ok {
			c.selected = parent
		} else {
			c.selected = clickedID
		}
	} else {
		c.selected = clickedID
		c.lastClickedID = clickedID
	}
	if c.onSelect != nil {
		c.onSelect(c.selected)
	}
	c.Repaint()
}

// selectionParent returns the parent selection-ID for id and whether one
// exists. Handles both real CanvasNodes (parent is cn.ParentNodeID) and
// synthetic tab-header IDs (parent is the TabView's NodeID). Returns
// ("", false) for the topmost ancestor and for unknown IDs.
func (c *Canvas) selectionParent(id string) (string, bool) {
	if parentID, _, ok := parseTabHeaderSelID(id); ok {
		return parentID, parentID != ""
	}
	cn := c.FindCanvasNode(id)
	if cn == nil || cn.ParentNodeID == "" {
		return "", false
	}
	// Skip structural wrappers so click-cycling walks straight to the real
	// parent instead of stopping on a hidden layout column.
	parentID := cn.ParentNodeID
	for isStructuralID(parentID) {
		pcn := c.FindCanvasNode(parentID)
		if pcn == nil || pcn.ParentNodeID == "" {
			return "", false
		}
		parentID = pcn.ParentNodeID
	}
	return parentID, true
}

// structuralIDPrefix marks a node as a layout-only wrapper: it's a real
// container in the tree (it lays out and accepts drops) but it is NOT
// user-facing — the designer won't select it, drag it, cycle to it, or surface
// it in the inspector; a click resolves to its nearest real ancestor. "_" reads
// as "private" (the Go convention), and because the marker lives in the node ID
// it round-trips through save/reload for free.
const structuralIDPrefix = "_"

func isStructuralID(id string) bool { return strings.HasPrefix(id, structuralIDPrefix) }

// nearestSelectable returns id, or — when id names a structural wrapper — its
// nearest non-structural ancestor ("" if none).
func (c *Canvas) nearestSelectable(id string) string {
	for id != "" && isStructuralID(id) {
		cn := c.FindCanvasNode(id)
		if cn == nil {
			return ""
		}
		id = cn.ParentNodeID
	}
	return id
}

// isAncestor reports whether ancestorID is on the parent chain of
// descendantID (inclusive: equal IDs count as ancestor). Empty
// ancestorID is never an ancestor — it represents "no selection".
func (c *Canvas) isAncestor(ancestorID, descendantID string) bool {
	if ancestorID == "" {
		return false
	}
	if ancestorID == descendantID {
		return true
	}
	cur := descendantID
	for {
		parent, ok := c.selectionParent(cur)
		if !ok {
			return false
		}
		if parent == ancestorID {
			return true
		}
		cur = parent
	}
}

// RenameNode updates the ID of a node in the doc tree and all canvas-side
// references that track it. Returns false if oldID is not found, newID is
// empty / identical to oldID, or newID is already taken by another widget.
//
// buildIDRow in the inspector pre-mutates node.ID before calling us, so
// FindByID(oldID) may return nil even when the node exists. We fall back
// to FindCanvasNode(oldID), which still carries the old NodeID, to detect
// that case and keep canvas-side refs in sync without double-mutating the doc.
func (c *Canvas) RenameNode(oldID, newID string) bool {
	if oldID == "" || newID == "" || oldID == newID {
		return false
	}
	node := c.doc.FindByID(oldID)
	cn := c.FindCanvasNode(oldID)
	if node == nil && cn == nil {
		return false
	}
	if node != nil {
		if c.doc.HasID(newID) {
			return false
		}
	} else if countDocID(&c.doc.Root, newID) > 1 {
		return false
	}
	// Only push an undo snapshot and update node.ID when we own the mutation.
	// When node is nil, buildIDRow already mutated node.ID; we just sync refs.
	if node != nil {
		c.beginMutation("Rename widget")
		node.ID = newID
	}
	if cn != nil {
		cn.NodeID = newID
	}
	for _, n := range c.nodes {
		if n.ParentNodeID == oldID {
			n.ParentNodeID = newID
		}
	}
	// Bindings address their endpoints by widget ID; the emitted Build()
	// derives each subscribe statement's variable name from these IDs
	// (see gowrite.emitWiresInto), so a stale endpoint would regenerate a
	// reference to a widget that no longer exists. RenameRefs carries all of
	// them — wires, dataset targets and operands, record scopes, keys, and
	// field bindings — so a new binding kind can't be missed here.
	c.doc.RenameRefs(oldID, newID)
	if c.selected == oldID {
		c.selected = newID
	}
	if c.lastClickedID == oldID {
		c.lastClickedID = newID
	}
	if c.resizeDrag != nil && c.resizeDrag.nodeID == oldID {
		c.resizeDrag.nodeID = newID
	}
	c.FireMutate()
	return true
}

// SelectedNode returns the node corresponding to the selected ID, or nil.
// For a synthetic tab-header selection, returns the TabView/SidebarTabs node —
// the rail entry is a slot in Props["tabKinds"]/["tabLabels"]/["tabIcons"], so
// callers that need the rail index should use SelectedTabHeader.
func (c *Canvas) SelectedNode() *models.NodeJSON {
	if c.selected == "" {
		return nil
	}
	if parentID, _, ok := parseTabHeaderSelID(c.selected); ok {
		return c.doc.FindByID(parentID)
	}
	return c.doc.FindByID(c.selected)
}

// SelectedTabHeader returns the parent TabView/SidebarTabs NodeJSON and the
// rail index for the current selection when it's a synthetic tab-header ID,
// plus ok=true. Returns (nil, 0, false) for any other selection.
func (c *Canvas) SelectedTabHeader() (*models.NodeJSON, int, bool) {
	parentID, idx, ok := parseTabHeaderSelID(c.selected)
	if !ok {
		return nil, 0, false
	}
	node := c.doc.FindByID(parentID)
	if node == nil {
		return nil, 0, false
	}
	return node, idx, true
}

// SubscribeNodeHovered registers fn to be called whenever the hovered canvas
// node changes. fn receives the node ID of the newly hovered node, or "" when
// the cursor leaves all canvas nodes. Returns an unsubscribe handle.
func (c *Canvas) SubscribeNodeHovered(fn func(nodeID string)) func() {
	return c.nodeHovered.Subscribe(fn)
}

// SelectedCanvasNode returns the canvas-wrapper for the selected node.
// For a synthetic Tree-column selection, returns the Tree's wrapper so
// callers can locate the live Tree widget (the column itself has no
// wrapper — it isn't a CanvasNode).
func (c *Canvas) SelectedCanvasNode() *CanvasNode {
	if c.selected == "" {
		return nil
	}
	id := c.selected
	if parentID, _, ok := parseTabHeaderSelID(id); ok {
		id = parentID
	}
	for _, n := range c.nodes {
		if n.NodeID == id {
			return n
		}
	}
	return nil
}

// RefreshSelectedWidget rebuilds the live widget for the selected node from
// its current Props. Called by the inspector after editing a property.
// Any existing child CanvasNodes are re-attached to the new widget so
// nested widgets survive a layout-property change on their parent.
func (c *Canvas) RefreshSelectedWidget() {
	if c.selected == "" {
		return
	}
	id := c.selected
	// A tab-header selection refreshes its host TabView — the rail entry
	// lives in Props["tabKinds"]/["tabLabels"]/["tabIcons"], not as its own
	// node, so the rebuild target is the parent TabView/SidebarTabs.
	if parentID, _, ok := parseTabHeaderSelID(id); ok {
		id = parentID
	}
	c.refreshNodeWidget(id)
}

// materializeNewChildren builds a CanvasNode for every child of node that does
// not have one yet, so a rebuild sees the document's real shape. Existing
// children are left alone — this only fills gaps.
func (c *Canvas) materializeNewChildren(node *models.NodeJSON, parentID string) {
	for i := range node.Children {
		if c.FindCanvasNode(node.Children[i].ID) == nil {
			c.materializeNode(&node.Children[i], parentID)
		}
	}
}

// refreshNodeWidget rebuilds the live widget for nodeID from its current
// doc Props (via sourcetrip.Construct), re-attaches its child CanvasNodes
// in document order, and relays out. Used after an edit (inspector prop
// change, canvas affordance) that mutated node.Props but not the live
// widget. No-op when nodeID is unknown.
func (c *Canvas) refreshNodeWidget(nodeID string) {
	node := c.doc.FindByID(nodeID)
	if node == nil {
		return
	}
	// An open in-place edit session owns the live document: rebuilding
	// here would swap in a fresh editor, vaporizing the caret and any
	// uncommitted keystrokes. Defer until commit, which replays the
	// refresh once the caret is gone.
	if nodeID == c.editorEditNode {
		c.editorEditRefreshPending = true
		return
	}
	entry := c.registry.Get(node.Type)
	if entry == nil {
		return
	}
	for _, n := range c.nodes {
		if n.NodeID != nodeID {
			continue
		}
		// Mirror the root-project-widget guard from instantiate(): when
		// the selected node is the doc root and its type is a project
		// widget (e.g. People, Tickets), construct a plain BaseWidget
		// shell rather than running the live constructor. Without this,
		// an inspector edit (e.g. adding padding) would call NewPeople()
		// and replace the design-time shell with a wired live page.
		constructKey := entry.ConstructKey()
		if node == &c.doc.Root && sourcetrip.IsProjectWidget(constructKey) {
			constructKey = catalog.RootRegistryKey
		}
		// Capture the live tab host's currently-shown tab before rebuilding. A
		// freshly-constructed TabView defaults to tab 0, so without restoring it
		// an inspector edit to a tab-header property (e.g. its label) would snap
		// the canvas back to the first tab on every keystroke.
		prevActive := -1
		if a, ok := n.Widget.(interface{ Active() int }); ok {
			prevActive = a.Active()
		}
		// Children the document has gained since the last build have no live
		// node yet, and every rebuild path below re-attaches EXISTING CanvasNodes
		// — so a newcomer would be skipped and the edit would look like nothing
		// happened. Worse, it would stay invisible: with no live node there is
		// nothing to hit-test, so a drop aimed at it lands nowhere either.
		//
		// This is deliberately not the growing surface's job. Anything that adds
		// a child node — the inspector's collection editor today, whatever
		// replaces it tomorrow — mutates the document and asks for a refresh;
		// making the document real is what a refresh means.
		c.materializeNewChildren(node, nodeID)
		newW := sourcetrip.Construct(constructKey, node.ID, node.Props)
		if newW == nil {
			return
		}
		// Mirror hints onto the wrapper too — see the matching comment in
		// instantiate(). Without this, an inspector edit to stretch / min
		// / preferred lands on the inner widget but the parent layout
		// keeps reading the (zero) wrapper hints.
		if innerBase := newW.Base(); innerBase != nil {
			n.Base().Hints = innerBase.Hints
		}
		sourcetrip.ApplyHints(n, node.Props)
		if node == &c.doc.Root {
			forceRootFill(n)
		}
		// Suppress runtime resize handle on the live canvas widget so
		// the designer's selection-time handle is the only one visible.
		// Mirrors the same suppression in instantiate().
		if nb := newW.Base(); nb != nil {
			nb.Resizable = false
		}
		// Tab hosts: rebuild the rail by walking tabKinds so spacers and
		// action entries are interleaved with destinations at the right
		// rail positions. Other parent types use the generic AddChild
		// loop (which forwards to the container's AddChild / InsertChild
		// implementation).
		if tc, ok := newW.(nodeops.TabContainer); ok {
			contentByID := map[string]core.Widget{}
			for _, docChild := range node.Children {
				for _, childCN := range c.nodes {
					if childCN.NodeID == docChild.ID {
						contentByID[docChild.ID] = childCN
						break
					}
				}
			}
			nodeops.ApplyTabsInOrder(tc, node, contentByID, nil)
			if prevActive > 0 {
				tc.Select(prevActive)
			}
		} else if sc, ok := newW.(nodeops.StepContainer); ok {
			// Stepper: rebuild steps from children (labels ride on the child
			// nodes) and restore the shown step, so an inspector edit doesn't
			// snap the canvas back to step 0. Runs before installDesignerHooks
			// re-subscribes, so this restore doesn't fire a spurious selection.
			contentByID := map[string]core.Widget{}
			for _, docChild := range node.Children {
				for _, childCN := range c.nodes {
					if childCN.NodeID == docChild.ID {
						contentByID[docChild.ID] = childCN
						break
					}
				}
			}
			nodeops.ApplyStepsInOrder(sc, node, contentByID)
			if prevActive > 0 {
				sc.SetActiveStep(prevActive)
			}
		} else if as, ok := newW.(*inputs.AppShell); ok {
			contentByID := map[string]core.Widget{}
			for _, docChild := range node.Children {
				for _, childCN := range c.nodes {
					if childCN.NodeID == docChild.ID {
						contentByID[docChild.ID] = childCN
						break
					}
				}
			}
			prevActiveShell := -1
			if a, ok := n.Widget.(interface{ Active() int }); ok {
				prevActiveShell = a.Active()
			}
			for i, docChild := range node.Children {
				if w, ok := contentByID[docChild.ID]; ok {
					as.AddPage(nodeops.AppShellPageTitle(i), "", w)
				}
			}
			if prevActiveShell > 0 {
				as.Select(prevActiveShell)
			}
		} else if rb, ok := radioCardHost(newW); ok {
			// Card radio: rebuild each option's embedded content from the child
			// nodes (their cardIndex rides on the child props), so an inspector
			// edit to the radio doesn't drop the cards' contents.
			contentByID := map[string]core.Widget{}
			for _, docChild := range node.Children {
				for _, childCN := range c.nodes {
					if childCN.NodeID == docChild.ID {
						contentByID[docChild.ID] = childCN
						break
					}
				}
			}
			applyCardsInOrder(rb, node, contentByID)
		} else {
			for _, docChild := range node.Children {
				for _, childCN := range c.nodes {
					if childCN.NodeID == docChild.ID {
						newW.AddChild(childCN)
						break
					}
				}
			}
			c.stampSamplePreviews(newW, node)
		}
		c.applyStaticListSource(newW, node)
		c.applySeriesConfig(newW, node)
		c.applyBoardConfig(newW, node)
		c.applyGraphConfig(newW, node)
		c.applyUmlConfig(newW, node)
		c.applySchemaConfig(newW, node)
		c.applyConditionConfig(newW, node)
		// Release the discarded widget before swapping: an Editor spawns a
		// validator goroutine at construction and is never unmounted here,
		// so without an explicit Close every inspector edit leaks one.
		// Close is idempotent and Editor is currently the only canvas
		// widget implementing it, so a targeted assertion is safe.
		if c, ok := n.Widget.(interface{ Close() error }); ok && c != nil {
			_ = c.Close()
		}
		newW.SetParent(n)
		n.Widget = newW
		// The live widget changed under a possibly-visible toolbar: rebind
		// it (no-op when the widget is unchanged) so the bar never drives
		// a discarded editor.
		c.syncEditorToolbar()
		// Re-install designer affordances on the rebuilt widget — without
		// this an inspector edit (or a canvas add) would strip the "+" /
		// row-menu hooks off TabView / SidebarTabs / Tree / ButtonGroup.
		c.installDesignerHooks(n)
		// Card radio: reconcile its per-option Container nodes with the option
		// count, so switching Variant→Card or adding / removing options keeps
		// exactly one droppable container per card.
		c.ensureCardContainers(nodeID)
		c.relayout()
		c.Repaint()
		return
	}
}

// Children exposes the context menu (when visible) alongside the canvas
// nodes so the dispatcher can route clicks to it.
func (c *Canvas) Children() []core.Widget {
	out := c.BaseWidget.Children()
	if c.contextMenu != nil && c.contextMenu.IsOpen() {
		out = append(out, c.contextMenu)
	}
	if c.editorToolbar != nil {
		out = append(out, c.editorToolbar)
	}
	return out
}

// Draw delegates to BaseWidget for the canvas chrome and children, then
// paints overlay rings and the context menu on top.
func (c *Canvas) Draw(screen canvas.Surface) {
	c.BaseWidget.Draw(screen)
	// Overlay the "hidden" affordance on any node the user closed (Open=false)
	// that the designer force-revealed, before the selection/drop rings so a
	// selected hidden node still shows its ring on top.
	for _, n := range c.nodes {
		if c.nodeHiddenByOpenProp(n.NodeID) && n.NodeID != c.shownPart && c.partOf(n.NodeID) == c.shownPart {
			drawHiddenAffordance(screen, n.Bounds())
		}
	}
	// Skip the selection ring (and resize handle) while the selected node is
	// being move-dragged: it's pulled out of the layout, so the ring would
	// linger at its stale source position — an empty box that says nothing and
	// competes with the drop ghost, which already shows where the node lands.
	if sel := c.SelectedCanvasNode(); sel != nil && c.dragHiddenCN == nil {
		drawSelectionRing(screen, sel.Bounds())
		if rect, edge := c.handleRectFor(sel); edge != edgeNone {
			drawResizeHandle(screen, rect)
		}
	}
	// No ring around the whole drop-target container, and no dashed frame
	// around every droppable level: the transient inline placeholder (the
	// fake widget physically inserted at the drop index, or the dropGhost
	// outline when there's no live host) IS the drop affordance, and it sits
	// exactly where the widget will land. Painting a frame per container — or
	// a second ring at the parent's would-be-grown bounds — only littered the
	// surface with dotted lines that competed with the one landing cue.
	if !c.dropGhost.IsEmpty() {
		if c.dragGhost != nil && c.dragGhostParentID == "" {
			// Unhosted preview parked at the landing slot: it paints the real
			// widget plus the drop ring, so the cue is the same object the
			// inline path shows — just floating rather than in the flow.
			c.dragGhost.Draw(screen)
		} else {
			drawDropGhost(screen, c.dropGhost)
		}
	}
	if c.contextMenu != nil && c.contextMenu.IsOpen() {
		c.contextMenu.Draw(screen)
	}
	if c.editorToolbar != nil {
		c.editorToolbar.Draw(screen)
	}
}

// drawResizeHandle paints a filled square in the theme's primary color so
// the handle visually matches the selection ring (which uses the same
// token).
func drawResizeHandle(screen canvas.Surface, r render.Rect) {
	col := theme.Active().Tokens.Primary
	fillRect(screen, float64(r.X), float64(r.Y), float64(r.W), float64(r.H), col)
}

// drawSelectionRing paints a 2px accented border around r using the
// theme's primary token so the ring tracks any theme swap.
func drawSelectionRing(screen canvas.Surface, r render.Rect) {
	col := theme.Active().Tokens.Primary
	t := 2.0
	x, y, w, h := float64(r.X), float64(r.Y), float64(r.W), float64(r.H)
	fillRect(screen, x, y, w, t, col)
	fillRect(screen, x, y+h-t, w, t, col)
	fillRect(screen, x, y, t, h, col)
	fillRect(screen, x+w-t, y, t, h, col)
}

// premultAlpha returns c scaled to alpha a, keeping the result valid
// alpha-premultiplied RGBA (RGB scaled by a) so Ebiten blends it as a true
// translucent overlay rather than an additive wash.
func premultAlpha(c color.RGBA, a uint8) color.RGBA {
	return color.RGBA{
		R: uint8(uint16(c.R) * uint16(a) / 255),
		G: uint8(uint16(c.G) * uint16(a) / 255),
		B: uint8(uint16(c.B) * uint16(a) / 255),
		A: a,
	}
}

// drawHiddenAffordance marks a node the user has closed (Open=false) but the
// designer force-revealed so it stays selectable. It washes the widget out
// with a scrim, frames it with a dashed muted outline (distinct from the
// solid selection/drop rings), and stamps an eye-off badge in the top-right —
// so the node reads as "present in the layout but hidden at runtime."
func drawHiddenAffordance(screen canvas.Surface, r render.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	tok := theme.Active().Tokens
	// Light scrim: dim the widget so it reads as inactive while keeping its
	// content recognisable — the user still needs to see what the widget is.
	// color.RGBA is alpha-premultiplied (as Ebiten expects), so scale RGB by
	// the alpha instead of just lowering A, otherwise a bright surface token
	// renders as a near-white additive wash that erases the content.
	fillRect(screen, float64(r.X), float64(r.Y), float64(r.W), float64(r.H),
		premultAlpha(tok.SurfaceHighest, 0x66))
	drawDashedRect(screen, r, tok.OutlineVariant)

	// Eye-off badge, top-right.
	const badge = 18
	if icon := theme.Active().Icons.Get("visibility_off", badge-4); icon != nil {
		bx := r.X + r.W - badge - 2
		by := r.Y + 2
		chip := tok.SurfaceHighest
		chip.A = 0xFF
		render.DrawRoundedFilled(screen, render.Rect{X: bx, Y: by, W: badge, H: badge}, badge/2, chip)
		render.DrawIcon(screen, icon, bx+badge/2, by+badge/2, tok.OnSurfaceVariant)
	}
}

// drawDashedRect strokes a 1px dashed rectangle along r's edges in col. Used
// for the hidden-node affordance so it reads differently from the solid
// Primary selection ring and the dashed Primary-hover drop affordances.
func drawDashedRect(screen canvas.Surface, r render.Rect, col color.RGBA) {
	const dash, gap = 6, 4 // conformance:ignore custom-spacing -- dash-pattern rhythm, not spacing
	right, bottom := r.X+r.W, r.Y+r.H
	for x := r.X; x < right; x += dash + gap {
		w := dash
		if x+w > right {
			w = right - x
		}
		fillRect(screen, float64(x), float64(r.Y), float64(w), 1, col)
		fillRect(screen, float64(x), float64(bottom-1), float64(w), 1, col)
	}
	for y := r.Y; y < bottom; y += dash + gap {
		h := dash
		if y+h > bottom {
			h = bottom - y
		}
		fillRect(screen, float64(r.X), float64(y), 1, float64(h), col)
		fillRect(screen, float64(right-1), float64(y), 1, float64(h), col)
	}
}

// drawDropGhost paints a translucent fill plus a dashed outline at the rect
// a freshly-dropped widget would occupy — the placeholder shown when there's
// no live container to host the inline preview (e.g. a drop onto empty
// canvas). The dashed outline reads as transient, distinct from the solid
// Primary selection ring.
func drawDropGhost(screen canvas.Surface, r render.Rect) {
	tok := theme.Active().Tokens
	// Higher-alpha fill + a solid 3px frame so the landing spot reads clearly,
	// even as a thin insertion line on a light canvas (the old 1px dashed border
	// over a 33%-alpha fill was nearly invisible).
	x, y, w, h := float64(r.X), float64(r.Y), float64(r.W), float64(r.H)
	drop := render.HoverColor(tok.Primary)
	fillRect(screen, x, y, w, h, premultAlpha(drop, 0x66))
	drawRectOutline(screen, r, drop, 3)
}

// drawRectOutline paints a solid border of thickness t (px) along the inside
// edges of r.
func drawRectOutline(screen canvas.Surface, r render.Rect, col color.RGBA, t int) {
	if t < 1 {
		t = 1
	}
	ft := float64(t)
	x, y, w, h := float64(r.X), float64(r.Y), float64(r.W), float64(r.H)
	fillRect(screen, x, y, w, ft, col)
	fillRect(screen, x, y+h-ft, w, ft, col)
	fillRect(screen, x, y, ft, h, col)
	fillRect(screen, x+w-ft, y, ft, h, col)
}

// drawDropHighlight is the post-draw overlay used when the inline ghost
// renders a real preview widget: it tints the widget with a low-alpha
// Primary-hover fill and frames it with a dashed transient border, so the
// user reads "this is the widget that will land here, not yet committed."
// The dashed border distinguishes the placeholder from the solid selection
// ring so no separate drop-target box is needed.
func drawDropHighlight(screen canvas.Surface, r render.Rect) {
	drawDropTint(screen, r)
	drawDashedRect(screen, r, render.HoverColor(theme.Active().Tokens.Primary))
}

// drawDropTint paints just the low-alpha drop-indicator tint over the
// preview area, without a border. Used directly when the preview widget
// already paints its own distinctive border (Spacer's dashed pattern).
// color.RGBA is alpha-premultiplied (as Ebiten expects), so the tint scales
// RGB by the alpha — lowering only A on the bright Primary-hover tint would
// wash the preview toward that colour instead of tinting it.
func drawDropTint(screen canvas.Surface, r render.Rect) {
	x, y, w, h := float64(r.X), float64(r.Y), float64(r.W), float64(r.H)
	fillRect(screen, x, y, w, h, premultAlpha(render.HoverColor(theme.Active().Tokens.Primary), 0x16))
}

// Reset clears every canvas node and rebuilds the canvas from doc — used
// by File → New (with an empty doc) and File → Open (with a loaded doc).
// Without the rebuild, a freshly-opened document would show in the
// inspector but stay invisible on the canvas.
//
// Reset preserves the undo timeline by design: every internal caller
// (drop, move, delete, undo/redo itself) passes the live document, so
// history entries stay valid across the rebuild.
func (c *Canvas) Reset(doc *models.Document) {
	// Capture scroll offsets before tearing down the tree: rebuilding
	// re-materializes every container fresh at offset 0, which would fling a
	// scrolled page (e.g. the long Theme page) back to the top on every drop,
	// move, or undo. Restored after relayout, once metrics are current.
	savedScroll := c.scrollSnapshot()
	// Same story for tab hosts and Steppers: a rebuilt TabView / Stepper
	// defaults to its first page, so without restoring the shown index a drop /
	// move / undo would snap every such widget back to step / tab 0.
	savedActive := c.activeSnapshot()
	c.doc = doc
	c.nodes = nil
	c.selected = ""
	c.lastClickedID = ""
	c.movePressID = ""
	c.moveActive = false
	c.resizeDrag = nil
	// Rebuilding the tree tears down any in-flight move/resize drag. Drop the
	// mouse capture it held: when a move is driven by the DnD controller it
	// consumes the up-event, so the canvas's own OnMouseUp release never runs;
	// the move's drop then calls moveNode → Reset here. Without this release the
	// canvas stays captured and silently swallows every later click — including
	// the inspector tab.
	dispatch.ReleaseMouseFor(c)
	c.dropTarget = ""
	c.dropType = ""
	c.dropMoveID = ""
	c.dropIndex = 0
	c.dropGhost = render.Rect{}
	c.dragGhost = nil
	c.dragGhostParentID = ""
	c.discardHiddenMoveNode()
	// Rebuilt widgets carry the document's authored padding; any in-flight drag
	// frames are gone with the old widgets, so just drop the bookkeeping.
	c.dragFramesActive = false
	c.savedFrameStyles = nil
	c.savedSplitRatios = nil
	c.savedWrapperMin = nil
	c.dropExpandID = ""
	// Re-create the BaseWidget's children slice from scratch, keeping
	// the overlay itself for re-wrapping the fresh root.
	c.detachOverlay()
	c.BaseWidget.ClearChildren()
	// Materialize doc.Root itself as the single top-level canvas node so the
	// document always has exactly one root visible on the canvas. Force
	// stretch so the root fills the canvas regardless of its hint props.
	if cn := c.materializeNode(&doc.Root, ""); cn != nil {
		forceRootFill(cn)
	}
	c.ensureOverlay()
	// Card radios upgrade to a dense set of per-option Container nodes so every
	// card is a real droppable container. A no-op for docs that already carry
	// them (round-tripped saves), so no spurious diff on a plain load.
	c.ensureAllCardContainers()
	c.applyPart()
	c.relayout()
	// Restore active step / tab before scroll: SetActiveStep / Select relayouts
	// the host, so the scroll offsets are re-applied against final metrics.
	c.restoreActive(savedActive)
	c.restoreScroll(savedScroll)
	c.Repaint()
}

// Load swaps a different document into the canvas — the File → Open /
// File → New path when reusing a canvas. Unlike Reset (a rebuild that
// preserves undo), Load clears the timeline: pre-swap snapshots close
// over the old document and must not survive. The loaded document
// becomes the saved baseline, so the tab opens clean.
func (c *Canvas) Load(doc *models.Document) {
	c.Reset(doc)
	c.history.Clear()
	c.MarkSaved()
}

// forceRootFill pins the document root's wrapper to fill the canvas whatever
// its authored hint props say — the design surface is the page, so the root
// always spans it. Every path that (re)builds the root node must re-apply it:
// mirroring a freshly-constructed shell's (zero) hints onto the wrapper wipes
// the stretch, the root then shrinks to its content, and children laid out
// past the shrunken bounds stop hit-testing — HitTest requires a child's point
// to be inside its parent, so the lower half of a form silently goes dead.
func forceRootFill(cn *CanvasNode) {
	if cn == nil {
		return
	}
	cn.Base().Hints.StretchH = 1
	cn.Base().Hints.StretchV = 1
}

// ensureAllCardContainers reconciles per-option Container nodes for every Card
// radio on the canvas. IDs are snapshotted first because ensureCardContainers
// appends to c.nodes as it instantiates the inputs.
func (c *Canvas) ensureAllCardContainers() {
	var radioIDs []string
	for _, cn := range c.nodes {
		if _, ok := radioCardHost(cn.Widget); ok {
			radioIDs = append(radioIDs, cn.NodeID)
		}
	}
	for _, id := range radioIDs {
		c.ensureCardContainers(id)
	}
}

// canvasScrollable is the small contract a widget exposes to keep its scroll
// position across a Canvas.Reset rebuild — Container (OverflowAuto) and any
// other scroll-owning widget implement it.
type canvasScrollable interface {
	ScrollOffset() (x, y int)
	ScrollTo(x, y int)
}

// scrollSnapshot records each scrolled node's offset by ID, so Reset can put it
// back after rebuilding the tree. Only non-zero offsets are kept.
func (c *Canvas) scrollSnapshot() map[string][2]int {
	var out map[string][2]int
	for _, cn := range c.nodes {
		sc, ok := cn.Widget.(canvasScrollable)
		if !ok {
			continue
		}
		if x, y := sc.ScrollOffset(); x != 0 || y != 0 {
			if out == nil {
				out = map[string][2]int{}
			}
			out[cn.NodeID] = [2]int{x, y}
		}
	}
	return out
}

// restoreScroll re-applies offsets captured by scrollSnapshot. Call after
// relayout so each widget's scroll metrics are current — ScrollTo clamps to
// the (possibly changed) content extent.
func (c *Canvas) restoreScroll(saved map[string][2]int) {
	if len(saved) == 0 {
		return
	}
	for _, cn := range c.nodes {
		xy, ok := saved[cn.NodeID]
		if !ok {
			continue
		}
		if sc, isScroll := cn.Widget.(canvasScrollable); isScroll {
			sc.ScrollTo(xy[0], xy[1])
		}
	}
}

// activeSnapshot records the shown step / tab index of every Stepper and tab
// host on the canvas by node ID, so Reset can put it back after the rebuild.
// A freshly materialized Stepper / TabView defaults to index 0, so without this
// a structural edit (drop / move / undo) — which rebuilds through Reset — would
// snap every such widget back to its first page. Only non-zero indices are kept
// (0 is already the rebuilt default). The Stepper / TabView getter is the shared
// `Active() int` shape. Mirrors scrollSnapshot.
func (c *Canvas) activeSnapshot() map[string]int {
	var out map[string]int
	for _, cn := range c.nodes {
		a, ok := cn.Widget.(interface{ Active() int })
		if !ok {
			continue
		}
		if idx := a.Active(); idx > 0 {
			if out == nil {
				out = map[string]int{}
			}
			out[cn.NodeID] = idx
		}
	}
	return out
}

// restoreActive re-selects the step / tab captured by activeSnapshot, after the
// tree — including each host's deferred rail / step rebuild — is back. A saved
// index now out of range no-ops in the setter, leaving the widget on step 0
// (its target step was deleted by the edit). Mirrors restoreScroll.
func (c *Canvas) restoreActive(saved map[string]int) {
	if len(saved) == 0 {
		return
	}
	for _, cn := range c.nodes {
		idx, ok := saved[cn.NodeID]
		if !ok {
			continue
		}
		switch host := cn.Widget.(type) {
		case nodeops.TabContainer:
			host.Select(idx)
		case nodeops.StepContainer:
			host.SetActiveStep(idx)
		}
	}
}

// materializeNode builds a CanvasNode for an existing document node and
// nests it under parentNodeID (empty = direct canvas child). Recurses into
// node.Children so the full doc tree comes back on screen after a load.
// Mirrors the canvas-side bookkeeping in instantiate() but skips the
// doc.InsertChild call since the node is already in the document.
func (c *Canvas) materializeNode(node *models.NodeJSON, parentNodeID string) *CanvasNode {
	w := c.constructNodeWidget(node, parentNodeID)
	if w == nil {
		return nil
	}
	return c.mountMaterialized(node, parentNodeID, w)
}

// constructNodeWidget builds the live widget for node, or nil when the
// catalog does not know its type. An opaque node (a same-package constructor
// the catalog does not know) builds the real widget where the generated
// GlimmerFileBuilders tables hold its call key, else draws as the shared
// labelled placeholder, so it can be seen, selected, moved and deleted like
// any other node. The receiver id passed to the builder is the document
// root's id — what goread resolves <recv>.ID() to in this document — so a
// receiver-id builder's widget id carries the root id plus the file's suffix.
func (c *Canvas) constructNodeWidget(node *models.NodeJSON, parentNodeID string) core.Widget {
	if node.Type == sourcetrip.OpaqueType {
		recvID := ""
		if c.doc != nil {
			recvID = c.doc.Root.ID
		}
		if built := sourcetrip.ConstructOpaque(node.Props, recvID); built != nil {
			return built
		}
		return cards.OpaquePlaceholder(node)
	}
	entry := c.registry.Get(node.Type)
	if entry == nil {
		return nil
	}
	// Special case: when the document root is itself a project widget
	// (e.g. opening pages/main_page.glimmer.go shows MainPage as the root
	// of its own doc), construct it as a BaseWidget shell. Routing through
	// the project-widget Construct path would run New<Type>() and build
	// the page's full subtree from Go code — but the doc already carries
	// that subtree as child NodeJSONs, so materializing them on top would
	// stack two copies of every descendant. The shell lets the doc-side
	// children populate it cleanly. (Nested project widgets — e.g. a
	// Workflow placed inside MainPage — still go through their own
	// constructor as opaque atoms, which is the desired behaviour.)
	constructKey := entry.ConstructKey()
	isRootProjectWidget := parentNodeID == "" && node == &c.doc.Root && sourcetrip.IsProjectWidget(constructKey)
	if isRootProjectWidget {
		constructKey = catalog.RootRegistryKey
	}
	return sourcetrip.Construct(constructKey, node.ID, node.Props)
}

// mountMaterialized wraps w in its CanvasNode, nests it under parentNodeID
// and recurses into node's children (the second half of materializeNode).
func (c *Canvas) mountMaterialized(node *models.NodeJSON, parentNodeID string, w core.Widget) *CanvasNode {
	if base := w.Base(); base != nil {
		base.Resizable = false
	}
	// A Dialog renders its surface inline on the canvas (DesignMode) instead of
	// the no-op/overlay-only runtime path, so the user can lay out the modal's
	// body in place. This holds wherever it sits: a Dialog nested in a page is a
	// modal that page opens later, and it still has to be visible and editable
	// while it is being authored — closed, it draws nothing, reports no
	// children, and silently swallows every drop. Only the live widget is
	// touched; the document is unchanged, so what gets emitted and what runs are
	// unaffected. Toggled through a narrow interface to avoid a hard dependency
	// on the dialogs package.
	c.applyDesignSurface(w)
	cn := newCanvasNodeImpl(node, w,
		func(selID string) { c.armClickSelection(selID) },
		c.handleContextMenu,
		parentNodeID,
	)
	cn.isContainer = c.nodeAcceptsChildren(node.Type, w)
	cn.deferToOverlay = c.overlayDrawing
	if node.Type == sourcetrip.OpaqueType {
		// An opaque node hosts children only where the file adds them; with
		// none, it is not a drop target (the designer cannot know the call
		// builds a container).
		cn.isContainer = len(node.Children) > 0
	}
	c.attachOpenSourceHandler(cn, node.Type)
	if innerBase := w.Base(); innerBase != nil {
		cn.Base().Hints = innerBase.Hints
	}
	sourcetrip.ApplyHints(cn, node.Props)
	c.installDesignerHooks(cn)
	c.installMovePressHook(cn)
	c.nodes = append(c.nodes, cn)
	if parentNodeID == "" {
		c.BaseWidget.AddChild(cn)
		cn.SetParent(c)
	} else {
		for _, parentCN := range c.nodes {
			if parentCN.NodeID == parentNodeID {
				// Tab hosts get a dedicated rebuild pass at the end of
				// their own materializeNode call (ApplyTabsInOrder), so
				// children skip the auto-attach here — otherwise the
				// child would land as a tab in document order, ignoring
				// any spacer / action entries that should come before
				// it on the rail.
				if _, ok := parentCN.Widget.(nodeops.TabContainer); ok {
					_ = parentCN // attach deferred to the parent's ApplyTabsInOrder
					break
				}
				if _, ok := parentCN.Widget.(nodeops.StepContainer); ok {
					_ = parentCN // attach deferred to the parent's ApplyStepsInOrder
					break
				}
				if _, ok := parentCN.Widget.(*inputs.AppShell); ok {
					_ = parentCN // attach deferred to the parent's page rebuild
					break
				}
				if _, ok := radioCardHost(parentCN.Widget); ok {
					_ = parentCN // attach deferred to the parent's applyCardsInOrder
					break
				}
				parentCN.Widget.AddChild(cn)
				break
			}
		}
	}
	if _, isGraph := cn.Widget.(*graphs.Graph); !isGraph {
		for i := range node.Children {
			c.materializeNode(&node.Children[i], node.ID)
		}
	}
	// A graph's first doc child is its node template: a stamping prototype,
	// never a visible child — skipped above, so materializing it cannot
	// leave a phantom selectable node the graph never lays out or draws.
	// A bound stamping container previews its item template repeated with the
	// authored sample rows, after the real (selectable) template child.
	c.stampSamplePreviews(cn.Widget, node)
	// A widget that is a target of a shared static label list takes its options
	// from that list live on the canvas.
	c.applyStaticListSource(cn.Widget, node)
	c.applySeriesConfig(cn.Widget, node)
	c.applyBoardConfig(cn.Widget, node)
	c.applyGraphConfig(cn.Widget, node)
	c.applyUmlConfig(cn.Widget, node)
	c.applySchemaConfig(cn.Widget, node)
	c.applyConditionConfig(cn.Widget, node)
	// Tab hosts: after every child CanvasNode has been built, populate the
	// rail in rail-index order (spacers / actions interleaved with content
	// tabs). Other widget types had their children attached during the
	// recursive materializeNode calls above.
	if tc, ok := cn.Widget.(nodeops.TabContainer); ok {
		contentByID := map[string]core.Widget{}
		for _, docChild := range node.Children {
			for _, childCN := range c.nodes {
				if childCN.NodeID == docChild.ID {
					contentByID[docChild.ID] = childCN
					break
				}
			}
		}
		nodeops.ApplyTabsInOrder(tc, node, contentByID, nil)
	}
	// Stepper: same deferred rebuild, but each child is a step whose label
	// rides on the child node — no spacer / action interleaving.
	if sc, ok := cn.Widget.(nodeops.StepContainer); ok {
		contentByID := map[string]core.Widget{}
		for _, docChild := range node.Children {
			for _, childCN := range c.nodes {
				if childCN.NodeID == docChild.ID {
					contentByID[docChild.ID] = childCN
					break
				}
			}
		}
		nodeops.ApplyStepsInOrder(sc, node, contentByID)
	}
	// AppShell: rebuild pages from children in document order.
	if as, ok := cn.Widget.(*inputs.AppShell); ok {
		contentByID := map[string]core.Widget{}
		for _, docChild := range node.Children {
			for _, childCN := range c.nodes {
				if childCN.NodeID == docChild.ID {
					contentByID[docChild.ID] = childCN
					break
				}
			}
		}
		// Clear any pages the constructor seeded (none today) then add.
		// AppShell has no clear method, so rebuild by constructing fresh
		// happens only in refresh; here the widget is fresh, so just add.
		for i, docChild := range node.Children {
			if w, ok := contentByID[docChild.ID]; ok {
				as.AddPage(nodeops.AppShellPageTitle(i), "", w)
			}
		}
	}
	// Card radio: same deferred rebuild as Stepper — each child is an option
	// card's embedded content, wired into its bound option container.
	if rb, ok := radioCardHost(cn.Widget); ok {
		contentByID := map[string]core.Widget{}
		for _, docChild := range node.Children {
			for _, childCN := range c.nodes {
				if childCN.NodeID == docChild.ID {
					contentByID[docChild.ID] = childCN
					break
				}
			}
		}
		applyCardsInOrder(rb, node, contentByID)
	}
	return cn
}

// fillRect adapts the old ebitenutil.DrawRect(x,y,w,h) call shape to the Surface
// seam (added by the render-Surface flip).
func fillRect(s canvas.Surface, x, y, w, h float64, c color.RGBA) {
	s.FillRect(image.Rect(int(x), int(y), int(x+w), int(y+h)), c)
}

// The canvas hosts its document root inside an inputs.DrawOverlay, so a
// drawn mark is placed relative to the document root and stays on the
// same place of the document when the canvas scrolls or resizes. The
// overlay is a single child of the canvas; the root CanvasNode is its
// content. In the ReadOnly variant the overlay takes no input and the
// canvas edits exactly as before; in the Overlay variant with
// ToolSelect, presses that are not on a mark pass through to the
// document, and a drawing tool takes the pointer for a stroke.

// rootOverlayHost presents the document root to the overlay at the
// overlay's own size: DrawOverlay fits its content by natural aspect,
// so the host reports the overlay's laid-out bounds as its natural
// size and the content rectangle is the overlay's bounds — the root
// fills the canvas exactly as it did as a direct child.
type rootOverlayHost struct {
	*core.BaseWidget
	root *CanvasNode
}

func (h *rootOverlayHost) Measure(c render.Constraints) render.Size {
	if p := h.Parent(); p != nil {
		if b := p.Bounds(); b.W > 0 && b.H > 0 {
			return render.Size{W: b.W, H: b.H}
		}
	}
	if h.root != nil {
		return h.root.Measure(c)
	}
	return render.Size{W: 16, H: 16}
}

func (h *rootOverlayHost) Layout(r render.Rect) {
	if h.BaseWidget.LayoutEngine() != nil {
		h.BaseWidget.Layout(r)
		return
	}
	h.SetBounds(r)
	if h.root != nil {
		h.root.Layout(r)
	}
}

func (h *rootOverlayHost) Draw(s canvas.Surface) {
	if h.root != nil {
		h.root.Draw(s)
	}
}

func (h *rootOverlayHost) Children() []core.Widget {
	if h.root == nil {
		return h.BaseWidget.Children()
	}
	return []core.Widget{h.root}
}

func (h *rootOverlayHost) LayoutInputs() []core.Widget {
	if h.root == nil {
		return h.BaseWidget.LayoutInputs()
	}
	return []core.Widget{h.root}
}

func (c *Canvas) isDirectChild(w core.Widget) bool {
	for _, ch := range c.BaseWidget.Children() {
		if ch == w {
			return true
		}
	}
	return false
}

// rootCanvasNode returns the CanvasNode for the document root, or nil.
func (c *Canvas) rootCanvasNode() *CanvasNode {
	for _, n := range c.nodes {
		if n.ParentNodeID == "" {
			return n
		}
	}
	return nil
}

// ensureOverlay makes the overlay the canvas's child and the document
// root its content. It runs after every (re)materialisation of the
// tree, so a Reset rebuilds the same overlay around the fresh root.
func (c *Canvas) ensureOverlay() {
	if c.overlay == nil {
		c.overlay = inputs.NewDrawOverlay("canvas-overlay")
		c.subscribeOverlayOnce()
		c.overlay.SetVariant(inputs.DrawOverlayReadOnly)
		c.host = &rootOverlayHost{BaseWidget: core.NewBaseWidget("canvas-root-host")}
		c.host.SetSelf(c.host)
		c.host.SetLayout(layout.NewVerticalLayout(0))
	}
	root := c.rootCanvasNode()
	if root == nil {
		return
	}
	if c.isDirectChild(root) {
		c.BaseWidget.DetachChild(root)
	}
	if !c.isDirectChild(c.overlay) {
		c.BaseWidget.AddChild(c.overlay)
	}
	if c.host.root != root {
		if c.host.root != nil {
			c.host.RemoveChild(c.host.root)
		}
		c.host.root = root
		c.host.AddChild(root)
	}
	if c.overlay.Content() != core.Widget(c.host) {
		c.overlay.SetContent(c.host)
	}
}

// subscribeOverlayOnce wires the overlay's stroke signals exactly once,
// forwarding them to the handlers set with SetOnOverlayStroke etc. The
// Canvas owns the subscriptions (widgets is outside hand-wiring scope);
// a FileNotes bound to this overlay reads the forwarded events.
func (c *Canvas) subscribeOverlayOnce() {
	if c.overlaySubscribed || c.overlay == nil {
		return
	}
	c.overlaySubscribed = true
	c.overlay.SubscribeStrokeCommitted(func(s inputs.Stroke) {
		if c.onStrokeCommitted != nil {
			c.onStrokeCommitted(s)
		}
	})
	c.overlay.SubscribeMarkSelected(func(n int) {
		if c.onMarkSelected != nil {
			c.onMarkSelected(n)
		}
	})
	c.overlay.SubscribeStrokeErased(func(s inputs.Stroke) {
		if c.onStrokeErased != nil {
			c.onStrokeErased(s)
		}
	})
}

// SetOnOverlayStroke installs the handler for overlay stroke events.
func (c *Canvas) SetOnOverlayStroke(fn func(inputs.Stroke)) { c.onStrokeCommitted = fn }

// SetOnOverlayMark installs the handler for overlay mark-selection events.
func (c *Canvas) SetOnOverlayMark(fn func(int)) { c.onMarkSelected = fn }

// SetOnOverlayErase installs the handler for overlay stroke-erased events.
func (c *Canvas) SetOnOverlayErase(fn func(inputs.Stroke)) { c.onStrokeErased = fn }

// detachOverlay takes the overlay out of the canvas and drops its
// content without unmounting either, so Reset can rebuild the tree
// under the same overlay.
func (c *Canvas) detachOverlay() {
	if c.overlay == nil {
		return
	}
	if c.overlay.Content() != nil {
		c.overlay.SetContent(nil)
	}
	if c.isDirectChild(c.overlay) {
		c.BaseWidget.DetachChild(c.overlay)
	}
	if c.host != nil && c.host.root != nil {
		c.host.RemoveChild(c.host.root)
		c.host.root = nil
	}
}

// Overlay returns the canvas's draw overlay, or nil before the first
// materialisation.
func (c *Canvas) Overlay() *inputs.DrawOverlay { return c.overlay }

// overlayDrawing reports whether the overlay takes the pointer for a
// drawing tool (Pen, Arrow or Box). Canvas nodes consult it on press:
// while drawing, the press must reach the overlay, not select or start
// a move drag.
func (c *Canvas) overlayDrawing() bool {
	if c.overlay == nil || c.overlay.Variant == inputs.DrawOverlayReadOnly {
		return false
	}
	switch c.overlay.Tool() {
	case inputs.ToolPen, inputs.ToolArrow, inputs.ToolBox:
		return true
	}
	return false
}

// SetOverlayVariant switches the overlay between taking input and
// painting only. A nil overlay is a no-op.
func (c *Canvas) SetOverlayVariant(v inputs.DrawOverlayVariant) {
	if c.overlay != nil {
		c.overlay.SetVariant(v)
	}
}

// SetOverlayTool sets the overlay's active pointer tool.
func (c *Canvas) SetOverlayTool(t inputs.OverlayTool) {
	if c.overlay != nil {
		c.overlay.SetTool(t)
	}
}

// RootContent returns the document root's live widget, or nil.
func (c *Canvas) RootContent() core.Widget {
	if cn := c.rootCanvasNode(); cn != nil {
		return cn.Widget
	}
	return nil
}

// RenderSendPicture renders doc as the canvas shows it, with strokes
// painted over it, on the CPU rasteriser in the active theme, scaled so
// the longer side is at most 1600 px, as a PNG. It runs on a fresh
// materialisation of the document (the thumbnail path: cards.Materialize,
// PreviewTree, natural-height pinning, then a fresh DrawOverlay holding
// the root and the strokes), never on the live widget tree and never a
// subprocess or a screen grab. The strokes are the overlay's normalised
// strokes, so they land on the same place of the document at the
// picture's size.
func RenderSendPicture(doc *models.Document, registry *catalog.Registry, strokes []inputs.Stroke) []byte {
	if doc == nil || registry == nil {
		return nil
	}
	root := cards.Materialize(registry, doc)
	if root == nil {
		return nil
	}
	core.PreviewTree(root)
	const pw = pagedesign.PageViewportW
	pagedesign.PinNaturalHeights(root, pw)
	ph := root.Measure(render.Constraints{MaxW: pw}).H
	if ph > pagedesign.PageMaxH {
		ph = pagedesign.PageMaxH
	}
	if ph < 1 {
		ph = 1
	}
	ov := inputs.NewDrawOverlay("send-picture-overlay")
	ov.SetVariant(inputs.DrawOverlayReadOnly)
	ov.SetContent(root)
	if len(strokes) > 0 {
		ov.SetStrokes(strokes)
	}
	ov.Layout(render.Rect{X: 0, Y: 0, W: pw, H: ph})
	surf := canvas.NewCPUSurface(pw, ph)
	surf.FillRect(image.Rect(0, 0, pw, ph), theme.Active().Tokens.SurfaceDim)
	ov.Draw(surf)
	img := image.Image(surf.Image())
	if long := math.Max(float64(pw), float64(ph)); long > 1600 {
		scale := 1600 / long
		scaled := image.NewRGBA(image.Rect(0, 0, int(math.Round(float64(pw)*scale)), int(math.Round(float64(ph)*scale))))
		xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), xdraw.Over, nil)
		img = scaled
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
