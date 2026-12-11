package gqlsource

import "github.com/ricochet2200/glimmer/inputs"

// Mutator adapts plain closures to inputs.RowMutator so the generated bindData
// can install a Tree.Mutator that maps the table's inline edits (insert via the
// draft row, delete via the ✕) onto this source's GraphQL mutations — without
// the Tree learning anything about GraphQL. Nil closures are no-ops (InsertRow
// reports failure so an optimistic row rolls back).
type Mutator struct {
	Insert func(cells []string, done func(ok bool))
	Update func(node *inputs.TreeNode, col int, text string)
	// UpdateByField commits an edit by the column's Field, so a column moved
	// after the binding was built still writes its own field. The Mutator's
	// UpdateField method (inputs.FieldUpdater) calls it; Go does not allow a
	// field and a method of one name, hence the different spelling. The tree
	// prefers it to Update for a column that declares a Field.
	UpdateByField func(node *inputs.TreeNode, field, text string)
	Delete        func(node *inputs.TreeNode)
}

func (m Mutator) InsertRow(cells []string, done func(ok bool)) {
	if m.Insert != nil {
		m.Insert(cells, done)
		return
	}
	if done != nil {
		done(false)
	}
}

func (m Mutator) UpdateCell(node *inputs.TreeNode, col int, text string) {
	if m.Update != nil {
		m.Update(node, col, text)
	}
}

// UpdateField implements inputs.FieldUpdater; a nil closure is a no-op.
func (m Mutator) UpdateField(node *inputs.TreeNode, field, text string) {
	if m.UpdateByField != nil {
		m.UpdateByField(node, field, text)
	}
}

func (m Mutator) DeleteRow(node *inputs.TreeNode) {
	if m.Delete != nil {
		m.Delete(node)
	}
}
