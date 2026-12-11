package pages

import (
	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/uml"
)

// MIME types for UML palette drags. Naming convention:
// "application/x-garnish-uml-<kind>" so the dispatcher routes drops to
// the right factory.
const (
	UMLMimeTable  = "application/x-garnish-uml-table"
	UMLMimeBlob   = "application/x-garnish-uml-blob"
	UMLMimeFile   = "application/x-garnish-uml-file"
	UMLMimeSeries = "application/x-garnish-uml-series"
	UMLMimeTenant = "application/x-garnish-uml-tenant"
)

// UMLBinder owns the bidirectional wiring between a uml.Diagram and a
// models.Document's Tables / Blobs / Files / Tenants / References.
//
// One binder per Diagram. The binder holds factories that mutate doc on
// drop, subscribers that sync GraphNode positions back into doc, and a
// rebuild callback used when an editable card grows or shrinks rows.
//
// **invariant:** doc is non-nil for the binder's whole life. Every lookup and
// every drop factory walks its slices, and the shell hands over a nil document
// whenever the last canvas tab closes, so nil is absorbed at the boundary
// rather than guarded against at each of a few dozen use sites.
type UMLBinder struct {
	diagram       *uml.Diagram
	doc           *models.Document
	onMutate      func()
	confirmDelete func(message string, onConfirm func())

	// quiet suppresses onMutate while a programmatic change is applied. See Quiet.
	quiet bool

	// seedFailures holds one message per node the last seedFromDocument could
	// not add to the graph. It is the page's only evidence that the document
	// and the canvas disagree — without it a rejected node is indistinguishable
	// from one that was never there.
	seedFailures []string

	// edgeWayKeys maps live graph EdgeIDs to their semantic waypoint key
	// (see waypointKey): graph EdgeIDs are re-seeded fresh on every load
	// and cannot be persisted, so the binder resolves them once — at
	// seed/apply time and on every waypoint event — and drops the entry
	// when the edge is removed.
	edgeWayKeys map[string]waypointKey
}

// SeedFailures returns the nodes the last SetDocument could not draw, one
// message each. Empty when the whole document reached the canvas.
func (b *UMLBinder) SeedFailures() []string { return b.seedFailures }

// Quiet runs fn with mutation notifications suppressed. Model updates still
// happen — only the "the user changed something, save the project" signal is
// withheld.
//
// A layout this code computed itself is not an edit. Auto-arrange moves every
// node, and each move otherwise fires onMutate, so arranging 33 tables ran 33
// full project saves; on an untitled canvas that writes a new page into the
// project directory and regenerates its sources, and the resulting document
// churn tore the diagram down faster than it could be drawn.
func (b *UMLBinder) Quiet(fn func()) {
	prev := b.quiet
	b.quiet = true
	defer func() { b.quiet = prev }()
	fn()
}

// mutated fires the shell's save hook unless notifications are suppressed.
func (b *UMLBinder) mutated() {
	if b.quiet || b.onMutate == nil {
		return
	}
	b.onMutate()
}

// NewUMLBinder registers the four palette kinds, wires reparent / move
// subscribers, and connects OnEdgeCreated. It also seeds the diagram
// from the document's existing slices so opening a saved project
// re-renders the previous state. confirmDelete, when non-nil, is used by
// the per-card delete affordance to surface a confirmation before any
// node is removed; pass nil to skip the affordance entirely.
func NewUMLBinder(
	d *uml.Diagram,
	doc *models.Document,
	onMutate func(),
	confirmDelete func(message string, onConfirm func()),
) *UMLBinder {
	b := &UMLBinder{
		diagram:       d,
		doc:           orEmptyDoc(doc),
		onMutate:      onMutate,
		confirmDelete: confirmDelete,
	}
	b.registerKinds()
	b.wireSubscribers()
	b.seedFromDocument()
	return b
}

// SetDocument replaces the bound document and re-seeds the diagram.
// Called by the shell when a file-open swaps s.doc. A nil document clears the
// diagram — see the type's doc invariant.
func (b *UMLBinder) SetDocument(doc *models.Document) {
	b.doc = orEmptyDoc(doc)
	b.clearDiagram()
	b.seedFromDocument()
}

// orEmptyDoc substitutes a scratch document for nil so the binder's invariant
// holds. Designer publishes a nil document when the last canvas tab closes;
// binding a placeholder makes that a blank diagram rather than a crash on the
// next lookup.
func orEmptyDoc(doc *models.Document) *models.Document {
	if doc != nil {
		return doc
	}
	return models.New()
}

func (b *UMLBinder) callbacks() cards.CardCallbacks {
	return cards.CardCallbacks{
		OnMutate:        b.mutated,
		OnRebuild:       b.replaceNodeWidget,
		OnRequestDelete: b.requestDelete,
		OnRename: func(nodeID, name string) {
			if n := b.diagram.Graph().Node(nodeID); n != nil {
				n.Label = name
			}
		},
	}
}

func (b *UMLBinder) replaceNodeWidget(nodeID string, w core.Widget) {
	b.diagram.Graph().SetNodeWidget(nodeID, w)
}

// requestDelete is wired into every card's OnDelete affordance. Surfaces
// a confirmation through the shell-supplied dialog and, on confirm, drops
// the node from both the project document and the live graph. Falls back
// to immediate deletion if no confirm callback was supplied — this keeps
// tests that don't install a dialog from blocking on UI.
func (b *UMLBinder) requestDelete(nodeID, name string) {
	confirm := func() { b.deleteNode(nodeID) }
	if b.confirmDelete == nil {
		confirm()
		return
	}
	displayName := name
	if displayName == "" {
		displayName = "this node"
	}
	b.confirmDelete("Delete "+displayName+"?", confirm)
}

// deleteNode drops nodeID from both the document and the diagram. Edges
// referencing the node are cascade-removed by the graph; doc.References
// are filtered to match. Idempotent if the node is already gone.
func (b *UMLBinder) deleteNode(nodeID string) {
	b.removeFromDoc(nodeID)
	b.diagram.Graph().RemoveNode(nodeID)
	b.mutated()
}

// removeFromDoc strips nodeID from whichever per-kind slice owns it and
// drops any References touching it. Stays in sync with the slices the
// binder seeds from in seedFromDocument.
func (b *UMLBinder) removeFromDoc(nodeID string) {
	b.doc.Tables = filterTablesOut(b.doc.Tables, nodeID)
	b.doc.Blobs = filterBlobsOut(b.doc.Blobs, nodeID)
	b.doc.Files = filterFilesOut(b.doc.Files, nodeID)
	b.doc.Series = filterSeriesOut(b.doc.Series, nodeID)
	b.doc.Tenants = filterTenantsOut(b.doc.Tenants, nodeID)
	b.doc.References = filterReferencesOut(b.doc.References, nodeID)
	b.doc.EdgeWaypoints = filterWaypointsOut(b.doc.EdgeWaypoints, nodeID)
}

func filterTablesOut(in []models.Table, id string) []models.Table {
	out := in[:0]
	for _, t := range in {
		if t.NodeID != id {
			out = append(out, t)
		}
	}
	return out
}

func filterBlobsOut(in []models.BlobNode, id string) []models.BlobNode {
	out := in[:0]
	for _, b := range in {
		if b.NodeID != id {
			out = append(out, b)
		}
	}
	return out
}

func filterFilesOut(in []models.File, id string) []models.File {
	out := in[:0]
	for _, f := range in {
		if f.NodeID != id {
			out = append(out, f)
		}
	}
	return out
}

func filterSeriesOut(in []models.Series, id string) []models.Series {
	out := in[:0]
	for _, s := range in {
		if s.NodeID != id {
			out = append(out, s)
		}
	}
	return out
}

func filterTenantsOut(in []models.Tenant, id string) []models.Tenant {
	out := in[:0]
	for _, t := range in {
		if t.NodeID != id {
			out = append(out, t)
		}
	}
	return out
}

func filterReferencesOut(in []models.Reference, id string) []models.Reference {
	out := in[:0]
	for _, r := range in {
		if r.FromNodeID != id && r.ToNodeID != id {
			out = append(out, r)
		}
	}
	return out
}

func (b *UMLBinder) registerKinds() {
	cb := b.callbacks()

	b.diagram.RegisterNodeKind(uml.NodeKind{
		Mime:     UMLMimeTable,
		Label:    "Table",
		IconName: theme.IconTableRows,
		Factory: func(id string) *graphs.GraphNode {
			initial := models.Table{NodeID: id, Name: "Table"}
			b.doc.Tables = append(b.doc.Tables, initial)
			nodeID := id
			return &graphs.GraphNode{
				NodeID:   id,
				Widget:   cards.BuildTableCard(initial, func() *models.Table { return b.findTable(nodeID) }, cb),
				Label:    initial.Name,
				UserData: nodeID,
			}
		},
	})

	b.diagram.RegisterNodeKind(uml.NodeKind{
		Mime:     UMLMimeBlob,
		Label:    "Blob",
		IconName: theme.IconGrain,
		Factory: func(id string) *graphs.GraphNode {
			d := models.BlobNode{NodeID: id, Name: "Blob"}
			b.doc.Blobs = append(b.doc.Blobs, d)
			dp := &b.doc.Blobs[len(b.doc.Blobs)-1]
			return &graphs.GraphNode{
				NodeID:   id,
				Widget:   cards.BuildBlobCard(dp, cb),
				Label:    dp.Name,
				UserData: dp,
			}
		},
	})

	b.diagram.RegisterNodeKind(uml.NodeKind{
		Mime:     UMLMimeFile,
		Label:    "File",
		IconName: theme.IconFile,
		Factory: func(id string) *graphs.GraphNode {
			f := models.File{NodeID: id, Name: "File"}
			b.doc.Files = append(b.doc.Files, f)
			fp := &b.doc.Files[len(b.doc.Files)-1]
			return &graphs.GraphNode{
				NodeID:   id,
				Widget:   cards.BuildFileCard(fp, cb),
				Label:    fp.Name,
				UserData: fp,
			}
		},
	})

	b.diagram.RegisterNodeKind(uml.NodeKind{
		Mime:     UMLMimeSeries,
		Label:    "Series",
		IconName: theme.IconTimeline,
		Factory: func(id string) *graphs.GraphNode {
			s := models.Series{NodeID: id, Name: "Series"}
			b.doc.Series = append(b.doc.Series, s)
			sp := &b.doc.Series[len(b.doc.Series)-1]
			return &graphs.GraphNode{
				NodeID:   id,
				Widget:   cards.BuildSeriesCard(sp, cb),
				Label:    sp.Name,
				UserData: sp,
			}
		},
	})

	b.diagram.RegisterNodeKind(uml.NodeKind{
		Mime:     UMLMimeTenant,
		Label:    "Tenant",
		IconName: theme.IconCorporateFare,
		Factory: func(id string) *graphs.GraphNode {
			tn := models.Tenant{NodeID: id, Name: "Tenant", W: 320, H: 200}
			b.doc.Tenants = append(b.doc.Tenants, tn)
			tp := &b.doc.Tenants[len(b.doc.Tenants)-1]
			return &graphs.GraphNode{
				NodeID:      id,
				W:           320,
				H:           200,
				FixedChrome: true,
				ZBack:       true,
				Widget:      uml.PackageWidget(uml.Package{NodeID: id, Name: tn.Name}),
				Label:       tn.Name,
				UserData:    tp,
			}
		},
	})
}

func (b *UMLBinder) wireSubscribers() {
	g := b.diagram.Graph()

	g.SubscribeNodeResized(func(ev graphs.NodeResizeEvent) {
		if tn := b.findTenant(ev.NodeID); tn != nil {
			tn.W, tn.H = ev.W, ev.H
		}
		b.mutated()
	})

	g.SubscribeNodeMoved(func(ev graphs.NodeMoveEvent) {
		if t := b.findTable(ev.NodeID); t != nil {
			t.X, t.Y = ev.X, ev.Y
		}
		if d := b.findBlob(ev.NodeID); d != nil {
			d.X, d.Y = ev.X, ev.Y
		}
		if f := b.findFile(ev.NodeID); f != nil {
			f.X, f.Y = ev.X, ev.Y
		}
		if s := b.findSeries(ev.NodeID); s != nil {
			s.X, s.Y = ev.X, ev.Y
		}
		if tn := b.findTenant(ev.NodeID); tn != nil {
			tn.X, tn.Y = ev.X, ev.Y
		}
		b.mutated()
	})

	g.SubscribeNodeReparented(func(ev graphs.NodeReparentEvent) {
		if t := b.findTable(ev.NodeID); t != nil {
			t.TenantID = ev.NewParentID
		}
		if d := b.findBlob(ev.NodeID); d != nil {
			d.TenantID = ev.NewParentID
		}
		if f := b.findFile(ev.NodeID); f != nil {
			f.TenantID = ev.NewParentID
		}
		if s := b.findSeries(ev.NodeID); s != nil {
			s.TenantID = ev.NewParentID
		}
		b.mutated()
	})

	g.SubscribeEdgeWaypointsChanged(func(ev graphs.EdgeWaypointsEvent) {
		b.syncEdgeWaypoints(ev)
	})
	g.SubscribeEdgeRemoved(func(edgeID string) {
		b.forgetEdgeWaypoints(edgeID)
	})

	g.OnEdgeCreated = func(fromID, toID string) bool {
		if !b.isReferenceable(fromID) || !b.isReferenceable(toID) {
			return false
		}
		if fromID == toID {
			return false
		}
		b.doc.References = append(b.doc.References, models.Reference{
			FromNodeID: fromID,
			ToNodeID:   toID,
		})
		b.mutated()
		return true
	}
}

// isReferenceable reports whether nodeID names a Table / Blob / File / Series.
// Tenants are excluded because containment, not references, is the
// correct way to scope nodes by tenant.
func (b *UMLBinder) isReferenceable(nodeID string) bool {
	return b.findTable(nodeID) != nil ||
		b.findBlob(nodeID) != nil ||
		b.findFile(nodeID) != nil ||
		b.findSeries(nodeID) != nil
}

// seedFromDocument re-creates GraphNodes from the document's persisted
// slices. Called once at construction and again on SetDocument.
// Tenants are added first so other nodes can reference TenantID parents.
//
// Every rejected node is recorded in b.seedFailures. AddNode's error used to be
// discarded at each call site, so a document whose nodes all carried an empty
// id seeded NOTHING and said nothing — the page drew an empty grid under a
// status line that counted the model. A node the diagram cannot hold is a fact
// the page has to be able to tell the user.
func (b *UMLBinder) seedFromDocument() {
	cb := b.callbacks()
	g := b.diagram.Graph()
	b.seedFailures = nil
	add := func(kind, name string, n *graphs.GraphNode) {
		if err := g.AddNode(n); err != nil {
			label := name
			if label == "" {
				label = "(unnamed " + kind + ")"
			}
			b.seedFailures = append(b.seedFailures, label+": "+err.Error())
		}
	}

	for i := range b.doc.Tenants {
		tn := &b.doc.Tenants[i]
		w, h := tn.W, tn.H
		if w == 0 {
			w = 320
		}
		if h == 0 {
			h = 200
		}
		add("package", tn.Name, &graphs.GraphNode{
			NodeID:      tn.NodeID,
			X:           tn.X,
			Y:           tn.Y,
			W:           w,
			H:           h,
			FixedChrome: true,
			Widget:      uml.PackageWidget(uml.Package{NodeID: tn.NodeID, Name: tn.Name}),
			Label:       tn.Name,
			UserData:    tn,
		})
	}
	for i := range b.doc.Tables {
		t := &b.doc.Tables[i]
		nodeID := t.NodeID
		add("table", t.Name, &graphs.GraphNode{
			NodeID:   t.NodeID,
			ParentID: t.TenantID,
			X:        t.X,
			Y:        t.Y,
			Widget:   cards.BuildTableCard(*t, func() *models.Table { return b.findTable(nodeID) }, cb),
			Label:    t.Name,
			UserData: nodeID,
		})
	}
	for i := range b.doc.Blobs {
		d := &b.doc.Blobs[i]
		add("blob", d.Name, &graphs.GraphNode{
			NodeID:   d.NodeID,
			ParentID: d.TenantID,
			X:        d.X,
			Y:        d.Y,
			Widget:   cards.BuildBlobCard(d, cb),
			Label:    d.Name,
			UserData: d,
		})
	}
	for i := range b.doc.Files {
		f := &b.doc.Files[i]
		add("file", f.Name, &graphs.GraphNode{
			NodeID:   f.NodeID,
			ParentID: f.TenantID,
			X:        f.X,
			Y:        f.Y,
			Widget:   cards.BuildFileCard(f, cb),
			Label:    f.Name,
			UserData: f,
		})
	}
	for i := range b.doc.Series {
		s := &b.doc.Series[i]
		add("series", s.Name, &graphs.GraphNode{
			NodeID:   s.NodeID,
			ParentID: s.TenantID,
			X:        s.X,
			Y:        s.Y,
			Widget:   cards.BuildSeriesCard(s, cb),
			Label:    s.Name,
			UserData: s,
		})
	}

	// Seed every persisted FK relation as a graph edge. Without this,
	// arrows drawn in a previous session would disappear on reload — the
	// doc carries the relation but the graph wouldn't render it. Matches
	// the workflow page's approach (EdgeManhattan + MarkerArrow) so
	// FK arrows read the same as the page-flow arrows.
	//
	// Iterating Tables.Fields (rather than doc.References) gives the
	// source column name per edge, which the renderer threads through
	// FromAnchor → TableCard.AnchorScreenY so each FK originates from
	// its own row. Two FK columns on one table pointing at the same
	// parent (Tickets.owner_user_id and Tickets.assignee_id both →
	// Users) then exit at distinct rows instead of stacking on top of
	// each other. ToAnchor is "id" by convention — the synthesized PK
	// — and degrades gracefully to midpoint attachment when the target
	// card doesn't expose that anchor.
	arrowCol := theme.Active().Tokens.OnSurfaceVariant
	nodeIDByTableName := make(map[string]string, len(b.doc.Tables))
	for i := range b.doc.Tables {
		nodeIDByTableName[b.doc.Tables[i].Name] = b.doc.Tables[i].NodeID
	}
	covered := map[[2]string]bool{}
	for i := range b.doc.Tables {
		t := &b.doc.Tables[i]
		for _, f := range t.Fields {
			if f.Reference == "" {
				continue
			}
			targetID, ok := nodeIDByTableName[f.Reference]
			if !ok {
				continue
			}
			_ = g.AddEdge(&graphs.GraphEdge{
				FromID:       t.NodeID,
				ToID:         targetID,
				FromAnchor:   f.Name,
				ToAnchor:     "id",
				Style:        graphs.EdgeManhattan,
				TargetMarker: graphs.MarkerArrow,
				Color:        &arrowCol,
				// Several FKs into one target row share a stacked tip
				// instead of fanning into adjacent ports (see
				// GraphEdge.ExactDst). The source rows stay distinct
				// via FromAnchor above.
				ExactDst: true,
			})
			covered[[2]string{t.NodeID, targetID}] = true
		}
	}
	// Fallback: any persisted Reference whose endpoints aren't
	// already covered by a field-FK loop above (manual edges, or
	// non-table source/target nodes) still renders, just without
	// row anchoring.
	for _, ref := range b.doc.References {
		if covered[[2]string{ref.FromNodeID, ref.ToNodeID}] {
			continue
		}
		_ = g.AddEdge(&graphs.GraphEdge{
			FromID:       ref.FromNodeID,
			ToID:         ref.ToNodeID,
			Style:        graphs.EdgeManhattan,
			TargetMarker: graphs.MarkerArrow,
			Color:        &arrowCol,
		})
	}
	// Restore hand-placed edge waypoints onto the freshly seeded edges.
	// Silent: positions restored at load must not trip persistence.
	b.applyEdgeWaypoints()
}

// clearDiagram removes every node currently in the graph. Used by
// SetDocument before re-seeding from the new document.
func (b *UMLBinder) clearDiagram() {
	g := b.diagram.Graph()
	for _, n := range g.Nodes() {
		g.RemoveNode(n.NodeID)
	}
}

// --- lookup helpers ---------------------------------------------------------

func (b *UMLBinder) findTable(id string) *models.Table {
	for i := range b.doc.Tables {
		if b.doc.Tables[i].NodeID == id {
			return &b.doc.Tables[i]
		}
	}
	return nil
}

func (b *UMLBinder) findBlob(id string) *models.BlobNode {
	for i := range b.doc.Blobs {
		if b.doc.Blobs[i].NodeID == id {
			return &b.doc.Blobs[i]
		}
	}
	return nil
}

func (b *UMLBinder) findFile(id string) *models.File {
	for i := range b.doc.Files {
		if b.doc.Files[i].NodeID == id {
			return &b.doc.Files[i]
		}
	}
	return nil
}

func (b *UMLBinder) findSeries(id string) *models.Series {
	for i := range b.doc.Series {
		if b.doc.Series[i].NodeID == id {
			return &b.doc.Series[i]
		}
	}
	return nil
}

func (b *UMLBinder) findTenant(id string) *models.Tenant {
	for i := range b.doc.Tenants {
		if b.doc.Tenants[i].NodeID == id {
			return &b.doc.Tenants[i]
		}
	}
	return nil
}
