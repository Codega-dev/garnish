package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// propertyFuncSource is a synchronous, reloadable inputs.PropertySource backed
// by row funcs: rows() serves the top level (parent ""), kids(parent) serves the
// children of a row with HasKids. Hosts call Reload after a structural edit
// (add, remove, move, a selection change) so a bound PropertyGrid re-pages; a
// value edit never reloads, so the editor under the caret keeps focus.
//
// **invariant:** Page calls done before it returns.
// **invariant:** Page(parent) with parent != "" serves kids(parent); a nil kids serves no children.
// **invariant:** Reload publishes exactly one ChangeReload on the calling goroutine; nothing else publishes.
type propertyFuncSource struct {
	changes core.Publisher[data.Change[inputs.PropertyRow]]
	rows    func() []inputs.PropertyRow
	kids    func(parent data.Key) []inputs.PropertyRow
}

func newPropertyFuncSource(rows func() []inputs.PropertyRow, kids func(parent data.Key) []inputs.PropertyRow) *propertyFuncSource {
	return &propertyFuncSource{rows: rows, kids: kids}
}

func (s *propertyFuncSource) Changes() *core.Publisher[data.Change[inputs.PropertyRow]] {
	return &s.changes
}

func (s *propertyFuncSource) Page(parent data.Key, offset, limit int, done func(data.Page[inputs.PropertyRow], error)) {
	if done == nil {
		return
	}
	var items []inputs.PropertyRow
	if parent == "" {
		items = s.rows()
	} else {
		if s.kids != nil {
			items = s.kids(parent)
		}
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(items) {
		offset = len(items)
	}
	end := len(items)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	done(data.Page[inputs.PropertyRow]{Items: items[offset:end], Total: len(items)}, nil)
}

func (s *propertyFuncSource) Reload() {
	s.changes.Publish(data.Change[inputs.PropertyRow]{Kind: data.ChangeReload})
}

var _ inputs.PropertySource = (*propertyFuncSource)(nil)
