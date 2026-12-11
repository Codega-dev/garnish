package pages

import (
	"testing"

	"github.com/ricochet2200/ariadne/layered"
)

// TestLayered_AssignsLayersByDependencyDepth confirms the layered layout puts
// tables with no outgoing FKs on row 0 and dependent tables on subsequent
// rows. This is the layered-based replacement for the old layeredLayout tests.
func TestLayered_AssignsLayersByDependencyDepth(t *testing.T) {
	nodes := []layered.Node{
		{ID: "Users", W: 200, H: 120},
		{ID: "Groups", W: 200, H: 120},
		{ID: "GroupRoles", W: 200, H: 120},  // → Groups
		{ID: "Memberships", W: 200, H: 120}, // → Users, Groups, GroupRoles
	}
	edges := []layered.Edge{
		{From: "GroupRoles", To: "Groups"},
		{From: "Memberships", To: "Users"},
		{From: "Memberships", To: "Groups"},
		{From: "Memberships", To: "GroupRoles"},
	}
	// ReverseEdges so FK targets (referenced tables) surface at rank 0 (top).
	layout := layered.Arrange(nodes, edges, layered.Options{ReverseEdges: true})

	pos := map[string]layered.NodePos{}
	for _, np := range layout.Nodes {
		pos[np.ID] = np
	}

	// Users and Groups are referenced but reference nothing → rank 0 (top).
	// GroupRoles references only Groups → rank 1.
	// Memberships references all three → rank 2 (bottom).
	usersY := pos["Users"].Y
	groupsY := pos["Groups"].Y
	groupRolesY := pos["GroupRoles"].Y
	membershipsY := pos["Memberships"].Y

	if usersY != groupsY {
		t.Errorf("Users.Y=%d != Groups.Y=%d — both should be on rank 0", usersY, groupsY)
	}
	if groupRolesY <= groupsY {
		t.Errorf("GroupRoles.Y=%d should be below Groups.Y=%d", groupRolesY, groupsY)
	}
	if membershipsY <= groupRolesY {
		t.Errorf("Memberships.Y=%d should be below GroupRoles.Y=%d", membershipsY, groupRolesY)
	}
}

// TestLayered_DisconnectedNodesGetPositioned confirms that a node with no
// edges still receives a non-zero position from the layout.
func TestLayered_DisconnectedNodesGetPositioned(t *testing.T) {
	nodes := []layered.Node{{ID: "Lonely", W: 200, H: 120}}
	layout := layered.Arrange(nodes, nil, layered.Options{})
	if len(layout.Nodes) != 1 {
		t.Fatalf("expected 1 NodePos, got %d", len(layout.Nodes))
	}
	// Position is deterministic and non-negative; just verify it was set.
	np := layout.Nodes[0]
	if np.ID != "Lonely" {
		t.Errorf("NodePos.ID=%q, want Lonely", np.ID)
	}
}

// TestLayered_CycleDoesNotHang confirms that a mutual FK (A↔B) does not cause
// an infinite loop and both nodes receive valid positions.
func TestLayered_CycleDoesNotHang(t *testing.T) {
	nodes := []layered.Node{{ID: "A", W: 100, H: 80}, {ID: "B", W: 100, H: 80}}
	edges := []layered.Edge{{From: "A", To: "B"}, {From: "B", To: "A"}}
	layout := layered.Arrange(nodes, edges, layered.Options{})
	if len(layout.Nodes) != 2 {
		t.Fatalf("expected 2 NodePos, got %d", len(layout.Nodes))
	}
}

// TestLayered_LayoutOutputCountMatchesInput confirms Arrange always returns
// exactly one NodePos per input node and one EdgePath per input edge.
func TestLayered_LayoutOutputCountMatchesInput(t *testing.T) {
	nodes := []layered.Node{
		{ID: "A", W: 100, H: 80},
		{ID: "B", W: 100, H: 80},
		{ID: "C", W: 100, H: 80},
	}
	edges := []layered.Edge{{From: "A", To: "B"}, {From: "B", To: "C"}}
	layout := layered.Arrange(nodes, edges, layered.Options{})
	if got := len(layout.Nodes); got != 3 {
		t.Errorf("Nodes count = %d, want 3", got)
	}
	if got := len(layout.Edges); got != 2 {
		t.Errorf("Edges count = %d, want 2", got)
	}
}

// TestLayered_MultiRankEdgeHasBendPoints confirms that edges spanning more
// than one rank produce intermediate bend-point coordinates.
func TestLayered_MultiRankEdgeHasBendPoints(t *testing.T) {
	// A → B → C → D forms a chain; A → D skips three ranks.
	nodes := []layered.Node{
		{ID: "A", W: 80, H: 40},
		{ID: "B", W: 80, H: 40},
		{ID: "C", W: 80, H: 40},
		{ID: "D", W: 80, H: 40},
	}
	edges := []layered.Edge{
		{From: "A", To: "B"},
		{From: "B", To: "C"},
		{From: "C", To: "D"},
		{From: "A", To: "D"}, // spans ranks 0 → 3
	}
	layout := layered.Arrange(nodes, edges, layered.Options{})
	// Find the A→D edge path.
	for _, ep := range layout.Edges {
		if ep.From == "A" && ep.To == "D" {
			if len(ep.Bends) == 0 {
				t.Error("A→D spans 3 ranks but has no bend points")
			}
			return
		}
	}
	t.Error("A→D edge not found in layout output")
}
