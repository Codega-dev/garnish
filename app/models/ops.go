package models

import (
	"fmt"

	"github.com/ricochet2200/glimmer/undo"
)

// OpReplaceTree replaces the entire document with the captured snapshot.
// Apply calls Restore on the captured target, which is a Canvas-supplied
// callback that reseats the live document AND rebuilds the canvas
// widget tree from the new state. Inverse captures the pre-Apply
// document state.
//
// Coarse-grained by design: every garnish mutation site funnels through
// one Op type rather than per-mutation Ops. Acceptable because document
// snapshots are cheap (the .glimmer.go round-trip is already the save
// path), and per-mutation Ops add code-surface that — until garnish
// grows real-time collab — buys nothing the snapshot doesn't.
//
// Future fine-grained Ops (OpInsertNode, OpSetProp, ...) can coexist
// with this one in the same History; both satisfy undo.Op.
type OpReplaceTree struct {
	// Source is the live document the Op reads its inverse from. Both
	// the source and the host (the thing that Restore feeds the snap
	// to) are usually the same Canvas, but we keep them distinct so
	// the Op type itself doesn't depend on Canvas.
	Source *Document
	// Snap is the document state to install when Apply runs.
	Snap *Document
	// Restore is invoked by Apply with Snap. The host (Canvas)
	// installs Snap as the live document and rebuilds its visible
	// widget tree.
	Restore func(snap *Document)
	// LabelText names the mutation for status/menu display
	// ("Delete widget", "Move widget", ...). Empty means the
	// generic "Edit document".
	LabelText string
}

func (o *OpReplaceTree) Apply(_ any) error {
	if o.Restore != nil {
		o.Restore(o.Snap)
	}
	return nil
}

func (o *OpReplaceTree) Inverse(_ any) undo.Op {
	return &OpReplaceTree{
		Source:    o.Source,
		Snap:      o.Source.Clone(),
		Restore:   o.Restore,
		LabelText: o.LabelText,
	}
}

func (o *OpReplaceTree) Label() string {
	if o.LabelText != "" {
		return o.LabelText
	}
	return "Edit document"
}

// OpSetProp mutates a single property on a widget node.
// The property is updated in-place; the inverse captures its prior value.
type OpSetProp struct {
	NodeID string      // target widget ID
	Key    string      // property name (e.g., "text", "color", "variant")
	Value  interface{} // new value
	Prior  interface{} // captured on Inverse; the prior value
}

func (o *OpSetProp) Apply(state any) error {
	doc := state.(*Document)
	node := doc.FindByID(o.NodeID)
	if node == nil {
		return fmt.Errorf("OpSetProp: node %q not found", o.NodeID)
	}
	if node.Props == nil {
		node.Props = make(map[string]interface{})
	}
	node.Props[o.Key] = o.Value
	return nil
}

func (o *OpSetProp) Inverse(state any) undo.Op {
	doc := state.(*Document)
	node := doc.FindByID(o.NodeID)
	if node == nil {
		return nil // node already gone; can't undo
	}
	prior, exists := node.Props[o.Key]
	if !exists {
		prior = nil
	}
	// Value is what Apply writes (the restoration); Prior records what
	// this inverse overwrote, for readers — History recaptures the live
	// value on each leg, so only Value affects behavior.
	return &OpSetProp{NodeID: o.NodeID, Key: o.Key, Prior: o.Value, Value: prior}
}

func (o *OpSetProp) Label() string { return fmt.Sprintf("Set %s", o.Key) }

// OpMoveNode reparents and/or reorders a node.
type OpMoveNode struct {
	NodeID      string // node to move
	NewParentID string // new parent (or keep existing if empty)
	Index       int    // insertion index (-1 = append)
	// Inverse captures:
	PriorParentID string
	PriorIndex    int
}

func (o *OpMoveNode) Apply(state any) error {
	doc := state.(*Document)
	node := doc.FindByID(o.NodeID)
	if node == nil {
		return fmt.Errorf("OpMoveNode: node %q not found", o.NodeID)
	}
	parentID := o.NewParentID
	if parentID == "" {
		return fmt.Errorf("OpMoveNode: new parent not specified")
	}
	if doc.FindByID(parentID) == nil {
		return fmt.Errorf("OpMoveNode: parent %q not found", parentID)
	}
	// Copy before removing: RemoveByID drops the data, so retaining the
	// subtree first keeps the op atomic — a failed insert restores it.
	nodeCopy := CloneNode(*node)
	origParentID := ""
	origIndex := -1
	if parent := findParentByID(doc.Root, o.NodeID); parent != nil {
		origParentID = parent.ID
		for i := range parent.Children {
			if parent.Children[i].ID == o.NodeID {
				origIndex = i
				break
			}
		}
	}
	doc.RemoveByID(o.NodeID)
	// Re-insert under new parent
	if !doc.InsertChild(parentID, o.Index, nodeCopy) {
		_ = doc.InsertChild(origParentID, origIndex, nodeCopy)
		return fmt.Errorf("OpMoveNode: failed to insert under parent %q", parentID)
	}
	return nil
}

func (o *OpMoveNode) Inverse(state any) undo.Op {
	doc := state.(*Document)
	// Inverse is always captured BEFORE the op applies, so the current
	// location is the pre-state the inverse must restore — it becomes
	// the inverse's destination. (o.PriorParentID is only informational.)
	parent := findParentByID(doc.Root, o.NodeID)
	if parent == nil {
		return nil
	}
	// Find current index
	idx := -1
	for i, child := range parent.Children {
		if child.ID == o.NodeID {
			idx = i
			break
		}
	}
	return &OpMoveNode{
		NodeID:        o.NodeID,
		NewParentID:   parent.ID,
		Index:         idx,
		PriorParentID: o.NewParentID,
		PriorIndex:    o.Index,
	}
}

func (o *OpMoveNode) Label() string { return "Move widget" }

// OpInsertNode inserts a new node at a given location.
type OpInsertNode struct {
	ParentID string   // parent node ID
	Index    int      // insertion index (-1 = append)
	Node     NodeJSON // node to insert (must have a unique ID)
}

func (o *OpInsertNode) Apply(state any) error {
	doc := state.(*Document)
	if doc.HasID(o.Node.ID) {
		return fmt.Errorf("OpInsertNode: node %q already exists", o.Node.ID)
	}
	if !doc.InsertChild(o.ParentID, o.Index, o.Node) {
		return fmt.Errorf("OpInsertNode: failed to insert under parent %q", o.ParentID)
	}
	return nil
}

func (o *OpInsertNode) Inverse(state any) undo.Op {
	return &OpDeleteNode{NodeID: o.Node.ID}
}

func (o *OpInsertNode) Label() string { return "Insert widget" }

// OpDeleteNode removes a node and its descendants from the tree.
// The inverse captures the removed subtree so it can be restored.
type OpDeleteNode struct {
	NodeID       string   // node to delete
	PriorNode    NodeJSON // captured on Inverse; the removed subtree
	PriorParent  string   // captured on Inverse; parent ID
	PriorIndex   int      // captured on Inverse; position in parent's children
	RemovedWires []Wire   // wires that referenced this subtree
}

func (o *OpDeleteNode) Apply(state any) error {
	doc := state.(*Document)
	node := doc.FindByID(o.NodeID)
	if node == nil {
		return fmt.Errorf("OpDeleteNode: node %q not found", o.NodeID)
	}

	// Collect deleted IDs for ref pruning
	deleted := SubtreeIDs(node)

	// Remove the node
	if !doc.RemoveByID(o.NodeID) {
		return fmt.Errorf("OpDeleteNode: failed to remove node %q", o.NodeID)
	}

	// Prune references to deleted nodes
	doc.PruneRefs(deleted)

	return nil
}

func (o *OpDeleteNode) Inverse(state any) undo.Op {
	// Prefer a live capture so ops built by Apply/Inverse cycling (undo →
	// redo → undo) restore correctly even when they were never handed
	// constructor-filled priors. Fall back to the stored priors (populated
	// by the delete-intent constructor) when the node is already gone.
	if doc, ok := state.(*Document); ok {
		if node := doc.FindByID(o.NodeID); node != nil {
			parentID := ""
			index := -1
			if parent := findParentByID(doc.Root, o.NodeID); parent != nil {
				parentID = parent.ID
				for i := range parent.Children {
					if parent.Children[i].ID == o.NodeID {
						index = i
						break
					}
				}
			}
			return &OpInsertNode{
				ParentID: parentID,
				Index:    index,
				Node:     CloneNode(*node),
			}
		}
	}
	// Restore the deleted node as an insert operation
	return &OpInsertNode{
		ParentID: o.PriorParent,
		Index:    o.PriorIndex,
		Node:     o.PriorNode,
	}
}

func (o *OpDeleteNode) Label() string { return "Delete widget" }

// OpRenameNode renames a widget (changes its ID) and updates all references.
type OpRenameNode struct {
	OldID string
	NewID string
}

func (o *OpRenameNode) Apply(state any) error {
	doc := state.(*Document)
	node := doc.FindByID(o.OldID)
	if node == nil {
		return fmt.Errorf("OpRenameNode: node %q not found", o.OldID)
	}
	if o.NewID != o.OldID && doc.HasID(o.NewID) {
		return fmt.Errorf("OpRenameNode: node %q already exists", o.NewID)
	}
	node.ID = o.NewID
	// TODO: update wires that reference this node
	return nil
}

// Helper function to find a node's parent.
func findParentByID(root NodeJSON, targetID string) *NodeJSON {
	for i := range root.Children {
		if root.Children[i].ID == targetID {
			return &root
		}
		if parent := findParentByID(root.Children[i], targetID); parent != nil {
			return parent
		}
	}
	return nil
}
