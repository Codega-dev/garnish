package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// DesignRow is a designs-list row's record: the map[string]any the
// DesignActivated signal delivers. An alias, so the catalog's signal
// declaration can name the payload type (gowrite qualifies bare type
// names with the sender's package).
type DesignRow = map[string]any

// DesignsList is the designs list card: the New design button and the
// designs tree, moved from the former Designs destination into the
// Designer's left pane. It reads the typed designs table (kind, name,
// state, ordered by updatedAt descending) through the Tree's own filter
// bar. A row click publishes the row's record; the New design button
// publishes a new-design request. The host opens the design tab or the
// design-intake chat.
type DesignsList struct {
	*core.BaseWidget

	activated    core.Publisher[map[string]any]
	newRequested core.Publisher[struct{}]
}

// NewDesignsList constructs the card: Build() installs the designer-defined
// layout (button, tree, bindings). The New design button keeps its label's
// width at the leading edge: no SetStretch call, so its stretch weight is
// the default zero.
func NewDesignsList() *DesignsList {
	list := &DesignsList{BaseWidget: core.NewBaseWidget("designs-list")}
	list.Build()
	return list
}

// SubscribeDesignActivated registers fn to be called with the clicked
// row's record (nil when the activation carries no record, in which case
// the host opens by key). Returns an unsubscribe handle.
func (l *DesignsList) SubscribeDesignActivated(fn func(row map[string]any)) func() {
	return l.activated.Subscribe(fn)
}

// SubscribeNewDesignRequested registers fn to be called when the New
// design button is pressed. Returns an unsubscribe handle.
func (l *DesignsList) SubscribeNewDesignRequested(fn func()) func() {
	return l.newRequested.Subscribe(func(struct{}) { fn() })
}

// requestNew publishes a new-design request for the host to show the
// design-intake chat.
func (l *DesignsList) requestNew() {
	l.newRequested.Publish(struct{}{})
}

// rowActivated publishes the clicked row's record for the host to open.
func (l *DesignsList) rowActivated(ev inputs.RowActivated) {
	if ev.Node == nil || ev.Node.Record == nil {
		return
	}
	l.activated.Publish(ev.Node.Record)
}

// removedDesignColumns are columns the list once had; a saved filter may
// still name them.
var removedDesignColumns = map[string]bool{"Round": true, "round": true, "Updated": true, "updated": true}

// withoutRemovedColumns wraps a saved-filter store so the Tree never sees
// a rule or sort on a column the list no longer has. The Tree refuses a
// saved filter that names a missing column outright, which would discard
// its other rules too; here only the stale rules and sort are dropped.
// A nil store stays nil.
func withoutRemovedColumns(s inputs.SavedFilterStore) inputs.SavedFilterStore {
	if s == nil {
		return nil
	}
	return prunedStore{s}
}

type prunedStore struct{ inputs.SavedFilterStore }

// List implements inputs.SavedFilterStore.
func (p prunedStore) List(done func(inputs.SavedFilterListing, error)) {
	p.SavedFilterStore.List(func(list inputs.SavedFilterListing, err error) {
		for i := range list.Filters {
			list.Filters[i].Query = pruneRemovedColumns(list.Filters[i].Query)
		}
		done(list, err)
	})
}

func pruneRemovedColumns(q inputs.TreeQuery) inputs.TreeQuery {
	if removedDesignColumns[q.Sort.Field] {
		q.Sort = inputs.QuerySort{}
	}
	if kept, ok := pruneNode(q.Where); ok {
		q.Where = kept
	} else {
		q.Where = predicate.Node{}
	}
	return q
}

// pruneNode returns n without rules on removed columns; false means
// nothing is left of it.
func pruneNode(n predicate.Node) (predicate.Node, bool) {
	if removedDesignColumns[n.Ref] {
		return predicate.Node{}, false
	}
	switch n.Op {
	case predicate.OpAnd, predicate.OpOr:
		var args []predicate.Node
		for _, a := range n.Args {
			if k, ok := pruneNode(a); ok {
				args = append(args, k)
			}
		}
		if len(args) == 0 && len(n.Args) > 0 {
			return predicate.Node{}, false
		}
		n.Args = args
	case predicate.OpNot:
		if n.Arg != nil {
			k, ok := pruneNode(*n.Arg)
			if !ok {
				return predicate.Node{}, false
			}
			n.Arg = &k
		}
	}
	return n, true
}
