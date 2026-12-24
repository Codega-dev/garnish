package pages

import (
	"strings"

	"example.com/garnish/app/workflowgraph"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// edgeGroupT is the route parameter for edge adornment groups: close
// to the source node, where the routing decision reads. Mid/target
// slots arrive by attaching more groups at other T values.
const edgeGroupT = 0.08

// edgeNodeGap is the uniform world-space gap between badge chrome and
// either endpoint node: groups float near their source node but never
// straddle its border, on every side alike. Measured chrome to chrome —
// the halo's transparent grab margin may cross the node, and the lit
// ring honestly shows that grab area. World-space like the frames
// themselves (see EdgeWidget.Clearance), so it holds the same gap
// relative to the card at every zoom. Deliberately world-space, not
// theme spacing: it scales with zoom by design.
const edgeNodeGap = 4 // conformance:ignore custom-spacing -- world-space chrome gap, scales with zoom by design

// edgeGroupGap is the resting pixel gap between badges inside one edge
// group. Badge buttons are Icon-variant at Small density, so each
// container hugs its glyph — the gap between button edges reads as the
// gap between glyphs. Kept tight (diagram adornments, not touch rails).
// Deliberately world-space, not theme spacing: it scales with zoom by
// design.
const edgeGroupGap = 4 // conformance:ignore custom-spacing -- world-space badge gap, scales with zoom by design

// outcomeIcon maps an outcome word to its badge glyph and tone: green
// check for success, red x for failure, dark-amber warning triangle for
// crash. Crash keeps the warning shape but reads it in the theme's
// Warning tone — a luminance-chosen dark amber that holds contrast on a
// white diagram, where a pure-yellow triangle would wash out. Failure
// keeps the red x: red stays reserved for the failed verdict.
// Every badge is icon-only (no text chips) — the word still rides the
// drag payload and the click selects the state, so nothing routable is
// lost. Matched case-insensitively so legacy keys ("Success") badge like
// their canonical form. Only trio words ever reach badges (buildEdgeGroups
// skips the rest); the default stays a neutral circled check so the
// mapping is total even for stale keys.
func outcomeIcon(word string) (icon string, tone theme.ColorToken) {
	switch strings.ToLower(word) {
	case "success":
		return theme.IconCheck, theme.ColorSuccess
	case "failure":
		return theme.IconClose, theme.ColorError
	case "crash":
		return theme.IconWarning, theme.ColorWarning
	default:
		return theme.IconCheckCircle, ""
	}
}

// isTrioWord reports whether word names a plugin-library outcome — the
// enforced handler vocabulary (see workflowgraph.OutcomeTrio). Stored
// outcome maps can carry stale custom keys; those build no badge (their
// routing stays stored verbatim, just unbadged) so a legacy word can
// never fan out another circled check beside the trio.
func isTrioWord(word string) bool {
	switch strings.ToLower(word) {
	case "success", "failure", "crash":
		return true
	}
	return false
}

// outcomeBadgeButton adds one icon-only outcome badge to grp and returns
// it. Badges are Icon-variant at Small density: each container hugs its
// 16px glyph (no per-side padding), so the group's edgeGroupGap reads as
// the glyph gap — and the circular hover/pressed wash is the visible
// interaction state (a Flat badge would shift only its tint, leaving
// hover invisible). Tone goes on the button's TextColor field (which the
// style overlay folds into every interaction state) — never only on the
// embedded label, whose themed fallback loses to the button's derived
// chrome. Crucially, the variant is (re-)set through the group after the
// tone: SetButtonVariant records the override (so later group rebuilds
// keep deriving Icon chrome instead of the group's Text variant) and
// re-runs the style bake, so a tone set after AddActionButton would
// otherwise sit inert until the next theme change.
func outcomeBadgeButton(grp *inputs.ButtonGroup, id, word string, onClick func()) *inputs.Button {
	btn := grp.AddActionButton(id, "", onClick)
	icon, tone := outcomeIcon(word)
	btn.SetStartIcon(icon)
	btn.IconSize = theme.Active().Tokens.Space(theme.IconUnitSm)
	if tone != "" {
		btn.TextColor = theme.TokenColor(tone)
	}
	grp.SetButtonVariant(btn, theme.ButtonIcon)
	return btn
}

// buildEdgeGroups creates one adornment group per edge that carries
// outcome icons, a guard icon, or both: outcome icons first, then the
// gate icon. Only trio words badge — stale custom keys in stored outcome
// maps are skipped (their routing stays stored, just unbadged). Edges
// with neither build nothing — except a computer state's first outgoing
// edge, which additionally shows any trio words (success/failure/crash)
// no edge routes, so every computer state displays the full trio split
// among (or on) its outgoing edges.
// edgeOut maps transition IDs to the outcome words routed through them
// (see workflowgraph.EdgeOutcomes).
func (w *Workflow) buildEdgeGroups(g workflowgraph.Graph, gr *graphs.Graph, edgeOut map[string][]string) {
	byName := make(map[string]string, len(g.States))
	for id, st := range g.States {
		byName[st.Name] = id
	}
	w.edgeGroups = make(map[string]*inputs.ButtonGroup)
	w.edgeHalos = make(map[string]*dropHalo)
	// Complete the trio per computer state before grouping: routed words
	// stay split across their edges; unrouted trio words join the state's
	// first outgoing edge. Human states keep routed words only.
	wordsByEdge := make(map[string][]string, len(g.Edges))
	firstEdge := map[string]string{}
	for _, tr := range g.Edges {
		fromID := byName[tr.From]
		toID := byName[tr.To]
		if fromID == "" || toID == "" {
			continue
		}
		if _, ok := firstEdge[fromID]; !ok {
			firstEdge[fromID] = tr.ID
		}
		// Badge trio words only: stale custom keys never reach a
		// badge (see isTrioWord).
		var trio []string
		for _, word := range edgeOut[tr.ID] {
			if isTrioWord(word) {
				trio = append(trio, word)
			}
		}
		wordsByEdge[tr.ID] = trio
	}
	for fromID, edgeID := range firstEdge {
		if !workflowgraph.IsComputerKind(g.States[fromID].Kind) {
			continue
		}
		var routed []string
		for _, tr := range g.Edges {
			if byName[tr.From] != fromID {
				continue
			}
			routed = append(routed, wordsByEdge[tr.ID]...)
		}
		if missing := workflowgraph.TrioWords(routed); len(missing) > 0 {
			wordsByEdge[edgeID] = append(wordsByEdge[edgeID], missing...)
		}
	}
	// Parallel moves share one T: the graph's edge-widget clearance
	// resolver queues same-pair frames toward the target, so parallel
	// badges never stack without a page-side stagger.
	for _, tr := range g.Edges {
		words := wordsByEdge[tr.ID]
		if len(words) == 0 && tr.Guard == "" {
			continue
		}
		fromID := byName[tr.From]
		toID := byName[tr.To]
		if fromID == "" || toID == "" {
			continue
		}
		t := edgeGroupT
		grp := inputs.NewToolbarGroup("edgegrp-"+tr.ID, false)
		// Tight badge row: Icon-variant containers hug their glyphs, so
		// this gap is the glyph gap. Positive gap also drops the
		// connected-corner styling (each badge keeps its own circle).
		grp.Gap = edgeGroupGap
		w.edgeGroups[tr.ID] = grp
		for _, word := range words {
			outcomeBadgeButton(grp, "edgegrp-"+tr.ID+"-"+word, word, func() {
				w.selectStateNode(fromID)
			})
		}
		grp.SetDragSource(w.outcomeDragSource(grp, fromID, words))
		// Every move carries a gate badge — guarded or not. The shield
		// opens the move's guard in the side panel; an unguarded move
		// opens a blank editor, so arming it is one click, not a hunt
		// for where guards live.
		gate := grp.AddActionButton("edgegrp-"+tr.ID+"-gate", "", func() {
			w.openGuardGUI(fromID, tr.ID)
		})
		gate.SetStartIcon(theme.IconSecurity)
		gate.IconSize = theme.Active().Tokens.Space(theme.IconUnitSm)
		// Same Icon-variant badge treatment as the outcome badges:
		// compact container, visible hover wash, survives rebuilds.
		grp.SetButtonVariant(gate, theme.ButtonIcon)
		// Drops land on the halo wrapper, not the group: the badges are
		// dense 16px glyphs and a same-size target turns reroutes into
		// pixel hunts that die silently off-target. The halo centers
		// the group in transparent grab margin (constant world px, so
		// it scales with the diagram) and owns the single drop wiring:
		// every point in the group is inside the halo, so badge hits
		// walk up to it too.
		halo := newDropHalo("edgegrp-"+tr.ID+"-halo", grp, edgeDropHaloPx,
			[]string{workflowgraph.OutcomeMime(fromID)},
			func(ev *core.DropEvent) bool {
				return w.commitOutcomeDrop(fromID, toID, ev)
			})
		// Scope the halo to its owning state: syncDropArming arms only
		// the halos whose scope matches the live drag's origin, so the
		// diagram teaches the same-state rule instead of letting every
		// halo light up and every cross-state release die silently.
		halo.from = fromID
		w.edgeHalos[tr.ID] = halo
		_ = gr.AddEdgeWidget(&graphs.EdgeWidget{
			ID:     "edgegrp-" + tr.ID,
			EdgeID: tr.ID,
			T:      t,
			Widget: halo,
			// World-space clearance: the frame keeps this gap from
			// both endpoint cards and from earlier same-pair frames,
			// so badges hold the same gap relative to the card at
			// every zoom and parallel moves queue without stacking.
			Clearance: edgeNodeGap,
		})
	}
}

// edgeDropHaloPx is the transparent grab margin around each edge badge
// group, in world px. Dense diagram adornments need it: without margin
// a release a few pixels off a 16px badge hits route line or background
// and the reroute silently never happens.
const edgeDropHaloPx = 12

// dropHalo centers one badge group inside transparent hit padding and
// owns its drop wiring. At rest it paints nothing itself (only the
// child group shows); while a compatible drag hovers it draws a solid
// Primary ring, and while a compatible drag is active elsewhere it draws
// a faint ring — so the diagram teaches which halos accept before the
// user has to guess. Centers the group at its natural size so resting
// visuals are byte-identical with or without the wrapper.
type dropHalo struct {
	*core.BaseWidget
	halo    int
	content *inputs.Container
	group   *inputs.ButtonGroup
	from    string // owning state ID: the outcome scope this halo accepts
	mimes   []string
	onDrop  func(*core.DropEvent) bool
	// hovered is set while a compatible drag is over this halo;
	// armed while a compatible drag is active anywhere. Both repaint
	// on change only, so steady-state frames cost two compares.
	hovered bool
	armed   bool
}

func newDropHalo(id string, grp *inputs.ButtonGroup, halo int, mimes []string, onDrop func(*core.DropEvent) bool) *dropHalo {
	d := &dropHalo{
		BaseWidget: core.NewBaseWidget(id),
		halo:       halo,
		group:      grp,
		mimes:      append([]string(nil), mimes...),
		onDrop:     onDrop,
	}

	// SetSelf so AddChild parents the content Container to the halo
	// wrapper itself (not its inner BaseWidget): drop delivery walks
	// button → group → content → halo via Parent(), and without this the
	// walk stops at the inner BaseWidget — which implements no
	// DropTarget — so badge hits never resolve (releases over group
	// padding, which hit the halo directly, still worked, hiding the
	// break). findAcceptingTarget skips the Container, which is no
	// DropTarget, so the walk still lands on the halo.
	d.SetSelf(d)
	d.Build()
	d.content = core.FindByID(d, id+".content").(*inputs.Container)
	d.content.SetContent(grp)
	return d
}

func (d *dropHalo) Measure(c render.Constraints) render.Size {
	sz := d.group.Measure(render.Constraints{})
	return d.ClampToHints(render.Size{W: sz.W + 2*d.halo, H: sz.H + 2*d.halo}, c)
}

func (d *dropHalo) Layout(r render.Rect) {
	d.SetBounds(r)
	sz := d.group.Measure(render.Constraints{})
	x := r.X + (r.W-sz.W)/2
	if x < r.X {
		x = r.X
	}
	y := r.Y + (r.H-sz.H)/2
	if y < r.Y {
		y = r.Y
	}
	d.content.Layout(render.Rect{X: x, Y: y, W: sz.W, H: sz.H})
}

// Draw paints the wrapped group, plus the drop-guidance ring while a
// compatible drag hovers (solid Primary) or is active elsewhere (faint
// Primary, set by syncDropArming). The ring follows the halo bounds —
// the actual grab area — not the badge row, so what lights up is what
// accepts the release.
func (d *dropHalo) Draw(s canvas.Surface) {
	d.BaseWidget.Draw(s)
	if !d.hovered && !d.armed {
		return
	}
	cards.DrawDropRing(s, d, d.Bounds(), d.hovered)
}

// setHovered flips the hover ring, repainting only on change. Called
// from the DropTarget enter/leave/drop transitions (the controller only
// fires those on change, so this is steady-state quiet).
func (d *dropHalo) setHovered(hovered bool) {
	if d.hovered == hovered {
		return
	}
	d.hovered = hovered
	d.Repaint()
}

// setArmed flips the armed ring, repainting only on change. Called
// from syncDropArming every frame — the early-out keeps IconSize-style
// relayout storms off the steady-state path.
func (d *dropHalo) setArmed(armed bool) {
	if d.armed == armed {
		return
	}
	d.armed = armed
	d.Repaint()
}

// AcceptedTypes implements dnd.DropTarget.
func (d *dropHalo) AcceptedTypes() []string { return d.mimes }

// OnDragEnter implements dnd.DropTarget: lights the hover ring. The
// controller only calls this when this halo becomes the current target,
// so a compatible type over the halo is always a legal hover.
func (d *dropHalo) OnDragEnter(_ *core.DragEvent) { d.setHovered(true) }

// OnDragOver implements dnd.DropTarget: auto-accept, mirroring the
// group's former wiring.
func (d *dropHalo) OnDragOver(ev *core.DragEvent) { ev.Accept = true }

// OnDragLeave implements dnd.DropTarget: drops the hover ring.
func (d *dropHalo) OnDragLeave(_ *core.DragEvent) { d.setHovered(false) }

// OnDrop implements dnd.DropTarget: drops the hover ring and delegates
// to the host callback. A nil callback rejects.
func (d *dropHalo) OnDrop(ev *core.DropEvent) bool {
	d.setHovered(false)
	if d.onDrop == nil {
		return false
	}
	return d.onDrop(ev)
}

// outcomeDrag reports the live outcome drag's origin state and word,
// or "" when no outcome drag is active. Reads the active payload (the same
// path the gesture harness drives); a missing payload or a non-outcome
// payload reads as inactive. Shared by drop arming and the drag hint.
func (w *Workflow) outcomeDrag() (origin, word string) {
	p := dnd.ActivePayload()
	if p == nil {
		return "", ""
	}
	if id, ok := workflowgraph.OutcomeMimeState(p.Type); ok {
		origin = id
		word, _ = p.Data.(string)
	}
	return origin, word
}

// syncDropArming lights every halo that can accept the live drag —
// same-state halos only, so the diagram teaches the scoping rule
// instead of letting cross-state releases die silently with no
// feedback. A missing or non-outcome payload disarms everything. setArmed repaints only on change, so
// steady-state frames are a map walk plus compares. Runs from Update.
func (w *Workflow) syncDropArming() {
	origin, word := w.outcomeDrag()
	for _, halo := range w.edgeHalos {
		if halo == nil {
			continue
		}
		halo.setArmed(origin != "" && halo.from == origin)
	}
	// Cards arm for connected foreign origins only: a badge dropped
	// on its own state would be a self-route, and one dropped on an
	// unconnected state has no move to reroute along — so the origin
	// card and every unconnected card stay dark while connected
	// targets light.
	for id, card := range w.stateCards {
		if card == nil {
			continue
		}
		card.SetArmed(origin != "" && origin != id && w.outcomeTargets[origin][id])
	}
	// Narrate the drag start on the status line: the rising edge of an
	// outcome drag names the word, its owning state, and where a
	// release will land. Commits overwrite this with Saving…/Saved, so
	// a lingering hint after release means the drop never landed.
	active := origin != ""
	if active && !w.dragHinted {
		name := origin
		if st, ok := w.graphData.States[origin]; ok {
			name = st.Name
		}
		if word == "" {
			word = "outcome"
		}
		w.setStatus("Dragging '" + word + "' from " + name + " — lit halos and cards accept the drop.")
	}
	w.dragHinted = active
}

// edgeGroupVertical reports whether the adornment group on a src→dst edge
// should stack vertically: only when the edge runs side to side (both
// endpoints leave/enter the left/right sides). Top/bottom edges keep the
// default horizontal row, which reads along the vertical flow instead of
// across it.
func edgeGroupVertical(src, dst graphs.GraphNode) bool {
	return src.X+src.W <= dst.X || dst.X+dst.W <= src.X
}

// orientEdgeGroups sets each adornment group's orientation from the
// arranged node geometry: groups on side-running edges stack vertically,
// everything else stays horizontal. Runs after AutoArrange (positions are
// unknown while groups build); the pending fit's relayout picks up the
// remeasured sizes before paint.
func (w *Workflow) orientEdgeGroups(g workflowgraph.Graph, gr *graphs.Graph) {
	byID := make(map[string]*graphs.GraphNode, len(g.States))
	for _, n := range gr.Nodes() {
		byID[n.NodeID] = n
	}
	byName := make(map[string]string, len(g.States))
	for id, st := range g.States {
		byName[st.Name] = id
	}
	for _, tr := range g.Edges {
		grp := w.edgeGroups[tr.ID]
		src := byID[byName[tr.From]]
		dst := byID[byName[tr.To]]
		if grp == nil || src == nil || dst == nil {
			continue
		}
		if vertical := edgeGroupVertical(*src, *dst); grp.Vertical != vertical {
			grp.Vertical = vertical
			// Re-seat connected corners for the new axis; the field
			// alone leaves stale rounding (and stale tone snapshots
			// from the other orientation).
			grp.RefreshConnectedStyles()
			// The hosted widget's natural size changed: re-measure
			// the frame so its world-space rect and clearance
			// seating track the new orientation.
			gr.InvalidateEdgeWidgetSize("edgegrp-" + tr.ID)
		}
	}
}

// member index back to the outcome word, gate and spacers vetoed (nil).
// The MIME carries the origin state so same-state matching falls out of
// type matching with no host hooks. The ghost is the button's own
// rendered image — composing, never hand-drawing.
func (w *Workflow) outcomeDragSource(grp *inputs.ButtonGroup, fromID string, words []string) func(int) *dnd.Payload {
	return func(idx int) *dnd.Payload {
		if idx < 0 || idx >= len(words) {
			return nil
		}
		p := &dnd.Payload{
			Type: workflowgraph.OutcomeMime(fromID),
			Data: words[idx],
		}
		if btn := grp.Button(idx); btn != nil && btn.Base() != nil {
			p.Ghost = btn.Base().CacheImage()
		}
		return p
	}
}

// commitOutcomeDrop reroutes one outcome onto the drop edge's target
// state and persists through the policy save flow. Unknown payloads
// reject; dropping home accepts without churning a save — but says so,
// so a release back onto its own cluster never reads as a dead drop.
func (w *Workflow) commitOutcomeDrop(fromID, toID string, ev *core.DropEvent) bool {
	word, _ := ev.Payload.(string)
	if word == "" {
		return false
	}
	st, ok := w.graphData.States[fromID]
	if !ok {
		return false
	}
	if st.Outcomes[word] == toID {
		name := toID
		if target, ok := w.graphData.States[toID]; ok {
			name = target.Name
		}
		w.setStatus("'" + word + "' already routes to " + name + " — drop it on an edge elsewhere to reroute.")
		return true
	}
	// Outcomes reroute along existing moves only: without this guard a
	// card drop could persist a route the diagram cannot draw (badges
	// render on edges, so an edgeless route would vanish while stored).
	if !w.outcomeTargets[fromID][toID] {
		toName := toID
		if target, ok := w.graphData.States[toID]; ok {
			toName = target.Name
		}
		w.setStatus("'" + word + "' can't route to " + toName + " — no move connects them.")
		return false
	}
	b := workflowgraph.BindingOf(st)
	if b.Outcomes == nil {
		b.Outcomes = map[string]string{}
	}
	b.Outcomes[word] = toID
	w.onStateBindingChanged(fromID, b)
	return true
}

// selectStateNode selects exactly one node: the click target for outcome
// and gate icons alike.
func (w *Workflow) selectStateNode(nodeID string) {
	gr := w.graph()
	if gr == nil {
		return
	}
	gr.ClearSelection()
	gr.SetSelected(nodeID, true)
}

// openGuardGUI selects the gate's state and expands that transition's
// guard editor in the side panel. Selection populates the panel
// synchronously, so expanding after selecting lands on live content.
func (w *Workflow) openGuardGUI(nodeID, transitionID string) {
	w.selectStateNode(nodeID)
	if w.panel != nil {
		w.panel.ExpandGuard(transitionID)
	}
}
