package servedpage

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

const notesPage = `package views

type Notes struct{}

func (notes *Notes) Build() {
	how := inputs.NewTextInput("how")
	notes.AddChild(how)
	all := inputs.NewContainer("all")
	notes.AddChild(all)
	card := inputs.NewContainer("card")
	all.AddChild(card)
	note := inputs.NewTextInput("note")
	card.AddChild(note)
	save := inputs.NewButton("save", "Save")
	notes.AddChild(save)
}

const NotesBindings = ` + "`" + `{
  "Lists": [{"Target": "all", "Card": "card", "Handler": "tasks.notes", "Args": [{"Name": "about", "Param": "about"}]}],
  "Records": [
    {"List": "all", "Fields": [{"Target": "how", "Column": "how", "Property": "Text"}]},
    {"List": "all", "Selected": true, "Fields": [{"Target": "note", "Column": "note", "Property": "Text"}]}],
  "Wires": [
    {"SenderID": "note", "Signal": "Changed", "Wait": 500, "Command": "tasks.note", "Args": [{"Name": "key", "FromKey": true}, {"Name": "note", "Widget": "note"}],
     "Then": [{"Command": "refresh", "Args": [{"Value": "all"}]}]},
    {"SenderID": "save", "Signal": "Clicked", "Command": "tasks.file", "Then": [{"Command": "message", "Args": [{"Name": "text", "Answer": "text"}]}]}]}` + "`" + `
`

type notesRig struct {
	*rig
	after func(time.Duration)
	at    time.Duration
}

func openNotes(t *testing.T) *notesRig {
	r := &notesRig{after: tickAt(t), rig: open(t, notesPage)}
	r.says("Trim the wick", "Shortly")
	return r
}

// says answers the list.
func (r *notesRig) says(note, how string) {
	r.Helper()
	raw, _ := json.Marshal(map[string]any{"how": how, "rows": []any{map[string]any{"key": "a", "record": map[string]any{"note": note}}}})
	r.next("tasks.notes").done(raw, nil)
	r.frame()
}

func (r *notesRig) pass(d time.Duration) {
	r.at += d
	r.after(r.at)
	r.frame()
}

func (r *notesRig) field(id string) *inputs.TextInput {
	return core.FindByID(r.View, id).(*inputs.TextInput)
}

func (r *notesRig) press(id string) {
	core.FindByID(r.View, id).(*inputs.Button).TriggerClick()
	r.frame()
}

func TestWhatIsTypedStays(t *testing.T) {
	r := openNotes(t)
	r.want("shown", r.field("note").Text(), "Trim the wick")
	r.pass(time.Minute)
	r.want("what a list says is not typed", len(r.calls), 0)

	r.field("note").SetText("Trim the wick at dusk")
	r.Refresh()
	r.says("Trim it", "Shortly")
	r.want("while it waits", r.field("note").Text(), "Trim the wick at dusk")
	r.pass(time.Second)
	c := r.next("tasks.note")
	r.want("sent", c.args, map[string]any{"key": "a", "note": "Trim the wick at dusk"})
	r.Refresh()
	r.says("Trim it all", "Shortly")
	r.want("while it is sent", r.field("note").Text(), "Trim the wick at dusk")
	r.field("note").SetText("Trim the wick at dawn")
	c.done(json.RawMessage(`{}`), nil)
	r.says("Trim the wick at dusk", "Shortly")
	r.want("more was typed meanwhile", r.field("note").Text(), "Trim the wick at dawn")
	r.pass(time.Second)
	r.next("tasks.note").done(json.RawMessage(`{}`), nil)
	r.says("Trim the wick at dawn.", "Shortly")
	r.want("once the server has it", r.field("note").Text(), "Trim the wick at dawn.")
	r.pass(time.Second)
	r.want("what a list changes is not typed either", len(r.calls), 0)

	r.field("note").SetText("No")
	r.pass(time.Second)
	r.next("tasks.note").done(nil, errors.New("too short"))
	r.Refresh()
	r.says("Trim it", "Shortly")
	r.want("what the server refused", r.field("note").Text(), "No")
}

func TestATextFieldWithoutAWire(t *testing.T) {
	r := openNotes(t)
	r.field("how").SetText("In rhyme")
	r.Refresh()
	r.says("x", "Shortly")
	r.want("the list says the same", r.field("how").Text(), "In rhyme")
	r.Refresh()
	r.says("x", "At length")
	r.want("the list says something else", r.field("how").Text(), "At length")
}

func TestWhatIsTypedGoesFirst(t *testing.T) {
	r := openNotes(t)
	r.field("note").SetText("Fill the oil")
	r.press("save")
	r.want("calls", len(r.calls), 1)
	c := r.next("tasks.note")
	r.want("sent at once", c.args["note"], "Fill the oil")
	c.done(json.RawMessage(`{}`), nil)
	r.says("Fill the oil", "Shortly")
	r.next("tasks.file").done(json.RawMessage(`{"text":"Fill the oil"}`), nil)

	r.field("note").SetText("No")
	r.press("save")
	r.next("tasks.note").done(nil, errors.New("too short"))
	r.want("not after a refusal", len(r.calls), 0)
	r.press("save")
	r.next("tasks.file")
}

// A list that could not be asked says nothing of what a field holds, and one about something
// else says all of it.
func TestAListThatIsAway(t *testing.T) {
	r := openNotes(t)
	r.field("how").SetText("In rhyme")
	r.field("note").SetText("Trim the wick at dusk")
	r.Refresh()
	r.next("tasks.notes").done(nil, errors.New("the server is away"))
	r.frame()
	r.want("both fields", []string{r.field("how").Text(), r.field("note").Text()}, []string{"In rhyme", "Trim the wick at dusk"})

	r.o.Params["about"] = "the boat"
	r.Refresh()
	r.says("x", "Shortly")
	r.want("about something else, that says the same", r.field("how").Text(), "Shortly")
	r.field("how").SetText("In rhyme")
	r.o.Params["about"] = "the shed"
	r.Refresh()
	r.next("tasks.notes").done(nil, errors.New("the server is away"))
	r.want("about something else, that cannot be asked", r.field("how").Text(), "")
}

// The answer to something that the person did is shown also when it says the same again.
func TestAnAnswerIsNoList(t *testing.T) {
	r := open(t, `package views

type Hint struct{}

func (hint *Hint) Build() {
	text := inputs.NewTextInput("text")
	hint.AddChild(text)
	better := inputs.NewButton("better", "Better")
	hint.AddChild(better)
}

const HintBindings = `+"`"+`{"Records": [{"List": "said", "Fields": [{"Target": "text", "Column": "text", "Property": "Text"}]}],
  "Wires": [{"SenderID": "better", "Signal": "Clicked", "Command": "tasks.better", "Answer": "said", "Then": []}]}`+"`")
	for range 2 {
		core.FindByID(r.View, "better").(*inputs.Button).TriggerClick()
		r.next("tasks.better").done(json.RawMessage(`{"text":"Fill the oil"}`), nil)
		in := core.FindByID(r.View, "text").(*inputs.TextInput)
		r.want("the answer", in.Text(), "Fill the oil")
		in.SetText("Fill it")
	}
}

// What was typed just before a page is closed goes to the server, and so does what waited for
// that. Nothing is asked for the page any more.
func TestWhatIsTypedWhenThePageCloses(t *testing.T) {
	r := openNotes(t)
	r.field("note").SetText("Fill the oil")
	r.Close()
	c := r.next("tasks.note")
	r.want("sent", c.args, map[string]any{"key": "a", "note": "Fill the oil"})
	c.done(json.RawMessage(`{"message":"Kept."}`), nil)
	r.Close()
	r.want("nothing more", []int{len(r.calls), len(r.ran)}, []int{0, 0})

	r = openNotes(t)
	r.field("note").SetText("Fill the oil")
	r.press("save")
	c = r.next("tasks.note")
	r.field("note").SetText("Fill the oil at dusk")
	r.Close()
	r.want("one after another", len(r.calls), 0)
	c.done(json.RawMessage(`{}`), nil)
	c = r.next("tasks.note")
	r.want("the last", c.args["note"], "Fill the oil at dusk")
	r.want("the press after it", len(r.calls), 0)
	c.done(json.RawMessage(`{}`), nil)
	r.next("tasks.file").done(json.RawMessage(`{"text":"Kept."}`), nil)
	r.want("nothing is shown", []int{len(r.calls), len(r.ran)}, []int{0, 0})

	r = openNotes(t)
	r.field("note").SetText("No")
	r.press("save")
	r.Close()
	r.next("tasks.note").done(nil, errors.New("too short"))
	r.want("not after a refusal", len(r.calls), 0)
}

// answerNewest has the server carry out the calls of handler that it has, the newest first,
// until none is left, and gives each to keep.
func (r *rig) answerNewest(handler string, keep func(map[string]any)) {
	for i := len(r.calls) - 1; i >= 0; i = len(r.calls) - 1 {
		for i >= 0 && r.calls[i].handler != handler {
			i--
		}
		if i < 0 {
			return
		}
		c := r.calls[i]
		r.calls = slices.Delete(r.calls, i, i+1)
		keep(c.args)
		c.done(json.RawMessage(`{}`), nil)
	}
}

// Whatever the server takes its time for, it has in the end what was typed last.
func TestTheLastThingTypedIsKept(t *testing.T) {
	r := openNotes(t)
	for _, text := range []string{"Trim", "Trim the", "Trim the wick"} {
		r.field("note").SetText(text)
		r.pass(time.Second)
	}
	var kept []any
	r.answerNewest("tasks.note", func(args map[string]any) { kept = append(kept, args["note"]) })
	r.want("kept", kept, []any{"Trim", "Trim the wick"})
	r.pass(time.Second)
	r.calls = nil
	r.press("save")
	r.next("tasks.file")
}

// A press has the last thing typed before it, also when an older one is on its way, and one
// that the server refuses holds up nothing.
func TestAPressAfterTwoChanges(t *testing.T) {
	r := openNotes(t)
	r.field("note").SetText("No")
	r.pass(time.Second)
	c := r.next("tasks.note")
	r.field("note").SetText("Fill the oil")
	r.press("save")
	r.want("while the first is on its way", len(r.calls), 0)
	c.done(nil, errors.New("too short"))
	c = r.next("tasks.note")
	r.want("the second", c.args["note"], "Fill the oil")
	r.want("then the press", len(r.calls), 0)
	c.done(json.RawMessage(`{}`), nil)
	r.says("Fill the oil", "Shortly")
	r.next("tasks.file")
}

// notes answers the list with the rows keys, in that order.
func (r *notesRig) notes(keys string) {
	r.Helper()
	var rows []any
	for _, k := range keys {
		rows = append(rows, map[string]any{"key": string(k), "record": map[string]any{"note": "note " + string(k)}})
	}
	raw, _ := json.Marshal(map[string]any{"how": "", "rows": rows})
	r.Refresh()
	r.next("tasks.notes").done(raw, nil)
	r.frame()
}

func (r *notesRig) texts() (out []string) {
	for _, c := range core.FindByID(r.View, "all").Children() {
		out = append(out, core.FindByID(c, "note").(*inputs.TextInput).Text())
	}
	return out
}

func (r *notesRig) typeIn(i int, text string) {
	core.FindByID(core.FindByID(r.View, "all").Children()[i], "note").(*inputs.TextInput).SetText(text)
}

// The card that somebody types in stays, whichever of the rows moved.
func TestTheCardThatIsTypedInMoves(t *testing.T) {
	r := openNotes(t)
	r.notes("abcd")
	r.typeIn(0, "mine")
	r.notes("bcda")
	r.want("moved to the end", r.texts(), []string{"note b", "note c", "note d", "mine"})
	r.typeIn(0, "mine too")
	r.notes("acdb")
	r.want("two of them, one of which has to move", len(r.texts()), 4)
	r.pass(time.Second)
	sent := map[any]any{}
	for _, c := range r.calls {
		if c.handler == "tasks.note" {
			sent[c.args["key"]] = c.args["note"]
		}
	}
	r.want("the server gets both", sent, map[any]any{"a": "mine", "b": "mine too"})
}

// What is typed in a card whose row goes away is sent, and the person hears what became of it.
func TestTheCardThatIsTypedInGoes(t *testing.T) {
	r := openNotes(t)
	r.notes("ab")
	r.typeIn(0, "mine")
	r.notes("b")
	c := r.next("tasks.note")
	r.want("sent", c.args, map[string]any{"key": "a", "note": "mine"})
	c.done(nil, errors.New("This note is gone."))
	r.want("said", r.ran, []string{`message {"error":true,"text":"This note is gone."}`})
	r.frame()
	r.next("tasks.notes")
	r.press("save")
	r.next("tasks.file")
}

// So they do when it was on its way already. What was pressed after it does not run then.
func TestTheCardGoesWhileItIsSent(t *testing.T) {
	r := openNotes(t)
	r.notes("ab")
	r.typeIn(0, "mine")
	r.pass(time.Second)
	c := r.next("tasks.note")
	r.press("save")
	r.notes("b")
	c.done(nil, errors.New("This note is gone."))
	r.want("said", r.ran, []string{`message {"error":true,"text":"This note is gone."}`})
	r.want("the press", len(r.calls), 0)
}

const pickPage = `package views

type Pick struct{}

func (pick *Pick) Build() {
	list := inputs.NewTree("list")
	pick.AddChild(list)
	name := inputs.NewTextInput("name")
	pick.AddChild(name)
	about := inputs.NewTextInput("about")
	pick.AddChild(about)
}

const PickBindings = ` + "`" + `{"Lists": [{"Target": "list", "Handler": "tasks.list"}],
  "Records": [{"List": "list", "Selected": true, "Fields": [{"Target": "name", "Column": "name", "Property": "Text"}, {"Target": "about", "Column": "about", "Property": "Text"}]}],
  "Wires": [{"SenderID": "name", "Signal": "Changed", "Wait": 500, "Command": "tasks.rename",
    "Args": [{"Name": "key", "Widget": "list"}, {"Name": "name", "Widget": "name"}], "Then": []}]}` + "`" + `
`

// Another row that is selected shows what it holds, and what was typed is kept for the one it
// was typed for.
func TestWhatIsTypedForAnotherRow(t *testing.T) {
	after := tickAt(t)
	r := open(t, pickPage)
	r.next("tasks.list").done(json.RawMessage(`{"rows":[{"key":"a","label":"a","record":{"name":"x","about":""}},{"key":"b","label":"b","record":{"name":"x","about":""}}]}`), nil)
	r.frame()
	tree := core.FindByID(r.View, "list").(*inputs.Tree)
	name, about := core.FindByID(r.View, "name").(*inputs.TextInput), core.FindByID(r.View, "about").(*inputs.TextInput)
	tree.Select(tree.VisibleNodes()[0])
	name.SetText("Lamp")
	about.SetText("old")
	tree.Select(tree.VisibleNodes()[1])
	c := r.next("tasks.rename")
	r.want("sent for the first", c.args, map[string]any{"key": "a", "name": "Lamp"})
	r.want("the second", []string{name.Text(), about.Text()}, []string{"x", ""})
	name.SetText("Boat")
	c.done(json.RawMessage(`{}`), nil)
	after(time.Second)
	r.frame()
	c = r.next("tasks.rename")
	r.want("sent for the second", c.args, map[string]any{"key": "b", "name": "Boat"})

	name.SetText("Boats")
	tree.Select(tree.VisibleNodes()[0])
	name.SetText("Lamps")
	after(2 * time.Second)
	r.frame()
	var sent []any
	c.done(json.RawMessage(`{}`), nil)
	r.answerNewest("tasks.rename", func(args map[string]any) { sent = append(sent, args["key"], args["name"]) })
	r.want("both rows while another was on its way", sent, []any{"b", "Boats", "a", "Lamps"})
}

const lampPage = `package views

type Lamp struct{}

func (lamp *Lamp) Build() {
	colour := inputs.NewTextInput("colour")
	lamp.AddChild(colour)
	save := inputs.NewButton("save", "Save")
	lamp.AddChild(save)
}

const LampBindings = ` + "`" + `{"Wires": [
  {"SenderID": "colour", "Signal": "Changed", "Command": "tasks.colour", "Args": [{"Name": "colour", "Widget": "colour"}],
    "Then": [{"Command": "tasks.count"}]},
  {"SenderID": "save", "Signal": "Clicked", "Command": "tasks.file", "Then": []}]}` + "`" + `
`

// A field whose change goes out at once has them carried out in their order too. A press waits
// for none but those that wait themselves.
func TestAFieldThatIsSentAtOnce(t *testing.T) {
	r := open(t, lampPage)
	colour := core.FindByID(r.View, "colour").(*inputs.TextInput)
	press := core.FindByID(r.View, "save").(*inputs.Button).TriggerClick
	colour.SetText("red")
	c := r.next("tasks.colour")
	r.want("at once", c.args["colour"], "red")
	press()
	r.next("tasks.file")
	colour.SetText("blue")
	press()
	r.want("while the first is on its way", len(r.calls), 0)
	c.done(nil, errors.New("the server is busy"))
	c = r.next("tasks.colour")
	r.want("the second", c.args["colour"], "blue")
	r.next("tasks.file")
	c.done(json.RawMessage(`{}`), nil)
	r.next("tasks.count")
	colour.SetText("green")
	r.next("tasks.colour")
	r.want("nothing is left over", len(r.calls), 0)
}

// Of many changes at once the first and the last are sent, also of a field without a wait, and
// what is pressed next waits for no others.
func TestManyChangesAtOnce(t *testing.T) {
	r := open(t, lampPage)
	colour := core.FindByID(r.View, "colour").(*inputs.TextInput)
	for _, name := range []string{"red", "blue", "green", "white"} {
		colour.SetText(name)
	}
	core.FindByID(r.View, "save").(*inputs.Button).TriggerClick()
	colour.SetText("black")
	colour.SetText("grey")
	c := r.next("tasks.colour")
	r.want("the first", c.args["colour"], "red")
	r.want("while it is on its way", len(r.calls), 0)
	c.done(json.RawMessage(`{}`), nil)
	r.next("tasks.count").done(json.RawMessage(`{}`), nil)
	c = r.next("tasks.colour")
	r.want("the last before the press", c.args["colour"], "white")
	r.next("tasks.file")
	r.want("while that is on its way", len(r.calls), 0)
	c.done(nil, errors.New("the server is busy"))
	r.want("the last of all", r.next("tasks.colour").args["colour"], "grey")
	r.want("nothing is left over", len(r.calls), 0)
}

const bothPage = `package views

type Both struct{}

func (both *Both) Build() {
	name := inputs.NewTextInput("name")
	both.AddChild(name)
	place := inputs.NewTextInput("place")
	both.AddChild(place)
	other := inputs.NewTextInput("other")
	both.AddChild(other)
}

const BothBindings = ` + "`" + `{"Wires": [
  {"SenderID": "name", "Signal": "Changed", "Command": "tasks.both", "Args": [{"Name": "name", "Widget": "name"}, {"Name": "place", "Widget": "place"}], "Then": []},
  {"SenderID": "place", "Signal": "Changed", "Command": "tasks.both", "Args": [{"Name": "name", "Widget": "name"}, {"Name": "place", "Widget": "place"}], "Then": []},
  {"SenderID": "other", "Signal": "Changed", "Command": "tasks.both", "Args": [{"Name": "other", "Widget": "other"}], "Then": []}]}` + "`" + `
`

// Where each field sends what is in both, an older change of one does not undo a newer one of
// the other. A field that sends itself alone waits for neither.
func TestFieldsThatAreSentTogether(t *testing.T) {
	r := open(t, bothPage)
	set := func(id, text string) { core.FindByID(r.View, id).(*inputs.TextInput).SetText(text) }
	set("name", "Lamp")
	c := r.next("tasks.both")
	set("name", "Lamps")
	set("place", "shed")
	r.want("while the first is on its way", len(r.calls), 0)
	set("other", "x")
	r.want("another field", r.next("tasks.both").args, map[string]any{"other": "x"})
	c.done(json.RawMessage(`{}`), nil)
	c = r.next("tasks.both")
	r.want("the second", c.args, map[string]any{"name": "Lamps", "place": ""})
	r.want("while the second is on its way", len(r.calls), 0)
	c.done(json.RawMessage(`{}`), nil)
	r.want("the last", r.next("tasks.both").args, map[string]any{"name": "Lamps", "place": "shed"})
	r.want("nothing is left over", len(r.calls), 0)
}

const manyPage = `package views

type Many struct{}

func (many *Many) Build() {
	how := inputs.NewTextInput("how")
	many.AddChild(how)
	colour := inputs.NewTextInput("colour")
	many.AddChild(colour)
	all := inputs.NewContainer("all")
	many.AddChild(all)
	card := inputs.NewContainer("card")
	all.AddChild(card)
	note := inputs.NewTextInput("note")
	card.AddChild(note)
	done := inputs.NewCheckbox("done", "Done")
	card.AddChild(done)
	save := inputs.NewButton("save", "Save")
	many.AddChild(save)
}

const ManyBindings = ` + "`" + `{
  "Lists": [{"Target": "all", "Card": "card", "Handler": "tasks.notes"}],
  "Records": [{"List": "all", "Selected": true, "Fields": [{"Target": "note", "Column": "note", "Property": "Text"}]}],
  "Wires": [
    {"SenderID": "how", "Signal": "Changed", "Wait": 300, "Command": "tasks.how", "Args": [{"Name": "how", "Widget": "how"}, {"Name": "colour", "Widget": "colour"}], "Then": []},
    {"SenderID": "how", "Signal": "Changed", "Wait": 100, "Command": "message", "Args": [{"Name": "text", "Widget": "how"}]},
    {"SenderID": "how", "Signal": "Changed", "Command": "tasks.count", "Args": [{"Name": "how", "Widget": "how"}], "Then": []},
    {"SenderID": "colour", "Signal": "Changed", "Command": "tasks.how", "Args": [{"Name": "how", "Widget": "how"}, {"Name": "colour", "Widget": "colour"}]},
    {"SenderID": "note", "Signal": "Changed", "Wait": 500, "Command": "tasks.note", "Args": [{"Name": "key", "FromKey": true}, {"Name": "note", "Widget": "note"}]},
    {"SenderID": "done", "Signal": "Changed", "Command": "tasks.done", "Args": [{"Name": "key", "FromKey": true}, {"Name": "how", "Widget": "how"}]},
    {"SenderID": "save", "Signal": "Clicked", "Command": "tasks.file", "Then": []}]}` + "`" + `
`

// Whatever is typed, ticked, pressed, listed and answered, in whichever order: once the server
// has answered all, nothing waits any more, and what is pressed then goes out.
func TestNothingWaitsForGood(t *testing.T) {
	for seed := range uint64(300) {
		after := tickAt(t)
		r := open(t, manyPage)
		dice := rand.New(rand.NewPCG(seed, 1))
		at := time.Duration(0)
		var log []string
		note := func(format string, a ...any) { log = append(log, fmt.Sprintf(format, a...)) }
		answer := func(i int) {
			c := r.calls[i]
			r.calls = slices.Delete(r.calls, i, i+1)
			if c.handler == "tasks.notes" {
				var rows []any
				for _, k := range dice.Perm(3)[:dice.IntN(4)] {
					rows = append(rows, map[string]any{"key": strconv.Itoa(k), "record": map[string]any{"note": strconv.Itoa(dice.IntN(3))}})
				}
				raw, _ := json.Marshal(map[string]any{"rows": rows})
				note("%d rows", len(rows))
				c.done(raw, nil)
			} else if dice.IntN(3) == 0 {
				note("%s refused", c.handler)
				c.done(nil, errors.New("no"))
			} else {
				note("%s taken", c.handler)
				c.done(json.RawMessage(`{}`), nil)
			}
			r.frame()
		}
		pass := func(d time.Duration) {
			at += d
			after(at)
			r.frame()
		}
		in := func(id string) core.Widget {
			if cards := core.FindByID(r.View, "all").Children(); len(cards) > 0 {
				return core.FindByID(cards[dice.IntN(len(cards))], id)
			}
			return nil
		}
		for range 60 {
			switch text := strconv.Itoa(dice.IntN(100)); dice.IntN(9) {
			case 0:
				note("how %s", text)
				core.FindByID(r.View, "how").(*inputs.TextInput).SetText(text)
			case 1:
				note("colour %s", text)
				core.FindByID(r.View, "colour").(*inputs.TextInput).SetText(text)
			case 2:
				if w, ok := in("note").(*inputs.TextInput); ok {
					note("note %s", text)
					w.SetText(text)
				}
			case 3:
				if w, ok := in("done").(*inputs.Checkbox); ok {
					note("tick")
					w.SetChecked(!w.Checked())
				}
			case 4:
				note("press")
				core.FindByID(r.View, "save").(*inputs.Button).TriggerClick()
			case 5:
				note("refresh")
				r.Refresh()
			case 6:
				pass(time.Duration(dice.IntN(400)) * time.Millisecond)
			default:
				if len(r.calls) > 0 {
					answer(dice.IntN(len(r.calls)))
				}
			}
		}
		closed := seed%4 == 0
		if closed {
			r.Close()
		}
		for i := 0; i < 200 && (i < 5 || len(r.calls) > 0); i++ {
			if !closed {
				pass(time.Second)
			}
			if len(r.calls) > 0 {
				answer(0)
			}
		}
		if len(r.View.next) > 0 || len(r.turn) > 0 || r.isTyped() || r.isOut(func(command) bool { return true }) {
			t.Fatalf("seed %d: %d changes and %d others wait for good, after %v", seed, len(r.View.next), len(r.turn), log)
		}
		if !closed {
			core.FindByID(r.View, "save").(*inputs.Button).TriggerClick()
			r.next("tasks.file")
		}
	}
}
