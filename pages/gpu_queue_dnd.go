package pages

import (
	"fmt"

	"example.com/garnish/app/gpuqueue"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// gpuJobMIME is the drag payload for a GPU job row: the job key as a
// string. A private MIME, not the tree-rows one — the built-in intra-tree
// move would physically permute the tree, and this tree is server truth
// rendered, never locally edited.
const gpuJobMIME = "application/x-gpuqueue-job"

// gpuTreeDnD is the GPU page tree's drag delegate. A queued row can land in
// two ways, and only where the server will honour it:
//
//   - on a row of its own tier group — reorder, one gpu.move position call;
//   - on another resource's Queued group (its header, or a queued row
//     there) when that resource is among the job's fits — retarget, one
//     gpu.retarget call pinning the job to that card.
//
// Everywhere else — running rows, headers, rules, a resource the job does
// not fit — refuses at hover: no gap, no cursor, no drop. It owns no row
// state — rows and the backlog live on the page — so a poll rebuilding the
// tree mid-drag degrades to a refused drop, never a misplaced one.
//
// It satisfies inputs.TreeDnDDelegate, which forwards every drag/drop entry
// point here and runs no built-in fallback while registered.
type gpuTreeDnD struct {
	g    *GpuQueue
	tree *inputs.Tree
}

// Compile-time proof the delegate covers the full Tree DnD surface.
var _ inputs.TreeDnDDelegate = (*gpuTreeDnD)(nil)

// dragKeyOf maps a row node to a draggable job key: queued rows plus
// running rows. A running row lifts and follows the cursor like any row —
// the grab must work even where no drop site will take it — while planning
// still refuses every landing, since a running job is in no tier group.
// Headers and stale nodes refuse the grab itself.
func (d *gpuTreeDnD) dragKeyOf(n *inputs.TreeNode) (string, bool) {
	row, ok := d.g.rows[n]
	if !ok || (row.kind != gpuRowQueued && row.kind != gpuRowRunning) {
		return "", false
	}
	return row.key, true
}

// StartDrag arms a drag from a press on a job row — queued or running.
// Presses elsewhere (headers, empty body) refuse by returning nil. The
// press arrives in screen space; RowAt reads tree space.
func (d *gpuTreeDnD) StartDrag(at render.Point) *dnd.Payload {
	local := dispatch.CursorInWidgetSpace(d.tree, render.ScreenPoint(at))
	row := d.tree.RowAt(local)
	nodes := d.tree.VisibleNodes()
	if row < 0 || row >= len(nodes) {
		return nil
	}
	key, ok := d.dragKeyOf(nodes[row])
	if !ok {
		return nil
	}
	return &dnd.Payload{
		Type:  gpuJobMIME,
		Data:  key,
		Ghost: d.tree.RowDragGhost([]*inputs.TreeNode{nodes[row]}),
	}
}

// AcceptedTypes advertises only the job MIME: foreign payloads die at the
// dispatcher, never reaching a row.
func (d *gpuTreeDnD) AcceptedTypes() []string { return []string{gpuJobMIME} }

// OnDragEnter carries no state — acceptance is recomputed per Over so a
// rebuild between enter and drop cannot act on a stale target.
func (d *gpuTreeDnD) OnDragEnter(*core.DragEvent) {}

// OnDragOver accepts hovering exactly where a drop would commit. ev.Pos
// arrives tree-local, matching RowAt/RowCenterY.
func (d *gpuTreeDnD) OnDragOver(ev *core.DragEvent) {
	key, _ := ev.Payload.(string)
	ev.Accept = d.planAt(key, ev.Pos).kind != gpuDropNone
}

// OnDragLeave carries no state to clear.
func (d *gpuTreeDnD) OnDragLeave(*core.DragEvent) {}

// OnDrop commits a valid drop as one server call; the tree re-renders from
// the reply. An invalid target at commit time (the tree rebuilt mid-drag)
// refuses instead of placing the row somewhere it was never aimed.
func (d *gpuTreeDnD) OnDrop(ev *core.DropEvent) bool {
	key, _ := ev.Payload.(string)
	plan := d.planAt(key, ev.Pos)
	switch plan.kind {
	case gpuDropReorder:
		d.g.moveTo(key, plan.index)
	case gpuDropRetarget:
		d.g.retarget(key, plan.uuid, false, "")
	default:
		return false
	}
	return true
}

// planAt resolves a tree-local point to the plan for dragging key there.
func (d *gpuTreeDnD) planAt(key string, pos render.Point) gpuDropPlan {
	target, after, ok := d.targetAt(pos)
	if !ok {
		return gpuDropPlan{}
	}
	return d.g.planDrop(key, target, after)
}

// targetAt resolves a tree-local point to the row under it plus the
// Before/After zone split at the row's vertical centre. Past the last row
// resolves After it (drag-to-bottom lands at the back of that group); empty
// space anywhere else refuses.
func (d *gpuTreeDnD) targetAt(pos render.Point) (target gpuRow, after bool, ok bool) {
	nodes := d.tree.VisibleNodes()
	row := d.tree.RowAt(pos)
	if row < 0 {
		if len(nodes) == 0 {
			return gpuRow{}, false, false
		}
		last := nodes[len(nodes)-1]
		cy, ok := d.tree.RowCenterY(len(nodes) - 1)
		if !ok || pos.Y <= cy {
			return gpuRow{}, false, false
		}
		r, ok := d.g.rows[last]
		return r, true, ok
	}
	if row >= len(nodes) {
		return gpuRow{}, false, false
	}
	r, ok := d.g.rows[nodes[row]]
	if !ok {
		return gpuRow{}, false, false
	}
	cy, ok := d.tree.RowCenterY(row)
	if !ok {
		return gpuRow{}, false, false
	}
	return r, pos.Y >= cy, true
}

// gpuDropKind is what dropping a job on a row would do.
type gpuDropKind int

const (
	gpuDropNone gpuDropKind = iota
	gpuDropReorder
	gpuDropRetarget
)

// gpuDropPlan is the verdict on one drop: nothing, a reorder to a
// post-removal index within the job's group, or a retarget pinning the job
// to the card with uuid.
type gpuDropPlan struct {
	kind  gpuDropKind
	index int
	uuid  string
}

// planDrop decides what dragging key onto target (a row, with the
// before/after zone) does. A drop is offered only when the server will take
// it: the dragged job must be queued; a reorder needs the same tier group;
// a retarget needs the destination resource to be one the server's own
// fits say takes the job, and a card the job is not already under.
func (g *GpuQueue) planDrop(key string, target gpuRow, after bool) gpuDropPlan {
	job, ok := findQueued(g.view.Queued, key)
	if !ok {
		return gpuDropPlan{}
	}
	switch target.kind {
	case gpuRowQueued:
		if gpuSameScope(g.view.Queued, key, target.key) {
			if idx, ok := gpuReorderIndex(g.view.Queued, key, target.key, after); ok {
				return gpuDropPlan{kind: gpuDropReorder, index: idx}
			}
			return gpuDropPlan{}
		}
		return g.planRetarget(job, target.pool)
	case gpuRowGroup:
		if target.group == gpuGroupQueued {
			return g.planRetarget(job, target.pool)
		}
	}
	return gpuDropPlan{}
}

// planRetarget offers a retarget of job to pool when the job's fits say the
// resource takes it. The fit must carry the card's UUID — a pin names a
// card by the UUID, which survives the index reordering across reboots.
func (g *GpuQueue) planRetarget(job gpuqueue.QueuedJob, pool string) gpuDropPlan {
	if _, isCard := gpuCardOf(pool); !isCard {
		return gpuDropPlan{}
	}
	if pool == gpuPoolOfQueued(job, g.view) {
		return gpuDropPlan{}
	}
	for _, f := range job.Fits {
		if f.Resource == pool && f.OK && f.GPUUUID != "" {
			return gpuDropPlan{kind: gpuDropRetarget, uuid: f.GPUUUID}
		}
	}
	return gpuDropPlan{}
}

// gpuDropScope mirrors the server's move grouping for one backlog row:
// tier, lane, and pool (pinned card or the unpinned pool). The server
// compares the same triple (queue.go's poolOf plus its tier/lane scope),
// except UUID pins, which the server hashes per process — two UUID pins to
// one card group together here by UUID string, which can only refuse a drop
// the server would take when an index pin and a UUID pin name the same
// card. That refusal reads as "not movable" with a retry that also refuses;
// the way out is unpinning, not guessing.
func gpuDropScope(it gpuqueue.QueuedJob) string {
	pool := "any"
	if it.PinnedGPU {
		if it.GPUUUID != "" {
			pool = "uuid:" + it.GPUUUID
		} else {
			pool = fmt.Sprintf("idx:%d", it.GPU)
		}
	}
	return fmt.Sprintf("%d|%d|%s", it.Tier, it.Lane, pool)
}

// gpuSameScope reports whether dragged may be reordered against target:
// both queued, the same tier group, and not the same row.
func gpuSameScope(items []gpuqueue.QueuedJob, dragged, target string) bool {
	if dragged == "" || target == "" || dragged == target {
		return false
	}
	d, dok := findQueued(items, dragged)
	t, tok := findQueued(items, target)
	if !dok || !tok {
		return false
	}
	return gpuDropScope(d) == gpuDropScope(t)
}

// gpuReorderIndex maps a validated reorder to the server's post-removal
// insertion index: the target's position among its group without the
// dragged row, plus one for After. The server clamps the same way, so page
// and queue agree on where the row lands.
func gpuReorderIndex(items []gpuqueue.QueuedJob, dragged, target string, after bool) (int, bool) {
	d, ok := findQueued(items, dragged)
	if !ok {
		return 0, false
	}
	group := gpuDropScope(d)
	var without []string
	for _, it := range items {
		if gpuDropScope(it) == group && it.Key != dragged {
			without = append(without, it.Key)
		}
	}
	for i, k := range without {
		if k == target {
			if after {
				return i + 1, true
			}
			return i, true
		}
	}
	return 0, false
}
