package pages

import (
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// designPollEvery bounds how often a selected design that is running is
// re-read.
const designPollEvery = 3 * time.Second

// init registers the page in glimmer's catalog and the project-widget
// builders, as pages_register.go and page_builders_generated.go do for the
// other destinations, so the main page's Build() parses and mounts it.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "Designs",
		Summary:     "Design list with a kind filter, the design view beside it and a New design button opening chat in a sheet — pages, widgets and cards.",
		Category:    "pages",
		Constructor: "NewDesigns",
		Qualifier:   "pages",
		ImportPath:  "example.com/garnish/pages",
		New:         func(string) core.Widget { return NewDesigns() },
	})
	projectwidgets.Builders["Designs"] = func() core.Widget { return NewDesigns() }
	projectwidgets.BuilderQualifiers["Designs"] = "pages"
	projectwidgets.BuilderSourcePaths["Designs"] = "pages/designs.glimmer.go"
}

// Designs is the destination for design work: the list of Designs tickets
// (kind, name, state, updated) filtered by kind, the same compiled
// DesignTicketPanel the Tickets page uses beside it, and a New design
// button that opens the ordinary chat in a sheet beside the page. A design
// is created from chat: the assistant files the Designs ticket with omni's
// mutate tool, the list picks the new row up from the table's change
// events, and the design's first round starts when mci's sweep picks the
// ticket up.
//
// **invariant:** the page never reloads the tree or selects a row on its
// own account — the list follows its source, and opening a design only
// shows it in the panel.
type Designs struct {
	*core.BaseWidget

	panel   *cards.DesignTicketPanel
	pmu     sync.Mutex
	pending []func()

	currentID string
	lastPoll  time.Time
}

// NewDesigns constructs the page: Build() installs the designer-defined
// layout, then the panel is wired.
func NewDesigns() *Designs {
	page := &Designs{BaseWidget: core.NewBaseWidget("designs")}
	page.Hints.StretchH, page.Hints.StretchV = 1, 1
	page.Build()
	page.OnUpdate = page.drain
	page.mountPanel()
	return page
}

// Panel returns the design panel on the right.
func (page *Designs) Panel() *cards.DesignTicketPanel { return page.panel }

// SelectedID reports the selected design's ticket id, "" when none.
func (page *Designs) SelectedID() string { return page.currentID }

// mountPanel resolves the design panel declared in Build inside
// designs-panel-host.
func (page *Designs) mountPanel() {
	page.panel, _ = core.FindByID(page, "design-ticket").(*cards.DesignTicketPanel)
	page.showDetail(false)
}

func (page *Designs) showDetail(selected bool) {
	if w := core.FindByID(page, "designs-detail-empty"); w != nil {
		w.Base().SetVisible(!selected)
	}
	if w := core.FindByID(page, "designs-panel-host"); w != nil {
		w.Base().SetVisible(selected)
	}
}

// OpenDesign selects the design under id and shows it in the panel: from
// a list click. A ticket the list does not hold still opens.
func (page *Designs) OpenDesign(id string) {
	id = strings.TrimSpace(id)
	page.currentID = id
	page.showDetail(id != "")
	if page.panel == nil {
		return
	}
	page.panel.SetRecordID(id)
}

// selectDesignRow drives the panel from a list click: the clicked row is
// pushed (a page design's bundle then loads by id) so the panel can route
// by how the design is made (page model or Claude Design). A page-kind row
// the list cannot classify (no executor selected) asks the page model first.
func (page *Designs) selectDesignRow(ev inputs.RowActivated) {
	if ev.Node == nil || ev.Node.Record == nil {
		page.OpenDesign(string(ev.Key))
		return
	}
	id, _ := ev.Node.Record["id"].(string)
	if id == "" {
		return
	}
	page.currentID = id
	page.showDetail(true)
	page.panel.SetRow(ev.Node.Record)
	if cards.IsPageModelRow(ev.Node.Record) || cards.RouteUndecided(ev.Node.Record) {
		page.panel.SetRecordID(id)
	}
}

func (page *Designs) enqueue(fn func()) {
	page.pmu.Lock()
	page.pending = append(page.pending, fn)
	page.pmu.Unlock()
}

// drain runs the queued UI-thread work and polls a running design until
// its round does.
func (page *Designs) drain() {
	page.pmu.Lock()
	fns := page.pending
	page.pending = nil
	page.pmu.Unlock()
	for _, fn := range fns {
		fn()
	}
	if page.panel != nil {
		// The panel drains its own queue wherever it is hosted; pumping it
		// here too keeps the page's tests and a hidden panel landing results.
		page.panel.Update()
	}
	if page.panel == nil || page.currentID == "" || time.Since(page.lastPoll) < designPollEvery {
		return
	}
	page.lastPoll = time.Now()
	if page.panel.Board().Running() {
		page.panel.RefreshRunning()
	}
}

// removedDesignColumns are columns the list once had; a saved filter may
// still name them.
var removedDesignColumns = map[string]bool{"Round": true, "round": true}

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
