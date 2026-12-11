package pages

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/gpu"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/uml"

	"github.com/hajimehoshi/ebiten/v2"

	"example.com/garnish/cards"
)

func TestUMLBinder_RegistersAllFiveKinds(t *testing.T) {
	d := uml.NewDiagram("d")
	NewUMLBinder(d, models.New(), nil, nil)
	got := d.AcceptedTypes()
	sort.Strings(got)
	want := []string{UMLMimeBlob, UMLMimeFile, UMLMimeSeries, UMLMimeTable, UMLMimeTenant}
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("AcceptedTypes len = %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("AcceptedTypes[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestUMLBinder_TableDropAppendsToDocAndLinksUserData(t *testing.T) {
	doc := models.New()
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)
	d.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	if !d.OnDrop(&core.DropEvent{
		PayloadType: UMLMimeTable,
		Pos:         render.Point{X: 50, Y: 50},
	}) {
		t.Fatal("Table drop should succeed")
	}
	if len(doc.Tables) != 1 {
		t.Fatalf("expected 1 table after drop, got %d", len(doc.Tables))
	}
	nodes := d.Graph().Nodes()
	if len(nodes) != 1 {
		t.Fatalf("expected 1 graph node, got %d", len(nodes))
	}
	// UserData stores the NodeID string now — pointers into doc.Tables
	// can dangle once a subsequent append reallocates the backing array,
	// so the binder looks up the live row by id on every event instead.
	id, ok := nodes[0].UserData.(string)
	if !ok {
		t.Fatalf("UserData = %T, want string nodeID", nodes[0].UserData)
	}
	if id != doc.Tables[0].NodeID || id != nodes[0].NodeID {
		t.Errorf("UserData=%q tableID=%q nodeID=%q — should all match",
			id, doc.Tables[0].NodeID, nodes[0].NodeID)
	}
}

// TestUMLBinder_TwoTableDropsBothPersistEdits is the regression test for
// the slice-pointer aliasing bug that made the UML page feel "really
// struggling": the factory used to capture &doc.Tables[len-1], and the
// next append could reallocate the backing array, leaving the first
// card's pointer pointing at dead memory. Edits then went into the dead
// array and never reached doc.Tables, so save lost them silently.
//
// The fix is NodeID-based lookup. This test asserts that an edit on the
// first card persists into doc.Tables after a second card is dropped.
func TestUMLBinder_TwoTableDropsBothPersistEdits(t *testing.T) {
	doc := models.New()
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)
	d.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	// Drop two tables back-to-back; the second drop is the operation
	// that historically reallocated doc.Tables.
	if !d.OnDrop(&core.DropEvent{PayloadType: UMLMimeTable, Pos: render.Point{X: 50, Y: 50}}) {
		t.Fatal("first Table drop should succeed")
	}
	if !d.OnDrop(&core.DropEvent{PayloadType: UMLMimeTable, Pos: render.Point{X: 200, Y: 200}}) {
		t.Fatal("second Table drop should succeed")
	}
	if len(doc.Tables) != 2 {
		t.Fatalf("expected 2 tables in doc, got %d", len(doc.Tables))
	}

	// Drive an add-field on the FIRST card. Looking up the live card by
	// the node's id avoids the same pointer-aliasing trap from caller
	// land.
	firstID := doc.Tables[0].NodeID
	node := d.Graph().Node(firstID)
	if node == nil {
		t.Fatalf("first graph node missing: id=%q", firstID)
	}
	tc, ok := node.Widget.(*cards.TableCard)
	if !ok {
		t.Fatalf("first node's widget = %T, want *cards.TableCard", node.Widget)
	}
	tc.AddField(models.TableField{Name: "email", Type: "string"})

	// The first table's slice in doc must now contain the new field. If
	// the bug had returned (capture-then-realloc), the edit would land in
	// the orphaned backing array and doc.Tables[0].Fields would be empty.
	if got := len(doc.Tables[0].Fields); got != 1 {
		t.Fatalf("doc.Tables[0].Fields = %d, want 1 — edit lost (regression of slice-pointer aliasing)", got)
	}
	if doc.Tables[0].Fields[0].Name != "email" {
		t.Errorf("doc.Tables[0].Fields[0].Name = %q, want email", doc.Tables[0].Fields[0].Name)
	}
}

// TestUMLBinder_DroppedTableCardLaysOut drops a table and then re-lays-out
// the diagram — the operation every frame performs. A panic or a zero-size
// node here is the "table doesn't appear" bug.
func TestUMLBinder_DroppedTableCardLaysOut(t *testing.T) {
	doc := models.New()
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)
	d.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	if !d.OnDrop(&core.DropEvent{PayloadType: UMLMimeTable, Pos: render.Point{X: 50, Y: 50}}) {
		t.Fatal("Table drop should succeed")
	}
	d.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	node := d.Graph().Nodes()[0]
	if node.Widget == nil {
		t.Fatal("dropped node has no widget")
	}
	b := node.Widget.Base().Bounds()
	if b.W <= 0 || b.H <= 0 {
		t.Errorf("dropped table card laid out to %dx%d — invisible", b.W, b.H)
	}
}

// TestUMLBinder_DroppedTableCardDraws draws the diagram with a dropped
// table. A non-"command queue" panic here is the "table doesn't appear"
// bug (a "command queue" panic is just Ebiten with no GPU and is ignored).
func TestUMLBinder_DroppedTableCardDraws(t *testing.T) {
	doc := models.New()
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)
	d.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	if !d.OnDrop(&core.DropEvent{PayloadType: UMLMimeTable, Pos: render.Point{X: 50, Y: 50}}) {
		t.Fatal("Table drop should succeed")
	}
	d.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	img := ebiten.NewImage(800, 600)
	defer func() {
		if r := recover(); r != nil {
			if !strings.Contains(fmt.Sprint(r), "command queue") {
				t.Fatalf("drawing a dropped table panicked: %v", r)
			}
		}
	}()
	d.Draw(gpu.NewEbitenSurface(img))
}

func TestUMLBinder_EdgeBetweenTablesCreatesReference(t *testing.T) {
	doc := models.New()
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)

	doc.Tables = append(doc.Tables,
		models.Table{NodeID: "A", Name: "A"},
		models.Table{NodeID: "B", Name: "B"},
	)
	if err := d.Graph().AddNode(&graphs.GraphNode{NodeID: "A", W: 80, H: 40}); err != nil {
		t.Fatalf("AddNode A: %v", err)
	}
	if err := d.Graph().AddNode(&graphs.GraphNode{NodeID: "B", W: 80, H: 40}); err != nil {
		t.Fatalf("AddNode B: %v", err)
	}

	if !d.Graph().OnEdgeCreated("A", "B") {
		t.Fatal("OnEdgeCreated should accept Table→Table")
	}
	if len(doc.References) != 1 {
		t.Fatalf("expected 1 reference, got %d", len(doc.References))
	}
	if doc.References[0].FromNodeID != "A" || doc.References[0].ToNodeID != "B" {
		t.Errorf("Reference = %+v, want {A, B}", doc.References[0])
	}
}

func TestUMLBinder_EdgeFromTenantIsRejected(t *testing.T) {
	doc := models.New()
	doc.Tenants = append(doc.Tenants, models.Tenant{NodeID: "school", Name: "school"})
	doc.Tables = append(doc.Tables, models.Table{NodeID: "T", Name: "T"})

	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)
	// seedFromDocument added the nodes.

	if d.Graph().OnEdgeCreated("school", "T") {
		t.Fatal("Tenant→anything should be rejected")
	}
	if len(doc.References) != 0 {
		t.Errorf("rejected edge should not append a reference")
	}
}

func TestUMLBinder_ReparentSyncsTenantID(t *testing.T) {
	doc := models.New()
	doc.Tenants = append(doc.Tenants, models.Tenant{NodeID: "school", Name: "school"})
	doc.Tables = append(doc.Tables, models.Table{NodeID: "T", Name: "T"})
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)

	if err := d.Graph().SetNodeParent("T", "school"); err != nil {
		t.Fatalf("SetNodeParent: %v", err)
	}
	if doc.Tables[0].TenantID != "school" {
		t.Errorf("TenantID not synced; got %q", doc.Tables[0].TenantID)
	}
	_ = d.Graph().SetNodeParent("T", "")
	if doc.Tables[0].TenantID != "" {
		t.Errorf("TenantID not cleared on detach; got %q", doc.Tables[0].TenantID)
	}
}

// TestUMLBinder_RequestDelete_RoutesThroughConfirm verifies the per-card
// delete affordance asks for confirmation first and only removes the node
// from doc + diagram after the caller fires onConfirm. Regression for the
// removal of keyboard delete: the only way to delete a node is now through
// this explicit, confirmed flow.
func TestUMLBinder_RequestDelete_RoutesThroughConfirm(t *testing.T) {
	doc := models.New()
	doc.Tables = append(doc.Tables, models.Table{NodeID: "A", Name: "Users"})
	doc.References = append(doc.References, models.Reference{FromNodeID: "A", ToNodeID: "X"})
	d := uml.NewDiagram("d")

	var gotMessage string
	var pendingConfirm func()
	confirm := func(msg string, onConfirm func()) {
		gotMessage = msg
		pendingConfirm = onConfirm
	}
	b := NewUMLBinder(d, doc, nil, confirm)

	// Request → confirmation invoked, node still present until confirm fires.
	b.requestDelete("A", "Users")
	if gotMessage == "" {
		t.Fatal("requestDelete did not invoke confirm callback")
	}
	if d.Graph().Node("A") == nil {
		t.Fatal("node removed before confirmation")
	}
	if len(doc.Tables) != 1 {
		t.Fatal("doc mutated before confirmation")
	}

	// Run the confirm; node + reference should be gone.
	pendingConfirm()
	if d.Graph().Node("A") != nil {
		t.Error("graph node not removed after confirm")
	}
	if len(doc.Tables) != 0 {
		t.Errorf("doc.Tables not pruned after confirm: %v", doc.Tables)
	}
	if len(doc.References) != 0 {
		t.Errorf("doc.References not pruned after confirm: %v", doc.References)
	}
}

// TestUMLBinder_RequestDelete_NilConfirm_DeletesImmediately covers the
// fallback path where a host (e.g. tests) wires the binder without a
// dialog: deletion still proceeds so the binder isn't a dead-end.
func TestUMLBinder_RequestDelete_NilConfirm_DeletesImmediately(t *testing.T) {
	doc := models.New()
	doc.Tables = append(doc.Tables, models.Table{NodeID: "A", Name: "Users"})
	d := uml.NewDiagram("d")
	b := NewUMLBinder(d, doc, nil, nil)

	b.requestDelete("A", "Users")
	if d.Graph().Node("A") != nil {
		t.Error("graph node still present after delete with nil confirm")
	}
	if len(doc.Tables) != 0 {
		t.Errorf("doc.Tables not pruned: %v", doc.Tables)
	}
}

func TestUMLBinder_SetDocumentReseedsDiagram(t *testing.T) {
	doc1 := models.New()
	doc1.Tables = append(doc1.Tables, models.Table{NodeID: "A", Name: "A", X: 10, Y: 20})
	d := uml.NewDiagram("d")
	b := NewUMLBinder(d, doc1, nil, nil)
	if d.Graph().Node("A") == nil {
		t.Fatal("expected A to be seeded from doc1")
	}

	doc2 := models.New()
	doc2.Tables = append(doc2.Tables, models.Table{NodeID: "B", Name: "B", X: 30, Y: 40})
	b.SetDocument(doc2)

	if d.Graph().Node("A") != nil {
		t.Error("expected A to be cleared after SetDocument")
	}
	if d.Graph().Node("B") == nil {
		t.Error("expected B to be seeded from doc2")
	}
}

// TestUMLBinder_SeededFKEdgesStackDst verifies the seed marks every
// field-FK edge ExactDst, so several FKs into one target row share a
// stacked tip instead of fanning into adjacent ports. The source rows
// stay distinct via FromAnchor.
func TestUMLBinder_SeededFKEdgesStackDst(t *testing.T) {
	doc := models.New()
	doc.Tables = append(doc.Tables,
		models.Table{NodeID: "U", Name: "Users"},
		models.Table{NodeID: "T", Name: "Tickets", Fields: []models.TableField{
			{Name: "owner_user_id", Reference: "Users"},
		}},
		models.Table{NodeID: "C", Name: "Comments", Fields: []models.TableField{
			{Name: "author_id", Reference: "Users"},
		}},
	)
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)

	edges := d.Graph().Edges()
	if len(edges) != 2 {
		t.Fatalf("expected 2 seeded FK edges, got %d", len(edges))
	}
	seenFrom := map[string]bool{}
	for _, e := range edges {
		if e.ToID != "U" || e.ToAnchor != "id" {
			t.Errorf("FK edge %+v does not target Users.id", e)
		}
		if !e.ExactDst {
			t.Errorf("FK edge %s→%s missing ExactDst; tips will fan instead of stacking", e.FromID, e.ToID)
		}
		if e.FromAnchor == "" {
			t.Errorf("FK edge %s→%s lost its source row anchor", e.FromID, e.ToID)
		}
		seenFrom[e.FromAnchor] = true
	}
	if len(seenFrom) != 2 {
		t.Errorf("source rows not distinct: %+v", seenFrom)
	}
}
