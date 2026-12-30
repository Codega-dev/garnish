package servedpage

import (
	"encoding/json"
	"strconv"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// Step is a command that a wire runs once its handler has answered (Wire.Then).
type Step struct {
	Command string
	Args    []Arg
}

// Steps run one after another.
type Steps []Step

// pageCommands are the commands that a page has of its own: see Commands.
var pageCommands = map[string]bool{"refresh": true, "toggle": true, "more": true, "clear": true, "expand": true, "set": true}

// took shows what the handler of w answered, under the wire's Answer.
func (s *scope) took(w Wire, raw json.RawMessage, err error) {
	if w.Answer == "" {
		return
	}
	if err != nil {
		s.showOnly(w.Answer, answeredBy(map[string]any{"error": err.Error()}, err))
		return
	}
	var columns map[string]any
	_ = json.Unmarshal(raw, &columns) // an answer that is no object has no columns
	columns = answeredBy(columns, nil)
	s.answered[w.Answer] = columns
	s.show(w.Answer, false, s.card, columns)
}

// then goes on after the handler of w has answered: as the wire says, or, as it may have
// changed what is listed, by asking every list again.
func (s *scope) then(w Wire, row *inputs.RowActivated, answer json.RawMessage) {
	if w.Then == nil {
		s.Refresh()
		return
	}
	var columns map[string]any
	_ = json.Unmarshal(answer, &columns) // an answer that is no object has no columns
	for _, step := range w.Then {
		s.reply = columns
		args := s.args(step.Args, row)
		s.reply = nil
		s.do(command{in: s, wire: Wire{SenderID: w.SenderID, Signal: w.Signal, Command: step.Command}, args: args, row: row})
	}
}

// refreshSome is the command "refresh": it asks the lists again whose ids are in args without
// a name, and all of the page without any. The arguments with a name go to their handlers this
// once.
func (s *scope) refreshSome(args Args) {
	var ids []string
	named := Args{}
	for name, value := range args {
		if _, err := strconv.Atoi(name); err == nil { // its position: see Arg
			ids = append(ids, text(value))
		} else {
			named[name] = value
		}
	}
	s.once = named
	defer func() { s.once = nil }()
	if len(ids) == 0 {
		s.Refresh()
		return
	}
	for _, id := range ids {
		if it := s.list(id); it != nil {
			s.askAgain(it)
		}
	}
}

// clear empties the fields whose ids are in args: they hold what a new one does.
func (s *scope) clear(args Args) {
	for _, id := range args {
		id := text(id)
		w := s.find(id)
		if w == nil {
			continue
		}
		var held []string
		for _, out := range s.made[id].Outputs {
			held = append(held, out.Accessor)
		}
		if held == nil {
			held = []string{"Value"} // of a picker, which declares no output
		}
		for _, name := range append(held, "Values") {
			if spec, ok := s.property(id, name); ok && spec.Set != nil {
				assign(spec, w, empty(spec))
			}
		}
		w.Base().Repaint()
	}
}

// setProperty is the command "set".
func (s *scope) setProperty(args Args) {
	id := args.Text("widget")
	if w := s.find(id); w != nil {
		s.setColumn(w, Field{Target: id, Property: args.Text("property")}, args["value"])
	}
}

func empty(spec catalog.FieldSpec) any {
	if spec.Default == nil {
		return ""
	}
	return spec.Default
}
