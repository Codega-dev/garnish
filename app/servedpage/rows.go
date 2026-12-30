package servedpage

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Answer is what a handler answers for a List (omni's plugin.Rows). Whatever else it
// answers beside them are the columns of the list's Records.
type Answer struct {
	Rows []Row `json:"rows"`
	// Total is how many rows there are below the parent asked for, in all windows.
	// Without it these are all.
	Total *int `json:"total"`
	// Columns are those of a Tree that is a table, where the page does not know them.
	Columns []Column `json:"columns"`
	// Again has the list be asked again after so many seconds, for as long as answers say
	// so: while something runs that they tell of.
	Again int `json:"again"`
	// Version says which state of the list the rows are of. What reads a list to its end in
	// windows starts again when it changes on the way.
	Version string `json:"version"`
}

// Row is a row, ready to show.
type Row struct {
	// Key names the row among all of the list, also those below another.
	Key    string `json:"key"`
	Label  string `json:"label"`
	Detail string `json:"detail"` // a second, quieter line
	Icon   string `json:"icon"`
	// Kids are the rows below this one. HasKids says that there are some that are not
	// among them: the handler is asked for those with "parent" once they are wanted.
	Kids    []Row `json:"kids"`
	HasKids bool  `json:"has_kids"`
	// Open shows the rows below from the start.
	Open bool `json:"open"`
	// Checked ticks the box of the row or clears it, in a Tree that has them. A row that
	// leaves it out has no box.
	Checked *bool `json:"checked"`
	// Selected has the row be the selected one of the list until the person selects
	// another. It ticks nothing, and one row of a list has it at most.
	Selected bool `json:"selected"`
	// Record are the row's columns, for a table's columns and for arguments.
	Record map[string]any `json:"record"`
}

var errOutdated = errors.New("servedpage: the list was asked for again")

// rows is the source of a list's Tree or of its cards.
//
// **invariant:** the Tree is told to read again only once the first window of the new
// rows is here, so the old ones stand until then.
// **invariant:** only the answers to the last asking are shown.
// **invariant:** an answer that says what is shown already changes nothing: a row does not
// go from under a click. A row that somebody opened or closed stays so.
type rows struct {
	// ask calls the handler for a window.
	ask func(window map[string]any, done func(Answer, error))

	changes core.Publisher[inputs.Change]
	asking  int // counts the askings
	first   *Answer
	kids    map[string][]Row // that came with their parent
	open    []string         // rows to open
	expand  func(key string) bool
	limit   int // of the first window, as the Tree asked for it
	// flat says that these are cards: they change one by one, so that one whose row stays
	// in its place among the others stays too. keys are theirs, in order.
	flat bool
	keys []string
	// held tells that somebody is typing in the card of a row.
	held func(key string) bool
	// grows says that all rows come in one window however many there are (List.First).
	grows bool

	columns []Column        // of the last first window
	toggled map[string]bool // the rows that were opened (true) or closed since the page is there
	last    *Answer         // the first window that is shown
	got     Args            // what it was asked for
	about   Args            // what they were last asked for
}

func (r *rows) Columns() []inputs.TreeColumn            { return nil }
func (r *rows) Changes() *core.Publisher[inputs.Change] { return &r.changes }

// Page implements inputs.DataSource.
func (r *rows) Page(parent inputs.RowKey, offset, limit int, done func(inputs.Page, error)) {
	if parent == "" && offset == 0 {
		r.limit = limit
		if a := r.first; a != nil {
			r.first = nil
			done(r.list(*a, 0), nil)
			return
		}
	}
	if kids, ok := r.kids[string(parent)]; ok && parent != "" {
		end := len(kids)
		if limit > 0 {
			end = min(end, offset+limit)
		}
		all := len(kids)
		done(r.page(Answer{Rows: kids[min(offset, end):end], Total: &all}), nil)
		return
	}
	r.window(string(parent), offset, limit, func(a Answer, err error) {
		if err != nil {
			done(inputs.Page{}, err)
			return
		}
		done(r.list(a, offset), nil)
		r.openRows()
	})
}

// openRows opens the rows that asked for it, those that the Tree has by now.
func (r *rows) openRows() {
	open := r.open
	r.open = nil // opening a row adds those in it that are to be open too
	for _, key := range open {
		if !r.expand(key) {
			r.open = append(r.open, key)
		}
	}
}

// same tells whether two answers, or the arguments of two calls, are written alike.
func same(a, b any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

// again asks for the rows again.
func (r *rows) again() {
	r.asking++
	r.window("", 0, r.limit, func(a Answer, err error) {
		if errors.Is(err, errOutdated) {
			return
		}
		if err == nil && !r.flat && a.whole() && r.last != nil && same(a.shown(), r.last.shown()) {
			return
		}
		if err != nil && r.flat && r.last != nil && same(r.about, r.got) {
			return // somebody may be writing in a card, and the column "error" says what is wrong
		}
		if r.flat && r.change(a) {
			return
		}
		r.first, r.kids, r.open, r.keys = &a, nil, nil, nil // after a failure there is nothing to list
		r.changes.Publish(inputs.Change{Kind: inputs.ChangeReload})
		r.first = nil
		r.openRows()
	})
}

// shown is what of an answer is on the screen.
func (a Answer) shown() Answer { a.Again = 0; return a }

// whole reports whether all there is to list is in a.
func (a Answer) whole() bool {
	var asks func([]Row) bool
	asks = func(rows []Row) bool {
		return slices.ContainsFunc(rows, func(r Row) bool { return r.HasKids || asks(r.Kids) })
	}
	return (a.Total == nil || *a.Total <= len(a.Rows)) && !asks(a.Rows)
}

// list is page for the top rows from offset on, whose keys it keeps for change.
func (r *rows) list(a Answer, offset int) inputs.Page {
	if offset == 0 {
		r.columns, r.last, r.got = a.Columns, &a, r.about
	}
	if r.flat {
		r.keys = r.keys[:min(offset, len(r.keys))]
		for _, row := range a.Rows {
			r.keys = append(r.keys, row.Key)
		}
	}
	return r.page(a)
}

// change brings the cards to the rows of a, and reports false when they have to be made
// again: there are more than one window has. The card of a row that has moved past others is
// made again; as few are as can be, and those that somebody is typing in last.
func (r *rows) change(a Answer) bool {
	if a.Total != nil && *a.Total > len(a.Rows) || len(r.keys) > r.limit && r.limit > 0 && !r.grows {
		return false
	}
	now := make([]string, len(a.Rows))
	for i, row := range a.Rows {
		now[i] = row.Key
	}
	was, stay := r.keys, inOrder(r.keys, now, r.held)
	r.keys, r.last, r.got = now, &a, r.about
	for _, k := range was {
		if !stay[k] {
			r.changes.Publish(inputs.Change{Kind: inputs.ChangeRemove, Key: inputs.RowKey(k)})
		}
	}
	for i, item := range r.page(a).Items {
		c := inputs.Change{Kind: inputs.ChangeInsert, Index: i, Key: item.Key, Item: &item}
		if stay[string(item.Key)] {
			c.Kind = inputs.ChangeUpdate
		}
		r.changes.Publish(c)
	}
	return true
}

// inOrder are the keys that was and now have in the same order: as many as there can be of those
// that are held, and then of the others.
func inOrder(was, now []string, held func(key string) bool) map[string]bool {
	at := map[string]int{}
	for i, k := range now {
		at[k] = i
	}
	// long[i] is how many there are up to was[i], with it, where one that is held counts more
	// than all others, and before[i] the last one before it.
	long, before, end := make([]int, len(was)), make([]int, len(was)), -1
	for i, k := range was {
		before[i] = -1
		if _, there := at[k]; !there {
			continue
		}
		counts := 1
		if held != nil && held(k) {
			counts += len(was)
		}
		long[i] = counts
		for j := range i {
			if long[j]+counts > long[i] && long[j] > 0 && at[was[j]] < at[k] {
				long[i], before[i] = long[j]+counts, j
			}
		}
		if end < 0 || long[i] > long[end] {
			end = i
		}
	}
	out := map[string]bool{}
	for i := end; i >= 0; i = before[i] {
		out[was[i]] = true
	}
	return out
}

func (r *rows) window(parent string, offset, limit int, done func(Answer, error)) {
	asked := r.asking
	window := map[string]any{"offset": offset, "limit": limit}
	if parent != "" {
		window["parent"] = parent
	}
	r.ask(window, func(a Answer, err error) {
		if r.asking != asked {
			err = errOutdated
		}
		done(a, err)
	})
}

// page is an answer as the Tree takes it. It keeps the rows below others.
func (r *rows) page(a Answer) inputs.Page {
	out := inputs.Page{Items: make([]inputs.Row, 0, len(a.Rows)), Total: len(a.Rows)}
	if a.Total != nil {
		out.Total = *a.Total
	}
	for _, row := range a.Rows {
		if len(row.Kids) > 0 && !row.HasKids {
			if r.kids == nil {
				r.kids = map[string][]Row{}
			}
			r.kids[row.Key] = row.Kids
		}
		open, said := r.toggled[row.Key]
		if (open || row.Open && !said) && (row.HasKids || len(row.Kids) > 0) && !r.flat {
			r.open = append(r.open, row.Key)
		}
		out.Items = append(out.Items, inputs.Row{Key: inputs.RowKey(row.Key), Label: row.Label, Detail: row.Detail, Icon: row.Icon,
			HasKids: row.HasKids || len(row.Kids) > 0, Record: recordOf(row.Record, r.columns)})
	}
	return out
}

// readAnswer is a handler's answer, and its columns for the records.
func readAnswer(raw json.RawMessage) (Answer, map[string]any, error) {
	var a Answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return a, nil, err
	}
	var all map[string]any
	if err := json.Unmarshal(raw, &all); err != nil {
		return a, nil, err
	}
	delete(all, "rows")
	return a, all, nil
}
