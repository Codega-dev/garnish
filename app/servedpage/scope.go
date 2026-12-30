package servedpage

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/selection"
)

// scope is a part of the page whose widgets have ids of their own: the page itself, or a
// card, of which there is one for every row of its list.
//
// **invariant:** what is bound to a widget is bound in the scope that it lies in, and
// finds the widgets of that scope first, then those of the scopes around it.
type scope struct {
	*View
	outer *scope
	card  string      // the id of the card, "" for the page
	in    core.Widget // what it is made of
	row   *inputs.RowActivated
	shown bool // the row's columns are in it
	gone  bool // the row is listed no more
	dry   bool // it is only there to find the gaps

	lists []*list
	slots []*slot
	// selected are the columns of the row selected in a list, by the list's id.
	selected map[string]map[string]any
	answered map[string]map[string]any // the columns of the lists' last answers
	set      map[Field]bool            // what is set only once, and was
	said     map[told]said             // what the lists last said that text fields hold
	wished   map[string]string         // what a choice shall show once it has options, by its id
	cards    []*scope
	wide     []stacked // what stands below each other while the page is narrow, as it was
	stops    []func()  // what it hears of the server

	waits map[string]wait // see later
	cell  core.Widget     // the one that was clicked, while its command runs
	reply map[string]any  // the answer that a Then is about, while it runs
}

// list is a List that is filled.
type list struct {
	List
	*rows
	checks
	points []Row // those that a chart draws
	at     core.Widget
	stale  bool // to be asked once it is shown
	bound  bool // it was asked before
	start  func()
	size   int  // of a growing one, the rows to show
	last   Args // what a growing one was asked for
	quiet  bool // it is asked for more of the same
	every  int  // the Answer.Again of its last answer
}

func newScope(v *View, outer *scope, card string, in core.Widget, row *inputs.RowActivated) *scope {
	return &scope{View: v, outer: outer, card: card, in: in, row: row, selected: map[string]map[string]any{},
		answered: map[string]map[string]any{}, set: map[Field]bool{}}
}

// bind connects what the page binds in the scope. Gaps are noted by the first of each
// kind.
func (s *scope) bind() {
	for _, w := range s.bindings.Wires {
		if s.page.cards[w.SenderID] == s.card {
			s.connect(w)
		}
	}
	for _, sl := range s.bindings.Slots {
		if s.page.cards[sl.Target] == s.card {
			s.open(sl)
		}
	}
	for _, l := range s.bindings.Lists {
		if s.page.cards[l.Target] == s.card {
			s.fill(l)
		}
	}
	if !s.dry {
		s.fillSlots()
	}
}

func (s *scope) find(id string) core.Widget {
	if id == s.in.ID() {
		return s.in
	}
	return core.FindByID(s.in, id)
}

// over reports whether nothing of the scope is on the screen any more.
func (s *scope) over() bool {
	return s.View.over || s.gone || s.outer != nil && s.outer.over()
}

// seen reports whether w is shown, as far as the page decides that.
func (s *scope) seen(w core.Widget) bool {
	for ; w != nil && w.Base() != s.root; w = w.Parent() {
		if !w.Base().IsVisible() {
			return false
		}
	}
	return true
}

func (s *scope) fill(l List) {
	at := s.find(l.Target)
	it := &list{List: l, rows: &rows{}, at: at}
	it.ask = func(window map[string]any, done func(Answer, error)) { s.ask(it, window, done) }
	switch w := at.(type) {
	case *inputs.Tree:
		if l.Card != "" {
			s.gap(l.Target + ": no container for cards")
			return
		}
		it.expand = func(key string) bool { return w.ExpandKey(inputs.RowKey(key)) }
		it.start = func() { w.SetSource(it.rows) }
		it.toggled = map[string]bool{}
		w.SubscribeNodeToggle(func(ev inputs.NodeToggleEvent) { it.toggled[string(w.RowKeyOf(ev.Node))] = ev.Expanded })
		w.SubscribeSelectionChanged(func(n *inputs.TreeNode) {
			it.chosen = it.chosen || !it.filling && w.Selection == selection.Multi
			s.choose(l.Target, w, n)
		})
	case *inputs.ComboBox:
		it.start = func() { it.offer(w, s) }
	case *charts.Scatter3D:
		it.start = func() { s.plot(it, w, nil, "") }
		w.SubscribeSelectionChanged(func([]int) { s.picked(it) })
	case *inputs.Container:
		if l.Card == "" {
			it.start = it.again
			break
		}
		if s.page.names[l.Card] == "" || s.page.cards[l.Card] != l.Card {
			s.gap(l.Target + ": no card to list")
			return
		}
		it.flat = true
		it.held = func(key string) bool {
			return slices.ContainsFunc(s.cards, func(c *scope) bool {
				return c.card == l.Card && c.row != nil && string(c.row.Key) == key && c.holdsTyped()
			})
		}
		it.start = func() {
			w.SetSource(it.rows, func() (core.Widget, func(data.Row)) { return s.newCard(l) })
		}
	default:
		if at != nil {
			s.gap(l.Target + ": no list to fill")
		}
		return
	}
	if l.Column != "" && s.card == "" {
		s.gap(l.Target + ": no row to have the column " + l.Column)
		return
	}
	if l.Of != "" && !isPlot(s.find(l.Of)) {
		s.gap(l.Target + ": no points to select in " + l.Of)
		return
	}
	it.grows = l.First > 0
	s.checkArgs(l.Args)
	if hasFile(l.Args) {
		s.gap(l.Target + ": a list asks for no file")
	}
	for _, channel := range l.On {
		if s.o.Subscribe == nil {
			s.gap(l.Target + ": this application does not hear " + channel)
			continue
		}
		if s.dry {
			continue
		}
		s.stops = append(s.stops, s.o.Subscribe(channel, func() {
			if !s.over() {
				s.askAgain(it)
			}
		}))
	}
	if s.dry {
		return
	}
	s.lists = append(s.lists, it)
	if l.Lazy {
		it.stale = true
		return
	}
	it.bound = true
	it.start()
}

// askAgain asks a list again: now, or once it is shown.
func (s *scope) askAgain(it *list) {
	switch {
	case it.Lazy && !s.seen(it.at.Parent()):
		it.stale = true
	case !it.bound || isChoice(it.at) || isPlot(it.at):
		it.bound = true
		it.start()
	default:
		it.again()
	}
}

func (s *scope) ask(it *list, window map[string]any, done func(Answer, error)) {
	args := s.args(it.Args, nil)
	first := window["parent"] == nil && window["offset"] == 0
	if first {
		it.about = maps.Clone(args)
	}
	if it.First > 0 {
		window["limit"] = it.sized(maps.Clone(args))
	}
	maps.Copy(args, s.once)
	needy := lacks(args, it.Needs)
	args["zone"] = zone()
	maps.Copy(args, window)
	asked := it.asking
	take := func(raw json.RawMessage, err error) {
		if s.over() {
			return
		}
		var a Answer
		var columns map[string]any
		if err == nil {
			a, columns, err = readAnswer(raw)
		}
		if err != nil {
			columns = map[string]any{"error": err.Error()}
		}
		if columns = answeredBy(columns, err); needy {
			columns["answered"] = false
		}
		if it.First > 0 {
			a = grown(a, columns)
		}
		if first && it.asking == asked {
			s.answered[it.Target] = columns
			s.show(it.Target, false, s.card, columns)
			if tree, ok := it.at.(*inputs.Tree); ok {
				setColumns(tree, a.Columns)
			}
			if err != nil {
				a.Again = it.every // what runs goes on, whatever became of one question
			}
			it.every = a.Again
			s.soon(it, a)
		}
		if err == nil && it.asking == asked {
			it.take(a.Rows, !first)
		}
		done(a, err)
		s.setChecks(it)
		if tree, ok := it.at.(*inputs.Tree); ok && first && it.SelectFirst {
			if nodes := tree.VisibleNodes(); len(nodes) > 0 && tree.SelectedRowKey() == "" {
				tree.Select(nodes[0])
			}
		}
	}
	limit, _ := window["limit"].(int)
	offset, _ := window["offset"].(int)
	switch {
	case needy:
		take(json.RawMessage(`{}`), nil)
	case it.Of != "":
		take(s.selection(it.Of, offset, limit), nil)
	case it.Column != "":
		take(s.within(it.Column, offset, limit), nil)
	default:
		if first && !it.quiet {
			s.waiting(it.Target)
		}
		s.o.Call(it.Handler, args, take)
	}
}

func isChoice(w core.Widget) bool { _, ok := w.(*inputs.ComboBox); return ok }

// newCard makes a card for a row of the list l.
func (s *scope) newCard(l List) (core.Widget, func(data.Row)) {
	in := s.page.card(l.Card)
	if in == nil {
		return nil, nil
	}
	c := newScope(s.View, s, l.Card, in, nil)
	in.Base().AddUnmountCancel(func() {
		c.close()
		s.cards = slices.DeleteFunc(s.cards, func(o *scope) bool { return o == c })
	})
	s.cards = append(s.cards, c)
	if s.narrow {
		c.stack()
	}
	return in, func(row data.Row) {
		columns := columnsOf(row.Record, string(row.Key), row.Label, row.Detail)
		c.row = &inputs.RowActivated{Key: row.Key, Label: row.Label, Node: &inputs.TreeNode{Record: columns}}
		c.show(l.Target, true, l.Card, columns)
		if !c.shown {
			c.shown = true
			c.bind()
			return
		}
		c.fillSlots()
		c.refresh()
	}
}

// close ends the scope and the cards in it.
func (s *scope) close() {
	s.gone = true
	for _, stop := range s.stops {
		stop()
	}
	s.stops = nil
	s.forgetTyped()
	for _, c := range slices.Clone(s.cards) {
		c.close()
	}
}

func columnsOf(record map[string]any, key, label, detail string) map[string]any {
	columns := maps.Clone(record)
	if columns == nil {
		columns = map[string]any{}
	}
	columns["key"], columns["label"], columns["detail"] = key, label, detail
	return columns
}

// choose shows the row n of a list as its selected one, nil for none.
func (s *scope) choose(id string, tree *inputs.Tree, n *inputs.TreeNode) {
	if s.over() {
		return
	}
	var columns map[string]any
	if n != nil {
		columns = columnsOf(n.Record, string(tree.RowKeyOf(n)), n.Label, n.Detail)
	}
	s.selected[id] = columns
	s.show(id, true, s.card, columns)
	s.fillSlots()
}

// refresh asks the lists of the scope again. The cards ask theirs once their row is here.
func (s *scope) refresh() {
	for _, it := range s.lists {
		s.askAgain(it)
	}
}

// update asks for what has come to be shown, and opens the rows below others, which are
// there only once those are open.
func (s *scope) update() {
	s.tick()
	s.follow()
	for _, it := range s.lists {
		if it.stale && s.seen(it.at.Parent()) {
			it.stale = false
			s.askAgain(it)
		}
		if len(it.open) > 0 {
			it.openRows()
		}
		s.setChecks(it)
	}
	s.fillSlots()
	for _, c := range slices.Clone(s.cards) {
		c.update()
	}
}

// show puts columns into the widgets of the scope: those of a list's answer, of the row
// selected in it, or of the card's.
func (s *scope) show(id string, selected bool, card string, columns map[string]any) {
	for _, r := range s.bindings.Records {
		if r.List != id || r.Selected != selected || r.Table != "" {
			continue
		}
		for _, f := range r.Fields {
			if s.page.cards[f.Target] != card || s.set[f] || s.typedIn(id, selected, f, columns) {
				continue
			}
			if _, failed := columns["error"]; f.Once && !failed {
				s.set[f] = true
			}
			if w := s.find(f.Target); w != nil {
				s.setColumn(w, f, columns[f.Column])
			}
		}
	}
}
