package servedpage

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Call asks a handler of the server under the person's own key. done runs once, in the
// goroutine of the user interface, also when the page was closed meanwhile: what somebody
// changed last may wait for it, and is lost without it. A host that can hear of no answer any
// more closes the page (View.Close) and runs done at once, with an empty answer ({}). It need not
// run once the person has signed out.
type Call func(handler string, args map[string]any, done func(json.RawMessage, error))

// Args are the arguments of a command, by name.
type Args map[string]any

// Text is an argument as text, "" for one that is not there.
func (a Args) Text(name string) string { return text(a[name]) }

// Commands are what a page may have the host do, by name. A name has no dot: with one
// it is a handler of the page's owner. The names that hosts share:
//
//	open     goes to "href", a page of the application or an address
//	close    puts the page away
//	message  shows "text"
//	copy     puts "text" on the clipboard
//	save     gives the person a file: its "name", and what is in it as "text", or as "data"
//	         in base64. It runs after a press only, or after what a handler answered to one
//
// The page has some of its own. Their arguments without a name are ids of widgets:
// "refresh" asks these lists again, or without ids all. Its arguments with a name go to the
// lists' handlers that once, beside the lists' own, such as what a button is to do to what
// is listed. "toggle" shows the widgets, or hides those that are shown, "more" shows more
// rows of the lists (List.First), and "clear" empties the fields. "expand" opens the row of
// a Tree that was clicked, or closes it, where there are rows below it. "set" gives the
// "property" of a "widget" a "value". A chart of points has "unselect", "mark" and
// "overview" (plot.go).
type Commands map[string]func(Args)

// Options is what a host gives a page. All but Owner, Words and Call may be left out.
type Options struct {
	// Owner is who serves the page: a plugin's name, or "omni" for the server itself.
	Owner    string
	Words    *Vocabulary
	Call     Call
	Commands Commands
	// Params are values of the host that a page can pass on (Arg.Param), such as what
	// the page is about.
	Params map[string]any
	// Slots make the parts of the host that a page has room for, by name. One answers nil
	// when there is nothing to show. The part is let go when the slot is filled again.
	Slots map[string]func(Args) core.Widget
	// Subscribe has heard run after a message on a channel of the server, until stop. The
	// host says which it hears, and brings many in a short time together. It runs heard in the
	// goroutine of the user interface, where it touches widgets. Without it a list with On is
	// not asked again by itself, which is a gap.
	Subscribe func(channel string, heard func()) (stop func())
	// PickFile has the person choose a file, those with one of the endings first, and gives
	// what is in it. done does not run when they choose none. Without it no command that wants
	// a file runs.
	PickFile func(endings []string, done func(name string, data []byte, err error))
	// Confirm asks the person, and runs yes when they agree. Without it no command that
	// wants a question runs.
	Confirm func(q Question, yes func())
}

// Question is what a page has the host ask: OK is what the button that agrees says.
type Question struct{ Title, Body, OK string }

// View is a page on the screen.
//
// **invariant:** after Close, or once it is unmounted, no answer reaches a widget.
type View struct {
	*core.BaseWidget
	page
	o      Options
	all    *scope // the page's own
	over   bool
	narrow bool         // the page is as narrow as a phone, see stack
	menu   *inputs.Menu // the last one opened
	once   Args         // what a "refresh" adds to the lists' own, while it asks

	setting int // columns are being shown: what changes by that is no doing of the person's
	typing  map[field]*typed
	next    []command // changes that wait for those before them, the oldest first
	turn    []command // what waits for the server to have what is typed or changed

	missing bool // see Missing
}

// New builds the page kind from its source, and asks for the rows of its lists.
//
// **On error:** the source cannot be read as a page (see read), or a binding is wrong:
// it names a widget that the source does not declare, or a handler of somebody else.
func New(kind, source string, o Options) (*View, error) {
	p, err := read(kind+"-root", source, o.Words)
	if err != nil {
		return nil, fmt.Errorf("the page %q of %s: %w", kind, o.Owner, err)
	}
	if err := p.check(o.Owner); err != nil {
		return nil, fmt.Errorf("the page %q of %s: %w", kind, o.Owner, err)
	}
	v := &View{BaseWidget: core.NewBaseWidget(kind + "-served"), page: *p, o: o}
	v.SetSelf(v)
	v.SetLayout(layout.NewVerticalLayout(0))
	v.AddChild(p.root) // hand-compose: dynamic the page comes from the server 2026-12-29
	v.AddUnmountCancel(v.Close)
	v.markCards()
	v.all = newScope(v, nil, "", v.root, nil)
	for _, r := range v.bindings.Records {
		for _, f := range r.Fields {
			if _, made := v.made[f.Target]; !made {
				continue // a gap already
			}
			if _, ok := v.fieldOf(f); !ok {
				v.gap(fmt.Sprintf("%s: nothing to show the column %q in", f.Target, f.Column))
			}
		}
	}
	for _, l := range v.bindings.Lists { // a card shows only with a row, and its gaps before
		if in := v.card(l.Card); l.Card != "" && in != nil {
			sample := newScope(v, v.all, l.Card, in, nil)
			sample.dry = true
			sample.bind()
		}
	}
	v.all.bind()
	for _, gap := range v.gaps {
		log.Printf("servedpage: %s of %s: %s", kind, o.Owner, gap)
	}
	return v, nil
}

// Title is what the page is called, "" when it does not say.
func (v *View) Title() string {
	title := v.bindings.Title
	for name, value := range v.o.Params {
		title = strings.ReplaceAll(title, "{"+name+"}", text(value))
	}
	return title
}

// Width is how wide the page wants to be at most, "" when it does not say.
func (v *View) Width() string { return v.bindings.Width }

// Gaps are the parts of the page that this application could not show.
func (v *View) Gaps() []string { return slices.Clone(v.gaps) }

// Close stops the page. What is typed and what waits for that goes to the server still.
// Answers that are still to come are dropped.
func (v *View) Close() {
	v.over = true
	v.all.close()
}

// check finds the bindings that can never work. A widget that the source declares and
// the application does not have is a gap and no mistake.
func (p *page) check(owner string) error {
	for _, l := range p.bindings.Lists {
		if !p.declared[l.Target] {
			return fmt.Errorf("a list for %q, which is no widget of it", l.Target)
		}
		if l.Column == "" && l.Of == "" && !ownedBy(l.Handler, owner) {
			return fmt.Errorf("the list %q asks %q, which is no handler of %s", l.Target, l.Handler, owner)
		}
	}
	for _, r := range p.bindings.Records {
		for _, f := range r.Fields {
			if !p.declared[f.Target] {
				return fmt.Errorf("a column for %q, which is no widget of it", f.Target)
			}
		}
	}
	for _, s := range p.bindings.Slots {
		if !p.declared[s.Target] {
			return fmt.Errorf("a slot in %q, which is no widget of it", s.Target)
		}
	}
	for _, w := range p.bindings.Wires {
		if !p.declared[w.SenderID] {
			return fmt.Errorf("a wire from %q, which is no widget of it", w.SenderID)
		}
	}
	return nil
}

// gap notes what does not show, once.
func (p *page) gap(what string) {
	if !slices.Contains(p.gaps, what) {
		p.gaps = append(p.gaps, what)
	}
}

func ownedBy(handler, owner string) bool { return owner != "" && strings.HasPrefix(handler, owner+".") }

// --- what is shown -------------------------------------------------------------------

// Refresh asks every list again. What they show stays until the answer.
func (v *View) Refresh() { v.all.refresh() }

// SetRow shows the columns of a row that the host has, in the records without a list.
func (v *View) SetRow(row map[string]any) { v.all.show("", false, "", row) }

// fieldOf is the property that f sets.
func (p *page) fieldOf(f Field) (catalog.FieldSpec, bool) {
	name := f.Property
	if name == "" {
		in := p.made[f.Target].Inputs
		if len(in) == 0 {
			return catalog.FieldSpec{}, false
		}
		name = in[0].Property
	}
	return p.property(f.Target, name)
}

func (v *View) setColumn(w core.Widget, f Field, value any) {
	spec, ok := v.fieldOf(f)
	if !ok {
		return
	}
	marks, isMarked := markedText(value)
	if isMarked {
		value = marks.Text
	}
	v.setting++
	defer func() { v.setting-- }()
	if spec.Name == "Text" {
		setRuns(w, marks.runs())
	}
	if _, isTexts := spec.Default.([]string); isTexts {
		assign(spec, w, texts(value))
	} else if _, isTime := spec.Default.(time.Time); isTime {
		at, _ := time.Parse(time.RFC3339, text(value)) // none is the zero time
		assign(spec, w, at.Local())
	} else if spec.Type == catalog.FieldBool {
		assign(spec, w, holds(value))
	} else if i := slices.IndexFunc(spec.Options, func(o catalog.FieldOption) bool { return text(o.Value) == text(value) }); i >= 0 {
		assign(spec, w, spec.Options[i].Value) // of the type that the property has
	} else if typed, err := catalog.DecodeFieldValue(spec, text(value)); err == nil {
		assign(spec, w, typed)
	}
	w.Base().Repaint()
}

// holds is a column as yes or no: something is there, and it is not false, zero or
// empty.
func holds(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case []any:
		return len(v) > 0
	}
	t := text(v)
	return t != "" && t != "0"
}

// text is a value of JSON as a person reads it.
func text(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		out := make([]string, len(v))
		for i, e := range v {
			out[i] = text(e)
		}
		return strings.Join(out, ", ")
	}
	return fmt.Sprint(v)
}

// Update asks for what has come to be shown.
func (v *View) Update() {
	if !v.over {
		v.all.update()
	}
}

// --- what a page does ------------------------------------------------------------------

func (s *scope) connect(w Wire) {
	sender := s.find(w.SenderID)
	if sender == nil {
		return // a gap already
	}
	subscribe := s.o.Words.signals[s.made[w.SenderID].Name+"."+w.Signal]
	if s.connectCell(w, sender) {
		// a signal about a cell
	} else if subscribe == nil || !subscribe(sender, func(row *inputs.RowActivated) {
		if it := s.listAt(sender); s.setting == 0 && (it == nil || !it.filling) {
			s.run(w, row)
		}
	}) {
		s.gap(w.SenderID + ": no signal " + w.Signal)
	}
	if w.Menu == nil {
		s.checkCommand(w)
	}
	for _, c := range w.Menu {
		if c.Command != "" {
			s.checkCommand(c.wire(w))
		}
	}
}

// checkCommand notes a command that this application does not have.
func (s *scope) checkCommand(w Wire) {
	for _, step := range append(Steps{{w.Command, w.Args}}, w.Then...) {
		if s.o.Commands[step.Command] == nil && !pageCommands[step.Command] && !ownedBy(step.Command, s.o.Owner) {
			s.gap(fmt.Sprintf("%s: this application has no command %q", w.SenderID, step.Command))
		}
		if why := (Wire{Signal: w.Signal, Command: step.Command}).noSave(); why != "" {
			s.gap(w.SenderID + ": " + why)
		}
		s.checkArgs(step.Args)
	}
	if _, why := s.file(w); why != "" {
		s.gap(w.SenderID + ": " + why)
	}
	for _, step := range w.Then {
		if hasFile(step.Args) {
			s.gap(w.SenderID + ": a file is asked for before a command, and not after it")
		}
	}
	if w.Confirm != nil && s.o.Confirm == nil {
		s.gap(fmt.Sprintf("%s: this application cannot ask before %q", w.SenderID, w.Command))
	}
}

// checkArgs notes the arguments that will never be there.
func (s *scope) checkArgs(list []Arg) {
	for _, a := range list {
		if a.Column != "" {
			continue // of a list, as its answers have it
		}
		if def, made := s.made[a.Widget]; a.Widget != "" && !(def.Name == "Tree" && (a.Output == "" || a.Output == "selectedRow" || a.Output == "checked" || a.Output == "unchecked")) {
			_, isProperty := def.LookupField(a.Output)
			if !made || !isProperty && !slices.ContainsFunc(def.Outputs, func(o catalog.BindOutput) bool { return a.Output == "" || a.Output == o.Field }) {
				s.gap(fmt.Sprintf("%s: no output %q for the argument %s", a.Widget, a.Output, a.Name))
			}
		}
	}
}

// run carries out a wire's command, once the person agreed where it asks.
func (s *scope) run(w Wire, row *inputs.RowActivated) {
	if s.over() {
		return
	}
	if w.Menu != nil {
		s.offer(w, row)
		return
	}
	c := command{in: s, wire: w, args: s.args(w.Args, row), row: row}
	s.withFile(w, c.args, func() { s.agreed(c) })
}

// agreed carries out c, once the person agreed where its wire asks.
func (s *scope) agreed(c command) {
	if q := c.wire.Confirm; q != nil {
		if s.o.Confirm == nil {
			return
		}
		body := s.args([]Arg{q.Body}, c.row)[cmp.Or(q.Body.Name, "0")]
		s.o.Confirm(Question{q.Title, text(body), q.OK}, func() {
			if !s.over() {
				s.inTurn(c)
			}
		})
		return
	}
	s.settle(c)
}

func (s *scope) do(c command) {
	if s.over() {
		return
	}
	w, args, row := c.wire, c.args, c.row
	switch host := s.o.Commands[w.Command]; {
	case w.noSave() != "": // a gap
	case host != nil:
		host(args)
	case w.Command == "refresh":
		s.refreshSome(args)
	case w.Command == "more":
		s.more(args)
	case w.Command == "clear":
		s.clear(args)
	case w.Command == "toggle":
		for _, id := range args {
			if at := s.find(text(id)); at != nil {
				at.Base().SetVisible(!at.Base().IsVisible())
				focusIn(at)
			}
		}
	case w.Command == "expand":
		s.expand(w.SenderID, row)
	case w.Command == "set":
		s.setProperty(args)
	case s.plotCommand(w.Command, args):
	case ownedBy(w.Command, s.o.Owner):
		if w.Answer != "" {
			s.waiting(w.Answer)
		}
		s.o.Call(w.Command, args, func(raw json.RawMessage, err error) {
			defer s.goOn()
			c.ended(err)
			if s.over() {
				if err != nil && !s.View.over { // a card that is gone: the person is still there
					s.tell(nil, err)
				}
				return
			}
			s.tell(raw, err)
			s.took(w, raw, err)
			if err == nil {
				s.then(w, row, raw)
			}
		})
		return
	}
	c.ended(nil)
	s.goOn()
}

// expand opens or closes a row of the list id.
func (s *scope) expand(id string, row *inputs.RowActivated) {
	tree, ok := s.find(id).(*inputs.Tree)
	if !ok || row == nil || row.Node == nil {
		return
	}
	for _, it := range s.lists {
		key := string(row.Key)
		if _, opened := it.toggled[key]; it.Target == id && (opened || it.kids[key] != nil || row.Node.HasUnloadedChildren) {
			tree.ToggleExpand(row.Node)
		}
	}
}

// nameOf is what the argument at i is called.
func nameOf(a Arg, i int) string { return cmp.Or(a.Name, strconv.Itoa(i)) }

// args are the values of a call's arguments now, but for a file.
func (s *scope) args(list []Arg, row *inputs.RowActivated) Args {
	for at := s; row == nil && at != nil; at = at.outer {
		row = at.row
	}
	out := Args{}
	for i, a := range list {
		name := nameOf(a, i)
		switch {
		case a.Param != "":
			out[name] = s.o.Params[a.Param]
		case a.Answer != "":
			out[name] = s.reply[a.Answer]
		case a.List != "":
			out[name] = s.answer(a.List)[a.Column]
		case a.Widget != "" && a.Column != "":
			out[name] = s.chosen(a.Widget)[a.Column]
		case a.Widget != "":
			out[name] = s.output(a.Widget, a.Output)
		case a.FromKey && row != nil:
			out[name] = string(row.Key)
		case a.Column != "" && row != nil && row.Node != nil:
			out[name] = row.Node.Record[a.Column]
		default:
			out[name] = a.Value
		}
		if out[name] == nil {
			delete(out, name) // nothing is the same as not said
		}
	}
	return out
}

// chosen are the columns of the row selected in a list, here or around.
func (s *scope) chosen(list string) map[string]any {
	for at := s; at != nil; at = at.outer {
		if columns, there := at.selected[list]; there {
			return columns
		}
	}
	return nil
}

// answer are the columns of the last answer of a list, here or around.
func (s *scope) answer(list string) map[string]any {
	for at := s; at != nil; at = at.outer {
		if columns, there := at.answered[list]; there {
			return columns
		}
	}
	return nil
}

// output is what a widget holds: the output of the catalog by that name, its first
// one for "".
func (s *scope) output(id, name string) any {
	w := s.find(id)
	if w == nil && s.outer != nil {
		return s.outer.output(id, name)
	}
	if tree, ok := w.(*inputs.Tree); ok && (name == "" || name == "selectedRow") {
		return tree.SelectedRowKey()
	} else if ok && (name == "checked" || name == "unchecked") {
		if it := s.listAt(tree); it != nil && it.boxes != nil {
			return it.checked(name == "checked")
		}
		return nil
	}
	if w == nil {
		return nil
	}
	for _, out := range s.made[id].Outputs {
		if name == "" || out.Field == name {
			if spec, ok := s.property(id, out.Accessor); ok && spec.Get != nil {
				return spec.Get(w)
			}
		}
	}
	if spec, ok := s.made[id].LookupField(name); ok && spec.Get != nil {
		if at, isTime := spec.Get(w).(time.Time); isTime {
			if at.IsZero() {
				return nil
			}
			return at.Format(time.RFC3339)
		}
		return spec.Get(w)
	}
	return nil
}
