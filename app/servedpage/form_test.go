package servedpage

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
)

// findPage looks for tasks: a field, a choice of projects, the tasks found with the lines in
// them, and a form to add one.
const findPage = `package views

type Find struct{}

func (find *Find) Build() {
	ask := inputs.NewTextInput("ask")
	find.AddChild(ask)
	where := inputs.NewComboBox("where", []string{})
	where.Multiple = true
	find.AddChild(where)
	wait := inputs.NewLabel("wait", "Searching")
	wait.SetVisible(false)
	find.AddChild(wait)
	head := inputs.NewLabel("head", "")
	find.AddChild(head)
	all := inputs.NewContainer("all")
	find.AddChild(all)
	card := inputs.NewContainer("card")
	all.AddChild(card)
	name := inputs.NewLink("name", "")
	card.AddChild(name)
	lines := inputs.NewContainer("lines")
	card.AddChild(lines)
	line := inputs.NewLabel("line", "")
	lines.AddChild(line)
	rest := inputs.NewButton("rest", "All lines")
	card.AddChild(rest)
	more := inputs.NewButton("more", "More")
	find.AddChild(more)
	add := inputs.NewButton("add", "Add")
	find.AddChild(add)
	made := inputs.NewLabel("made", "")
	made.SetSelectable(true)
	find.AddChild(made)
}

const FindBindings = ` + "`" + `{
  "Lists": [
    {"Target": "where", "Handler": "tasks.projects"},
    {"Target": "all", "Card": "card", "Handler": "tasks.find", "First": 2, "More": 3, "Needs": ["ask"],
     "Args": [{"Name": "ask", "Widget": "ask", "Output": "value"}, {"Name": "in", "Widget": "where", "Output": "Values"}]},
    {"Target": "lines", "Card": "line", "Column": "lines", "First": 1, "More": 9}],
  "Records": [
    {"Fields": [{"Target": "ask", "Column": "ask"}, {"Target": "where", "Column": "in", "Property": "Values"}]},
    {"List": "all", "Fields": [{"Target": "head", "Column": "head"}, {"Target": "head", "Column": "answered", "Property": "Visible"},
      {"Target": "wait", "Column": "asking", "Property": "Visible"}, {"Target": "more", "Column": "left", "Property": "Visible"}]},
    {"List": "all", "Selected": true, "Fields": [{"Target": "name", "Column": "title", "Property": "Text"}]},
    {"List": "lines", "Fields": [{"Target": "rest", "Column": "left", "Property": "Visible"}]},
    {"List": "lines", "Selected": true, "Fields": [{"Target": "line", "Column": "label"}]},
    {"List": "new", "Fields": [{"Target": "made", "Column": "id"}, {"Target": "made", "Column": "error"}]}],
  "Wires": [
    {"SenderID": "ask", "Signal": "Submitted", "Command": "refresh", "Args": [{"Value": "all"}]},
    {"SenderID": "more", "Signal": "Clicked", "Command": "more", "Args": [{"Value": "all"}]},
    {"SenderID": "rest", "Signal": "Clicked", "Command": "more", "Args": [{"Value": "lines"}]},
    {"SenderID": "add", "Signal": "Clicked", "Command": "tasks.add", "Args": [{"Name": "title", "Widget": "ask"}],
     "Answer": "new", "Then": [{"Command": "clear", "Args": [{"Value": "ask"}]}, {"Command": "open", "Args": [{"Name": "task", "List": "new", "Column": "id"}]}]}]}` + "`" + `
`

type findRig struct{ *rig }

func openFind(t *testing.T) *findRig {
	t.Helper()
	r := &findRig{&rig{T: t}}
	v, err := New("find", findPage, Options{Owner: "tasks", Words: NewVocabulary("Label", "Container", "Link", "TextInput", "ComboBox", "Button"),
		Call: func(handler string, args map[string]any, done func(json.RawMessage, error)) {
			r.calls = append(r.calls, call{handler, args, done})
		},
		Commands: Commands{"open": func(a Args) { r.ran = append(r.ran, "open "+a.Text("task")) }, "message": func(Args) {}}})
	if err != nil {
		t.Fatal(err)
	}
	r.View = v
	r.win = mainwindow.NewMainWindow(v)
	r.frame()
	r.want("gaps", v.Gaps(), []string(nil))
	return r
}

func (r *findRig) at(id string) core.Widget { return core.FindByID(r.View, id) }
func (r *findRig) shows(id string) bool     { return r.at(id).Base().OwnVisible() }
func (r *findRig) press(in core.Widget, id string) {
	core.FindByID(in, id).(*inputs.Button).TriggerClick()
	r.frame()
}
func (r *findRig) cards() []core.Widget { return r.at("all").Base().Children() }

func (r *findRig) look(word string) call {
	r.Helper()
	r.at("ask").(*inputs.TextInput).SetText(word)
	r.all.run(r.bindings.Wires[0], nil)
	return r.next("tasks.find")
}

const twoFound = `{"head":"5 found","total":5,"rows":[
  {"key":"a","record":{"title":{"text":"Dig deep","marks":[[4,8]]},"lines":[{"key":"1","label":"one"},{"key":"2","label":"two"},{"key":"3","label":"three"}]}},
  {"key":"b","record":{"title":"Water"}}]}`

func TestASearch(t *testing.T) {
	r := openFind(t)
	box := r.at("where").(*inputs.ComboBox)
	r.SetRow(map[string]any{"ask": "", "in": []any{"g"}})
	r.next("tasks.projects").done(json.RawMessage(`{"rows":[{"key":"s","label":"Shed"},{"key":"g","label":"Garden"}]}`), nil)
	r.want("picked before the options came", box.Values(), []string{"g"})
	r.want("nothing is asked without a word", len(r.calls), 0)
	r.want("nor answered", r.shows("head"), false)

	c := r.look("deep")
	r.want("arguments", []any{c.args["ask"], c.args["in"], c.args["limit"]}, []any{"deep", []string{"g"}, 2})
	r.want("asking", []bool{r.shows("wait"), r.shows("head")}, []bool{true, false})
	c.done(json.RawMessage(twoFound), nil)
	r.frame()
	r.want("answered", []bool{r.shows("wait"), r.shows("head"), r.shows("more")}, []bool{false, true, true})
	r.want("found", len(r.cards()), 2)
	name := core.FindByID(r.cards()[0], "name").(*inputs.Link)
	r.want("marks", []any{name.Text, name.Runs}, []any{"Dig deep", []inputs.LabelRun{{Text: "Dig "}, {Text: "deep", Strong: true}}})

	// The lines are in the row, one at first.
	lines := core.FindByID(r.cards()[0], "lines")
	r.want("lines", len(lines.Base().Children()), 1)
	r.want("no more in the other", core.FindByID(r.cards()[1], "rest").Base().OwnVisible(), false)
	r.press(r.cards()[0], "rest")
	r.want("all lines", len(lines.Base().Children()), 3)
	r.want("and no more", core.FindByID(r.cards()[0], "rest").Base().OwnVisible(), false)

	// More brings rows, and leaves what is there.
	first := r.cards()[0]
	r.press(r.View, "more")
	c = r.next("tasks.find")
	r.want("more", c.args["limit"], 5)
	r.want("what is there stays", r.shows("head"), true)
	c.done(json.RawMessage(`{"head":"5 found","total":5,"rows":[{"key":"a"},{"key":"b"},{"key":"c"},{"key":"d"},{"key":"e"}]}`), nil)
	r.frame()
	r.want("all found", len(r.cards()), 5)
	r.want("the same card", r.cards()[0] == first, true)
	r.want("no more", r.shows("more"), false)
	r.want("something else starts anew", r.look("wet").args["limit"], 2)
	r.want("no call", len(r.calls), 0)
}

func TestLaterAnswersOfAFailedSearch(t *testing.T) {
	r := openFind(t)
	r.next("tasks.projects").done(nil, errors.New("away"))
	r.look("deep").done(nil, errors.New("away"))
	r.frame()
	r.want("neither asking nor answered", []bool{r.shows("wait"), r.shows("head")}, []bool{false, false})
}

func TestAWireGoesOn(t *testing.T) {
	r := openFind(t)
	r.next("tasks.projects").done(json.RawMessage(`{"rows":[]}`), nil)
	r.want("selectable", r.at("made").(*inputs.Label).Selectable, true)
	ask := r.at("ask").(*inputs.TextInput)
	ask.SetText("Sweep")
	r.press(r.View, "add")
	r.next("tasks.add").done(nil, errors.New("no room"))
	r.want("an error ends it", []any{ask.Text(), r.text("made"), len(r.ran)}, []any{"Sweep", "no room", 0})
	r.press(r.View, "add")
	r.next("tasks.add").done(json.RawMessage(`{"id":"t7"}`), nil)
	r.want("the field is empty", ask.Text(), "")
	r.want("the answer", r.all.answered["new"]["id"], "t7")
	r.want("ran", r.ran, []string{"open t7"})
	r.want("nothing is asked again", len(r.calls), 0)
}
