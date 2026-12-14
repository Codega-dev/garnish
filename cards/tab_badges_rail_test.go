package cards

import (
	"fmt"
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
)

// tabBadgeRailHost builds a tab host collection over node with a recording
// rail-edit hook that retargets doc's TabBadgeCount bindings exactly as
// the designer wiring does.
func tabBadgeRailHost(node *models.NodeJSON, doc *models.Document, ops *[][3]int) *tabHostCollection {
	n := 0
	coll := &tabHostCollection{
		node: node,
		mint: func(typ string) models.NodeJSON {
			n++
			return models.NodeJSON{Type: typ, ID: fmt.Sprintf("new%d", n), Props: map[string]interface{}{}}
		},
	}
	coll.SetTabRailEditHook(func(nodeID, op string, from, to int) {
		*ops = append(*ops, [3]int{from, to, 0})
		switch op {
		case "insert":
			nodeops.RetargetTabBadgeBindingsInsert(doc, nodeID, from)
		case "delete":
			nodeops.RetargetTabBadgeBindingsDelete(doc, nodeID, from)
		case "move":
			nodeops.RetargetTabBadgeBindingsMove(doc, nodeID, from, to)
		}
	})
	return coll
}

func badgeBindingDoc() *models.Document {
	return &models.Document{
		RecordBindings: []models.RecordBinding{{
			Target: "tv",
			Fields: []models.RecordFieldBinding{
				{Target: "tv", Field: "TabBadgeCount", TabIndex: 0, Column: "count"},
				{Target: "tv", Field: "TabBadgeCount", TabIndex: 2, Column: "unread"},
			},
		}},
	}
}

func badgeAt(doc *models.Document, rail int) (string, bool) {
	for _, rb := range doc.RecordBindings {
		for _, f := range rb.Fields {
			if f.Field == "TabBadgeCount" && f.TabIndex == rail {
				return f.Column, true
			}
		}
	}
	return "", false
}

// TestTabBadgesFollowRailEdits: insert, delete and move keep tabBadges
// aligned with their tabs, and the TabIndex bindings follow the same
// edits (shift on insert/delete, follow on move, drop on delete).
func TestTabBadgesFollowRailEdits(t *testing.T) {
	// Insert: a new destination joins the destination block ahead of the
	// trailing action; existing badges/bindings keep their slots.
	node := &models.NodeJSON{
		Type: "TabView", ID: "tv",
		Props: map[string]interface{}{
			"tabKinds":  []interface{}{"tab", "spacer", "tab", "action"},
			"tabLabels": []interface{}{"A", "", "B", "Menu"},
			"tabIcons":  []interface{}{"ia", "", "ib", ""},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "a"},
			{Type: "Container", ID: "b"},
			{Type: "Container", ID: "menu"},
		},
	}
	nodeops.SetTabBadges(node, []int{3, 0, 7})
	doc := badgeBindingDoc()
	var ops [][3]int
	coll := tabBadgeRailHost(node, doc, &ops)
	if idx := coll.Add("New"); idx < 0 {
		t.Fatal("Add returned a negative index")
	}
	if got, want := nodeops.GetTabLabels(node), []string{"A", "", "B", "New", "Menu"}; !reflect.DeepEqual(got, want) {
		t.Errorf("labels after insert = %v, want %v", got, want)
	}
	if got, want := nodeops.GetTabBadges(node), []int{3, 0, 7}; !reflect.DeepEqual(got, want) {
		t.Errorf("badges after insert = %v, want %v", got, want)
	}
	if col, ok := badgeAt(doc, 2); !ok || col != "unread" {
		t.Errorf("binding at rail 2 after insert = %q,%v, want unread,true", col, ok)
	}

	// Delete the first destination: its badge and binding drop, the
	// third slot's badge and binding shift down one.
	node = &models.NodeJSON{
		Type: "TabView", ID: "tv",
		Props: map[string]interface{}{
			"tabKinds":  []interface{}{"tab", "spacer", "tab"},
			"tabLabels": []interface{}{"A", "", "B"},
			"tabIcons":  []interface{}{"ia", "", "ib"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "a"},
			{Type: "Container", ID: "b"},
		},
	}
	nodeops.SetTabBadges(node, []int{3, 0, 7})
	doc = badgeBindingDoc()
	ops = nil
	coll = tabBadgeRailHost(node, doc, &ops)
	coll.Remove(0)
	if got, want := nodeops.GetTabBadges(node), []int{0, 7}; !reflect.DeepEqual(got, want) {
		t.Errorf("badges after delete = %v, want %v", got, want)
	}
	if _, ok := badgeAt(doc, 0); ok {
		t.Error("binding at deleted rail 0 survived")
	}
	if col, ok := badgeAt(doc, 1); !ok || col != "unread" {
		t.Errorf("binding after delete = %q at rail1,%v, want unread,true shifted", col, ok)
	}

	// Move the first tab past the third: badges and bindings follow their
	// tabs, the jumped-over tabs shift back one.
	node = &models.NodeJSON{
		Type: "TabView", ID: "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"A", "B", "C", "D"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "a"},
			{Type: "Container", ID: "b"},
			{Type: "Container", ID: "c"},
			{Type: "Container", ID: "d"},
		},
	}
	nodeops.SetTabBadges(node, []int{3, 0, 7, 5})
	doc = badgeBindingDoc()
	ops = nil
	coll = tabBadgeRailHost(node, doc, &ops)
	coll.Move(0, 2)
	if got, want := nodeops.GetTabBadges(node), []int{0, 7, 3, 5}; !reflect.DeepEqual(got, want) {
		t.Errorf("badges after move = %v, want %v", got, want)
	}
	if col, ok := badgeAt(doc, 2); !ok || col != "count" {
		t.Errorf("moved binding at rail2 = %q,%v, want count,true", col, ok)
	}
	if col, ok := badgeAt(doc, 1); !ok || col != "unread" {
		t.Errorf("jumped binding at rail1 = %q,%v, want unread,true", col, ok)
	}
	if len(ops) == 0 {
		t.Error("rail edits never fired the retarget hook")
	}
}
