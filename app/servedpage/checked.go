package servedpage

import (
	"slices"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/selection"
)

// A Tree with boxes to tick (its Selection is selection.Multi) shows the ticks that the
// rows have (Row.Checked). Its outputs "checked" and "unchecked" are the keys of the rows
// whose box is ticked now and of those whose is not, in the order of the rows, and nothing
// before there are any. A handler that is asked with those, and with what it answered
// before, can take a tick as the person meant it, such as a folder's for all that is in it,
// and answers how the boxes stand then.

// The row that is Selected is a list's selected one until the person selects another. In a
// Tree with boxes that ticks nothing: its columns show, and are there for arguments.

// checks are the boxes of a list.
type checks struct {
	boxes   []string        // of the rows that have a box, in order
	now     map[string]bool // as the server said it
	due     map[string]bool // what the Tree does not show yet
	begin   string          // the key of the Selected row, until it is selected or somebody chose
	chosen  bool            // the person has ticked or cleared a box
	filling bool            // the boxes are being set, by nobody
}

// take notes the boxes of an answer, all of them or with more those of further rows.
func (c *checks) take(rows []Row, more bool) {
	if !more {
		*c = checks{chosen: c.chosen}
	}
	for _, r := range rows {
		if r.Selected && c.begin == "" {
			c.begin = r.Key
		}
		if r.Checked != nil {
			if c.now == nil {
				c.now, c.due = map[string]bool{}, map[string]bool{}
			}
			if _, there := c.now[r.Key]; !there {
				c.boxes = append(c.boxes, r.Key)
			}
			c.now[r.Key], c.due[r.Key] = *r.Checked, *r.Checked
		}
		c.take(r.Kids, true)
	}
}

// setChecks puts the ticks that are due in the rows that the Tree has by now, and selects
// the row to begin with.
func (s *scope) setChecks(it *list) {
	tree, ok := it.at.(*inputs.Tree)
	if !ok {
		return
	}
	boxes := tree.Selection == selection.Multi
	if it.begin == "" && (!boxes || len(it.due) == 0) {
		return
	}
	if it.chosen || !boxes && len(tree.SelectedNodes()) > 0 {
		it.begin = "" // the person has chosen
	}
	it.filling = true
	defer func() { it.filling = false }()
	var begin *inputs.TreeNode
	eachNode(tree, func(key string, n *inputs.TreeNode) {
		if on, due := it.due[key]; due && boxes {
			delete(it.due, key)
			tree.SetSelected(n, on)
		}
		if key == it.begin {
			begin = n
		}
	})
	switch {
	case begin == nil:
		return
	case boxes:
		s.choose(it.Target, tree, begin)
	default:
		tree.Select(begin)
	}
	it.begin = ""
}

// checked are the keys of the rows that are ticked, or that are not. Of a row that the Tree does not
// show it is what the server said.
func (it *list) checked(ticked bool) []any {
	shown := map[string]bool{}
	if tree, ok := it.at.(*inputs.Tree); ok {
		eachNode(tree, func(key string, n *inputs.TreeNode) { shown[key] = tree.IsSelected(n) })
	}
	out := []any{}
	for _, key := range it.boxes {
		on, made := shown[key]
		if _, due := it.due[key]; due || !made {
			on = it.now[key]
		}
		if on == ticked {
			out = append(out, key)
		}
	}
	return out
}

// eachNode has the rows that the Tree has made and shows.
func eachNode(tree *inputs.Tree, do func(key string, n *inputs.TreeNode)) {
	for _, n := range slices.Clone(tree.VisibleNodes()) {
		if key := string(tree.RowKeyOf(n)); key != "" {
			do(key, n)
		}
	}
}

// listAt is the list that at shows.
func (s *scope) listAt(at core.Widget) *list {
	for _, it := range s.lists {
		if it.at == at {
			return it
		}
	}
	return nil
}
