package cards

import (
	"strconv"
	"strings"

	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// NotesList is the Notes tab's index of the active design's open notes: a
// caption with the count, then one clickable row per note (mark number,
// text and where it is). It never writes: activating a row publishes the
// note so the host can jump to its mark. With no notes it hides the
// caption and rows and shows the empty-state label.
//
// **invariant:** no row holds a text input, Resolve or filter; the list
// only indexes notes and publishes NoteActivated.
type NotesList struct {
	*core.BaseWidget

	caption   *inputs.Label
	rowsBox   *inputs.Container
	empty     *inputs.Label
	src       *noteRowsSource
	activated core.Publisher[NoteRow]
}

func init() {
	catalog.Register(catalog.Widget{
		Name:        "NotesList",
		Summary:     "The open notes of the active design: a count caption and one clickable row per note (mark, text or No text yet, where); activating a row publishes NoteActivated.",
		Category:    "",
		Constructor: "NewNotesList",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(string) core.Widget { return NewNotesList() },
		Fields:      []catalog.FieldSpec{},
		Signals: []catalog.SignalEntry{
			{Name: "NoteActivated", ParamType: "NoteRow"},
		},
	})
	// The no-arg constructor is a project-widget shape: registration lets
	// goread/gowrite emit and parse cards.NewNotesList() with no id arg.
	sourcetrip.RegisterProjectWidget("NotesList", sourcetrip.ProjectWidget{
		Qualifier: "cards",
		Build:     func(string) core.Widget { return NewNotesList() },
		EmitGoCall: func(varName, _, targetPkg string) string {
			if targetPkg == "cards" {
				return varName + " := NewNotesList()"
			}
			return varName + " := cards.NewNotesList()"
		},
	})
}

// NewNotesList constructs the card: Build() installs the designer-defined
// layout and row template, then the controls are resolved and the list is
// seeded empty.
func NewNotesList() *NotesList {
	list := &NotesList{BaseWidget: core.NewBaseWidget("design-notes")}
	list.Build()
	list.caption, _ = core.FindByID(list, "design-notes-caption").(*inputs.Label)
	list.rowsBox, _ = core.FindByID(list, "design-notes-rows").(*inputs.Container)
	list.empty, _ = core.FindByID(list, "design-notes-empty").(*inputs.Label)
	list.SetNotes(nil)
	return list
}

// SetNotes replaces the list with rows: the caption reads the count, one
// row stamps per note, and with no rows the empty-state label is the only
// thing shown.
func (l *NotesList) SetNotes(rows []NoteRow) {
	if l == nil {
		return
	}
	if l.src == nil {
		l.src = &noteRowsSource{}
	}
	l.src.Reseed(rows)
	n := len(rows)
	if l.caption != nil {
		if n > 0 {
			l.caption.SetText(countOf(n, "open note"))
		} else {
			l.caption.SetText("")
		}
		l.caption.Base().SetVisible(n > 0)
	}
	if l.rowsBox != nil {
		l.rowsBox.Base().SetVisible(n > 0)
	}
	if l.empty != nil {
		l.empty.Base().SetVisible(n == 0)
	}
	l.Repaint()
}

// SubscribeNoteActivated registers fn to be called with the note of the
// row activated. It returns the unsubscribe handle.
func (l *NotesList) SubscribeNoteActivated(fn func(NoteRow)) func() {
	if l == nil || fn == nil {
		return func() {}
	}
	return l.activated.Subscribe(fn)
}

// rowsSource returns the source the rows container binds to, creating it
// on first use (Build's bindData asks for it before the constructor
// resolves the controls).
func (l *NotesList) rowsSource() data.PagedSource[data.Row] {
	if l.src == nil {
		l.src = &noteRowsSource{}
	}
	return l.src
}

// noteFromRecord reads the note the row source stamped into r.
func noteFromRecord(r data.Row) NoteRow {
	if n, ok := r.Record["note"].(NoteRow); ok {
		return n
	}
	return NoteRow{}
}

// noteRowsSource is the synchronous in-memory source behind the stamped
// rows: every SetNotes reseeds it wholesale and publishes Reload, so the
// binding stamps one row per note with no pump.
type noteRowsSource struct {
	items   []NoteRow
	changes core.Publisher[data.Change[data.Row]]
}

// Changes is the broadcast point the binding subscribes to.
func (s *noteRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the note rows and invokes done synchronously, so the bound
// container populates during layout. Total is the full row count.
func (s *noteRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	items := make([]data.Row, 0, end-offset)
	for i := offset; i < end; i++ {
		r := s.items[i]
		items = append(items, data.Row{
			Key:    data.Key(strconv.Itoa(i) + ":" + r.ID),
			Label:  r.Text,
			Record: map[string]any{"note": r},
		})
	}
	done(data.Page[data.Row]{Items: items, Total: total}, nil)
}

// Reseed replaces the notes and reloads the binding.
func (s *noteRowsSource) Reseed(rows []NoteRow) {
	s.items = append(s.items[:0], rows...)
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// noteIsEmptyText reports whether a note's text reads as unwritten.
func noteIsEmptyText(text string) bool {
	return strings.TrimSpace(text) == ""
}
