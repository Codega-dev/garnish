package servedpage

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
)

const tablePage = `package views

type Table struct{}

func (table *Table) Build() {
	find := inputs.NewTextInput("find")
	table.AddChild(find)
	tasks_list := inputs.NewTree("tasks-list")
	tasks_list.HideRoot = true
	table.AddChild(tasks_list)
	begin := inputs.NewButton("begin", "Begin")
	table.AddChild(begin)
}

const TableBindings = ` + "`" + `{
  "Lists": [{"Target": "tasks-list", "Handler": "tasks.list", "Args": [{"Name": "find", "Widget": "find"}]}],
  "Wires": [
    {"SenderID": "find", "Signal": "Changed", "Command": "refresh", "Wait": 300},
    {"SenderID": "begin", "Signal": "Clicked", "Command": "tasks.begin", "Then": [{"Command": "open", "Args": [{"Name": "href", "Answer": "at"}, {"Name": "of", "Param": "project"}]}]},
    {"SenderID": "tasks-list", "Signal": "RowAction", "Menu": [
      {"Text": {"Column": "tip"}},
      {"Label": "Open", "Icon": "description", "When": {"Column": "href"}, "Command": "open", "Args": [{"Name": "href", "Column": "href"}]},
      {"Label": "Do it", "Detail": {"Column": "who"}, "When": {"Column": "todo"}, "Command": "tasks.do", "Args": [{"Name": "key", "FromKey": true}, {"Name": "day", "Column": "day"}],
        "Confirm": {"Title": "Do it?", "Body": {"Column": "tip"}, "OK": "Do"}}]}]}` + "`" + `
`

const week = `{"again": 2, "columns": [{"title":"Task","field":"label","stretch":true},{"title":"Monday","field":"mon","chip":true}],
  "rows": [{"key":"a","label":"Beds","open":true,"record":{"who":"Ann","mon":{"label":"MO","color":"Warning","tip":"Late","day":"mon","todo":true}},
    "kids":[{"key":"a1","label":"Dig","record":{"mon":{"label":"MO","color":"Success","tip":"Done","href":"/dig"}}}]}]}`

// tickAt has the page's clock say d after the start of the test.
func tickAt(t *testing.T) (after func(d time.Duration)) {
	start := time.Now()
	at := start
	now = func() time.Time { return at }
	t.Cleanup(func() { now = time.Now })
	return func(d time.Duration) { at = start.Add(d) }
}

func TestATableOfTheHandlers(t *testing.T) {
	after := tickAt(t)
	r := open(t, tablePage)
	r.want("gaps", r.Gaps(), []string(nil))
	r.next("tasks.list").done(json.RawMessage(week), nil)
	r.frame()
	r.want("rows", r.shown(), []string{"Beds", "Dig"})
	r.want("columns", len(r.tree().Columns()), 2)
	rows := r.tree().VisibleNodes()

	r.tree().FireRowAction(1, rows[0])
	items := r.View.menu.Items
	r.want("entries", len(items), 2)
	r.want("the line to read", []any{items[0].Label, items[0].Disabled}, []any{"Late", true})
	r.want("the entry", []any{items[1].Label, items[1].Detail}, []any{"Do it", "Ann"})
	items[1].OnClick()
	r.want("question", r.questions, []Question{{"Do it?", "Late", "Do"}})
	r.yes()
	c := r.next("tasks.do")
	r.want("arguments of the cell", c.args, map[string]any{"key": "a", "day": "mon"})
	c.done(nil, errors.New("no"))
	r.ran = nil

	r.tree().FireRowAction(1, rows[1])
	r.View.menu.Items[1].OnClick()
	r.want("the other cell's", r.ran, []string{`open {"href":"/dig"}`})

	r.all.do(command{in: r.all, wire: Wire{SenderID: "tasks-list", Command: "expand"}, row: &inputs.RowActivated{Key: "a1", Node: rows[1]}})
	r.want("a row with none below it", r.shown(), []string{"Beds", "Dig"})
	expand := func() {
		r.all.do(command{in: r.all, wire: Wire{SenderID: "tasks-list", Command: "expand"}, row: &inputs.RowActivated{Key: "a", Node: rows[0]}})
	}
	expand()
	r.want("closed by a click", r.shown(), []string{"Beds"})
	expand()
	r.want("and opened", r.shown(), []string{"Beds", "Dig"})

	// It is asked again after two seconds, and the same answer leaves the rows alone, also
	// the one that was closed. A new answer keeps that one closed too.
	r.tree().ToggleExpand(rows[0])
	r.frame()
	r.want("calls", len(r.calls), 0)
	after(3 * time.Second)
	r.frame()
	r.next("tasks.list").done(json.RawMessage(week), nil)
	r.want("the same row", r.tree().VisibleNodes()[0] == rows[0], true)
	r.want("closed", r.shown(), []string{"Beds"})
	after(6 * time.Second)
	r.frame()
	r.next("tasks.list").done(json.RawMessage(`{"rows":[{"key":"a","label":"Beds, new","open":true,"kids":[{"key":"a1","label":"Dig"}]}]}`), nil)
	r.frame()
	r.want("still closed", r.shown(), []string{"Beds, new"})
	after(time.Minute)
	r.frame()
	r.want("and no more", len(r.calls), 0)
}

// One question that fails does not end the following of what runs.
func TestWhatRunsIsFollowedOverAFailure(t *testing.T) {
	after := tickAt(t)
	r := open(t, tablePage)
	r.next("tasks.list").done(json.RawMessage(week), nil)
	after(3 * time.Second)
	r.frame()
	r.next("tasks.list").done(nil, errors.New("the line is cut"))
	r.frame()
	r.want("not at once", len(r.calls), 0)
	after(6 * time.Second)
	r.frame()
	r.next("tasks.list").done(json.RawMessage(`{"rows":[]}`), nil)
	after(time.Minute)
	r.frame()
	r.want("and no more", len(r.calls), 0)
}

func TestTypingAsksOnce(t *testing.T) {
	after := tickAt(t)
	r := open(t, tablePage)
	r.next("tasks.list").done(json.RawMessage(`{"rows":[]}`), nil)
	find := core.FindByID(r.View, "find").(*inputs.TextInput)
	find.SetText("d")
	r.all.run(r.bindings.Wires[0], nil)
	after(200 * time.Millisecond)
	r.frame()
	find.SetText("di")
	r.all.run(r.bindings.Wires[0], nil)
	after(400 * time.Millisecond)
	r.frame()
	r.want("while somebody types", len(r.calls), 0)
	after(600 * time.Millisecond)
	r.frame()
	r.want("then", r.next("tasks.list").args["find"], "di")
	r.want("once", len(r.calls), 0)
}

func TestThen(t *testing.T) {
	r := open(t, tablePage)
	r.next("tasks.list").done(json.RawMessage(`{"rows":[]}`), nil)
	core.FindByID(r.View, "begin").(*inputs.Button).TriggerClick()
	r.want("before the answer", len(r.ran), 0)
	r.next("tasks.begin").done(json.RawMessage(`{"at":"/new"}`), nil)
	r.want("ran", r.ran, []string{`open {"href":"/new","of":"garden"}`})
}

func TestToggleGivesTheKeyboard(t *testing.T) {
	r := open(t, tablePage)
	find := core.FindByID(r.View, "find").(*inputs.TextInput)
	find.SetVisible(false)
	dispatch.SetFocus(nil)
	r.View.Focus()
	r.want("a hidden field", dispatch.Focused() == nil, true)
	toggle := Wire{Command: "toggle", Args: []Arg{{Value: "find"}}}
	r.all.run(toggle, nil)
	r.want("one that is shown", dispatch.Focused() == core.Widget(find), true)
	r.want("shown", find.IsVisible(), true)
	dispatch.SetFocus(nil)
	r.all.run(toggle, nil)
	r.want("one that is hidden again", dispatch.Focused() == nil, true)
}

const boxesPage = `package views

type Boxes struct{}

func (boxes *Boxes) Build() {
	pick_list := inputs.NewTree("pick-list")
	pick_list.HideRoot = true
	pick_list.Selection = selection.Multi
	pick_list.SelectionStyle = selection.Checkbox
	boxes.AddChild(pick_list)
	pick_all := inputs.NewButton("pick-all", "All")
	boxes.AddChild(pick_all)
}

const BoxesBindings = ` + "`" + `{
  "Lists": [{"Target": "pick-list", "Handler": "tasks.pick", "Args": [{"Name": "ticked", "Widget": "pick-list", "Output": "checked"}, {"Name": "clear", "Widget": "pick-list", "Output": "unchecked"}, {"Name": "was", "List": "pick-list", "Column": "state"}]}],
  "Wires": [
    {"SenderID": "pick-list", "Signal": "SelectionChanged", "Command": "refresh"},
    {"SenderID": "pick-all", "Signal": "Clicked", "Command": "refresh", "Args": [{"Name": "all", "Value": true}]}]}` + "`" + `
`

// The boxes are as the server says; what the person ticks goes to it with what it said
// before, and nobody else's change does.
func TestBoxesToTick(t *testing.T) {
	r := open(t, boxesPage)
	list := core.FindByID(r.View, "pick-list").(*inputs.Tree)
	shown := func() (out []string) {
		for _, n := range list.VisibleNodes() {
			if list.IsSelected(n) {
				out = append(out, n.Label)
			}
		}
		return out
	}
	first := r.next("tasks.pick")
	r.want("what is ticked before there is a list", first.args["ticked"], nil)
	first.done(json.RawMessage(`{"state":"s1","rows":[{"key":"d","label":"Deck","checked":false,"kids":[{"key":"d1","label":"Rope","checked":true},{"key":"d2","label":"Paint","checked":false}]},{"key":"h","label":"Hold","open":true,"checked":true}]}`), nil)
	r.frame()
	r.want("ticked", shown(), []string{"Hold"})
	r.want("asked by the page itself", len(r.calls), 0)

	list.SetSelected(list.VisibleNodes()[0], true)
	c := r.next("tasks.pick")
	r.want("ticked by somebody, with those that are not on the screen", c.args["ticked"], []any{"d", "d1", "h"})
	r.want("the others", c.args["clear"], []any{"d2"})
	r.want("what the server said", c.args["was"], "s1")
	c.done(json.RawMessage(`{"state":"s2","rows":[{"key":"d","label":"Deck","open":true,"checked":true,"kids":[{"key":"d1","label":"Rope","checked":true,"open":true,"kids":[{"key":"d11","label":"Knot","checked":false}]},{"key":"d2","label":"Paint","checked":true}]},{"key":"h","label":"Hold","checked":true}]}`), nil)
	r.frame()
	r.frame()
	r.want("as the server took it", shown(), []string{"Deck", "Rope", "Paint", "Hold"})
	r.want("open below one that is open", len(list.VisibleNodes()), 5)
	r.want("then", len(r.calls), 0)

	list.SetSelected(list.VisibleNodes()[4], false)
	same := r.next("tasks.pick")
	same.done(json.RawMessage(`{"state":"s2","rows":[{"key":"d","label":"Deck","open":true,"checked":true,"kids":[{"key":"d1","label":"Rope","checked":true,"open":true,"kids":[{"key":"d11","label":"Knot","checked":false}]},{"key":"d2","label":"Paint","checked":true}]},{"key":"h","label":"Hold","checked":true}]}`), nil)
	r.frame()
	r.frame()
	r.want("a tick that the server does not take", shown(), []string{"Deck", "Rope", "Paint", "Hold"})

	core.FindByID(r.View, "pick-all").(*inputs.Button).TriggerClick()
	r.want("what a button adds", r.next("tasks.pick").args["all"], true)
	r.View.Refresh()
	r.want("once", r.next("tasks.pick").args["all"], nil)
}

const twoListsPage = `package views

type Two struct{}

func (two *Two) Build() {
	one_list := inputs.NewTree("one-list")
	two.AddChild(one_list)
	other_list := inputs.NewTree("other-list")
	two.AddChild(other_list)
	again := inputs.NewButton("again", "Again")
	two.AddChild(again)
	turn := inputs.NewButton("turn", "Turn")
	two.AddChild(turn)
}

const TwoBindings = ` + "`" + `{
  "Lists": [{"Target": "one-list", "Handler": "tasks.one"}, {"Target": "other-list", "Handler": "tasks.other", "Needs": ["way"]}],
  "Wires": [
    {"SenderID": "again", "Signal": "Clicked", "Command": "refresh", "Args": [{"Value": "one-list"}]},
    {"SenderID": "turn", "Signal": "Clicked", "Command": "refresh", "Args": [{"Value": "other-list"}, {"Name": "way", "Value": "up"}]}]}` + "`" + `
`

// The arguments of "refresh" without a name are the lists to ask, those with a name go to
// the handler, also as one that the list needs.
func TestRefreshOfSomeWithArguments(t *testing.T) {
	r := open(t, twoListsPage)
	r.next("tasks.one").done(json.RawMessage(`{"rows":[]}`), nil)
	r.want("the other has not what it needs", len(r.calls), 0)
	press := func(id string) { core.FindByID(r.View, id).(*inputs.Button).TriggerClick() }
	press("again")
	c := r.next("tasks.one")
	r.want("no id among the arguments", c.args["0"], nil)
	c.done(json.RawMessage(`{"rows":[]}`), nil)
	press("turn")
	c = r.next("tasks.other")
	r.want("the argument", c.args["way"], "up")
	r.want("the id is none", c.args["0"], nil)
	r.want("only that list", len(r.calls), 0)
	c.done(json.RawMessage(`{"rows":[]}`), nil)
	press("again")
	r.next("tasks.one")
	r.want("only the one", len(r.calls), 0)
}

// The server says which row is selected first.
func TestTheRowToBeginWith(t *testing.T) {
	r := open(t, tablePage)
	list := core.FindByID(r.View, "tasks-list").(*inputs.Tree)
	const rows = `{"rows":[{"key":"a","label":"Beds"},{"key":"b","label":"Paths","selected":true},{"key":"c","label":"Pond","checked":true}]}`
	r.next("tasks.list").done(json.RawMessage(rows), nil)
	r.frame()
	r.want("selected", list.SelectedRowKey(), "b")
	r.want("its columns", r.all.chosen("tasks-list")["label"], "Paths")
	list.Select(list.VisibleNodes()[2])
	r.View.Refresh()
	r.next("tasks.list").done(json.RawMessage(rows), nil)
	r.frame()
	r.want("what the person selected", list.SelectedRowKey(), "c")
}

// In a list with boxes the selected row has its columns shown and no tick, and the ticks do
// not change which it is. What the person ticks does.
func TestTheRowToBeginWithAmongBoxes(t *testing.T) {
	r := open(t, boxesPage)
	list := core.FindByID(r.View, "pick-list").(*inputs.Tree)
	const rows = `{"rows":[{"key":"a","label":"Beds","checked":true},{"key":"b","label":"Paths","checked":false,"selected":true},{"key":"c","label":"Pond"}]}`
	ticked := func() (out []string) {
		for _, n := range list.SelectedNodes() {
			out = append(out, n.Label)
		}
		return out
	}
	r.next("tasks.pick").done(json.RawMessage(rows), nil)
	r.frame()
	r.want("ticked", ticked(), []string{"Beds"})
	r.want("selected", r.all.chosen("pick-list")["label"], "Paths")
	r.want("asked by the page itself", len(r.calls), 0)
	list.SetSelected(list.VisibleNodes()[0], false)
	list.SetSelected(list.VisibleNodes()[2], true)
	r.next("tasks.pick")
	r.next("tasks.pick").done(json.RawMessage(rows), nil)
	r.frame()
	r.want("after the person chose", r.all.chosen("pick-list")["label"] != "Paths", true)
}
