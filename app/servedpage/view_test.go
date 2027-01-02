package servedpage

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	_ "github.com/ricochet2200/glimmer/datetime"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
)

var words = NewVocabulary("Label", "RadioButton", "Container", "Checkbox", "TextInput", "Button", "Tree", "DateTimePicker")

func tasksSource(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/tasks.glimmer.go")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

type call struct {
	handler string
	args    map[string]any
	done    func(json.RawMessage, error)
}

// rig is a page in a window whose calls the test answers.
type rig struct {
	*testing.T
	*View
	win       *mainwindow.MainWindow
	calls     []call
	questions []Question
	yes       func()   // to the last question
	drawn     []string // the arguments the slot "drawing" was filled for
	ran       []string // the host's commands, with their arguments as JSON
}

func open(t *testing.T, source string) *rig {
	t.Helper()
	return openWith(t, source, func(*Options) {})
}

func openWith(t *testing.T, source string, with func(*Options)) *rig {
	t.Helper()
	r := &rig{T: t}
	host := func(name string) func(Args) {
		return func(a Args) {
			raw, _ := json.Marshal(a)
			r.ran = append(r.ran, name+" "+string(raw))
		}
	}
	o := Options{Owner: "tasks", Words: words,
		Call: func(handler string, args map[string]any, done func(json.RawMessage, error)) {
			r.calls = append(r.calls, call{handler, args, done})
		},
		Commands: Commands{"open": host("open"), "message": host("message")},
		Confirm:  func(q Question, yes func()) { r.questions = append(r.questions, q); r.yes = yes },
		Slots: map[string]func(Args) core.Widget{"drawing": func(a Args) core.Widget {
			raw, _ := json.Marshal(a)
			r.drawn = append(r.drawn, string(raw))
			if len(a) == 0 {
				return nil
			}
			return inputs.NewLabel("drawing", string(raw))
		}},
		Params: map[string]any{"project": "garden"}}
	with(&o)
	v, err := New("tasks", source, o)
	if err != nil {
		t.Fatal(err)
	}
	r.View = v
	r.win = mainwindow.NewMainWindow(v)
	r.frame()
	return r
}

func (r *rig) frame() {
	r.win.MeasureAndLayout(600, 600)
	r.win.UpdateRoot()
	r.win.MeasureAndLayout(600, 600)
}

// next is the oldest call that is not answered.
func (r *rig) next(handler string) call {
	r.Helper()
	if len(r.calls) == 0 || r.calls[0].handler != handler {
		r.Fatalf("calls %v, want one of %s", r.calls, handler)
	}
	c := r.calls[0]
	r.calls = r.calls[1:]
	return c
}

func (r *rig) shown() (out []string) {
	for _, n := range r.tree().VisibleNodes() {
		out = append(out, strings.TrimSuffix(n.Label+"|"+n.Detail, "|"))
	}
	return out
}

func (r *rig) tree() *inputs.Tree { return core.FindByID(r.View, "tasks-list").(*inputs.Tree) }
func (r *rig) text(id string) string {
	return core.FindByID(r.View, id).(*inputs.Label).Text
}
func (r *rig) want(what string, got, want any) {
	r.Helper()
	if !reflect.DeepEqual(got, want) {
		r.Errorf("%s: %v, want %v", what, got, want)
	}
}

const answer = `{"note":"2 tasks","may_add":true,"total":2,"rows":[
  {"key":"a","label":"Dig","open":true,"record":{"href":"/dig"},"kids":[{"key":"a1","label":"Line 3","detail":"by hand","record":{"href":"/dig#3"}}]},
  {"key":"b","label":"Water","record":{"href":"/water"}}]}`

func TestAPageShowsAndAsks(t *testing.T) {
	r := open(t, tasksSource(t))
	r.want("gaps", r.Gaps(), []string(nil))
	r.want("title", r.Title(), "Tasks")
	c := r.next("tasks.list")
	r.want("arguments", c.args, map[string]any{"done": false, "find": "", "project": "garden", "form": "rows", "offset": 0, "limit": 64, "zone": zone()})
	r.want("while it is read", r.text("tasks-note"), "Reading…")
	c.done(json.RawMessage(answer), nil)
	r.want("rows", r.shown(), []string{"Dig", "Line 3|by hand", "Water"})
	r.want("note", r.text("tasks-note"), "2 tasks")
	r.want("button", core.FindByID(r.View, "tasks-new").Base().OwnVisible(), true)

	// The box asks again, and the old rows stand until the answer.
	core.FindByID(r.View, "tasks-done").(*inputs.Checkbox).SetChecked(true)
	r.all.run(r.bindings.Wires[0], nil)
	c = r.next("tasks.list")
	r.want("the box", c.args["done"], true)
	r.want("rows until the answer", len(r.shown()), 3)
	c.done(json.RawMessage(`{"note":"1 task","rows":[{"key":"c","label":"Rest"}]}`), nil)
	r.frame()
	r.want("new rows", r.shown(), []string{"Rest"})
	r.want("new note", r.text("tasks-note"), "1 task")
	r.want("button without its column", core.FindByID(r.View, "tasks-new").Base().OwnVisible(), false)
	r.want("no more calls", len(r.calls), 0)
}

func TestARowIsOpened(t *testing.T) {
	r := open(t, tasksSource(t))
	r.next("tasks.list").done(json.RawMessage(answer), nil)
	r.frame()
	r.frame()
	r.all.run(r.bindings.Wires[3], &inputs.RowActivated{Key: "a1", Node: r.tree().VisibleNodes()[1]})
	r.want("ran", r.ran, []string{`open {"href":"/dig#3","key":"a1"}`})
}

func TestAHandlerIsRunAndTheListsAreReadAgain(t *testing.T) {
	r := open(t, tasksSource(t))
	r.next("tasks.list").done(json.RawMessage(answer), nil)
	r.all.run(r.bindings.Wires[2], nil)
	c := r.next("tasks.add")
	r.want("arguments", c.args, map[string]any{"title": "Untitled"})
	c.done(json.RawMessage(`{"message":"Added."}`), nil)
	r.next("tasks.list")
	r.all.run(r.bindings.Wires[2], nil)
	r.next("tasks.add").done(nil, errors.New("not allowed"))
	r.want("ran", r.ran, []string{`message {"error":false,"text":"Added."}`, `message {"error":true,"text":"not allowed"}`})
	r.want("no more calls", len(r.calls), 0)
}

// Only the last asking counts, whichever answer comes first, and none after Close.
func TestLateAnswers(t *testing.T) {
	r := open(t, tasksSource(t))
	first := r.next("tasks.list")
	r.Refresh()
	second := r.next("tasks.list")
	second.done(json.RawMessage(`{"note":"new","rows":[{"key":"n","label":"New"}]}`), nil)
	first.done(json.RawMessage(answer), nil)
	r.frame()
	r.want("rows", r.shown(), []string{"New"})
	r.want("note", r.text("tasks-note"), "new")
	r.Refresh()
	third := r.next("tasks.list")
	r.Close()
	third.done(json.RawMessage(answer), nil)
	r.want("note after Close", r.text("tasks-note"), "new")
}

func TestWindows(t *testing.T) {
	r := open(t, tasksSource(t))
	list := []map[string]any{}
	for i := range 64 {
		list = append(list, map[string]any{"key": string(rune('A' + i)), "label": "x"})
	}
	raw, _ := json.Marshal(map[string]any{"rows": list, "total": 70})
	r.next("tasks.list").done(raw, nil)
	r.frame()
	r.tree().Source().Page("", 64, 64, func(p inputs.Page, err error) {
		r.want("second window", []any{len(p.Items), p.Total, err}, []any{1, 70, error(nil)})
	})
	c := r.calls[len(r.calls)-1]
	r.want("offset", c.args["offset"], 64)
	note := r.text("tasks-note")
	c.done(json.RawMessage(`{"note":"other","total":70,"rows":[{"key":"last","label":"y"}]}`), nil)
	r.want("the note is the first window's", r.text("tasks-note"), note)
}

func TestAFailedList(t *testing.T) {
	src := strings.Replace(tasksSource(t), `"Column": "note"`, `"Column": "error"`, 1)
	r := open(t, src)
	r.next("tasks.list").done(json.RawMessage(answer), nil)
	r.frame()
	r.Refresh()
	r.next("tasks.list").done(nil, errors.New("the server is away"))
	r.frame()
	r.want("note", r.text("tasks-note"), "the server is away")
	r.want("rows", len(r.shown()), 0)
	r.want("no more calls", len(r.calls), 0)
}

// What the application does not have costs the page that part only.
func TestGaps(t *testing.T) {
	src := tasksSource(t)
	for _, c := range []struct{ old, new, gap string }{
		{`inputs.NewLabel("tasks-note", "Reading…")`, `inputs.NewHologram("tasks-note")`, "tasks-note: this application has no inputs.NewHologram"},
		{"tasks_note.Wrap = true", "tasks_note.Glow = true", "tasks-note: no property Glow"},
		{"tasks_note.Wrap = true", `tasks_note.Wrap = "wide"`, "tasks-note: Wrap takes no wide"},
		{"inputs.OverflowAuto", "inputs.OverflowSideways", "tasks-list: the value of OverflowY"},
		{`"Button", "Text"`, `"Button", "Loud"`, `tasks-new: catalog.ApplyVariant: no variant "Loud" on "Button"`},
		{`"Signal": "Submitted"`, `"Signal": "Whispered"`, "tasks-find: no signal Whispered"},
		{`"Output": "value"`, `"Output": "mood"`, `tasks-find: no output "mood" for the argument find`},
		{"	// Wires", "	for {}", "a *ast.ForStmt in Build"},
	} {
		if !strings.Contains(src, c.old) {
			t.Fatalf("the page has no %q", c.old)
		}
		r := open(t, strings.Replace(src, c.old, c.new, 1))
		if !slices.Contains(r.Gaps(), c.gap) {
			t.Errorf("%s: gaps %q, want %q", c.new, r.Gaps(), c.gap)
		}
		r.next("tasks.list").done(json.RawMessage(answer), nil)
		r.frame()
		if len(r.shown()) == 0 {
			t.Errorf("%s: the rest of the page does not work", c.new)
		}
	}
}

// A widget is in one place, and in none that is in itself: the layout would never end.
func TestAWidgetInItself(t *testing.T) {
	for name, c := range map[string]struct{ body, gap string }{
		"in each other": {"a.AddChild(b)\nb.AddChild(a)\npage.AddChild(a)", "a: it is somewhere else already, and cannot be in b"},
		"in itself":     {"a.AddChild(a)\npage.AddChild(a)", "a: it is somewhere else already, and cannot be in a"},
		"the page":      {"a.AddChild(page)\npage.AddChild(a)", "tasks-root: it is somewhere else already, and cannot be in a"},
		"twice":         {"page.AddChild(a)\npage.AddChild(a)", "a: it is somewhere else already, and cannot be in tasks-root"},
		"below nothing": {"page.AddChild(a)\na.SetLayout(layout.NewAutoGridLayout(-1, 1, 1))", "a: the value in SetLayout"},
	} {
		t.Run(name, func(t *testing.T) {
			r := open(t, "package views\nfunc (page *P) Build() {\na := inputs.NewContainer(\"a\")\nb := inputs.NewContainer(\"b\")\n"+c.body+"\n}\n")
			r.want("gaps", r.Gaps(), []string{c.gap})
			r.want("a is on the page", core.FindByID(r.View, "a") != nil, true)
		})
	}
}

func TestRefusedPages(t *testing.T) {
	src := tasksSource(t)
	for _, c := range []struct{ old, new, says string }{
		{`"Handler": "tasks.list"`, `"Handler": "wages.list"`, "no handler of tasks"},
		{`"Handler": "tasks.list"`, `"Handler": "tasksother.list"`, "no handler of tasks"},
		{`{"Target": "tasks-list", "Handler"`, `{"Target": "tasks-lost", "Handler"`, "no widget of it"},
		{`"SenderID": "tasks-done"`, `"SenderID": "tasks-gone"`, "no widget of it"},
		{`"tasks-find")`, `"tasks-note")`, "two widgets"},
		{"Build()", "Built()", "no Build method"},
		{`"Title": "Tasks",`, `"Title": "Tasks"`, "TasksBindings"},
	} {
		if !strings.Contains(src, c.old) {
			t.Fatalf("the page has no %q", c.old)
		}
		_, err := New("tasks", strings.Replace(src, c.old, c.new, 1), Options{Owner: "tasks", Words: words, Call: func(string, map[string]any, func(json.RawMessage, error)) {
			t.Errorf("%s: a refused page asks", c.new)
		}})
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", c.new, err, c.says)
		}
	}
}

// A wire reaches the owner's handlers and the host's commands only.
func TestAWireToSomebodyElse(t *testing.T) {
	r := open(t, strings.Replace(tasksSource(t), `"Command": "tasks.add"`, `"Command": "wages.pay"`, 1))
	r.next("tasks.list")
	r.all.run(r.bindings.Wires[2], nil)
	r.want("calls", len(r.calls), 0)
	r.want("ran", r.ran, []string(nil))
}

func TestSetRow(t *testing.T) {
	r := open(t, strings.Replace(tasksSource(t), `"tasks-note", "List": "tasks-list",`, `"tasks-note",`, 1))
	r.SetRow(map[string]any{"note": []any{"a", 2.0}})
	r.want("note", r.text("tasks-note"), "a, 2")
	r.SetRow(nil)
	r.want("no row", r.text("tasks-note"), "")
}

func TestSource(t *testing.T) {
	ask := func(raw string, err error) Call {
		return func(handler string, _ map[string]any, done func(json.RawMessage, error)) {
			if handler != "omni.views.describe" {
				t.Errorf("asked %s", handler)
			}
			done(json.RawMessage(raw), err)
		}
	}
	for _, c := range []struct {
		raw       string
		err       error
		want      string
		wantError bool
	}{
		{`{"views":[{"kind":"a","source":"A"},{"kind":"b","source":"B"}]}`, nil, "B", false},
		{`{"views":[]}`, nil, "", false},
		{``, errors.New("403"), "", true},
		{`[]`, nil, "", true},
	} {
		Source(ask(c.raw, c.err), Core, "b", func(got string, err error) {
			if got != c.want || (err != nil) != c.wantError {
				t.Errorf("%s: %q, %v", c.raw, got, err)
			}
		})
	}
}

func TestVocabulary_UnknownWidget(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a widget that is not linked is taken")
		}
	}()
	NewVocabulary("Hologram")
}

// Every signal and constructor named here is one of the catalog.
func TestVocabulary_NamesOfTheCatalog(t *testing.T) {
	for name := range standardSignals {
		widget, signal, _ := strings.Cut(name, ".")
		w, ok := catalog.Get(widget)
		if !ok || !slices.ContainsFunc(w.Signals, func(s catalog.SignalEntry) bool { return s.Name == signal }) {
			t.Errorf("the catalog has no signal %s", name)
		}
		if !standardSignals[name](w.New("x"), func(*inputs.RowActivated) {}) || standardSignals[name](core.NewBaseWidget("x"), nil) {
			t.Errorf("%s is not for a %s alone", name, widget)
		}
	}
}

const choicePage = `package views

type Choice struct{}

func (choice *Choice) Build() {
	tasks_list := inputs.NewTree("tasks-list")
	tasks_list.HideRoot = true
	choice.AddChild(tasks_list)
	about := inputs.NewLabel("about", "")
	choice.AddChild(about)
	place := inputs.NewContainer("place")
	choice.AddChild(place)
	remove := inputs.NewButton("remove", "Remove…")
	choice.AddChild(remove)
}

const ChoiceBindings = ` + "`" + `{"Title": "Tasks of {project}", "Width": "lg",
  "Lists": [{"Target": "tasks-list", "Handler": "tasks.list", "SelectFirst": true}],
  "Records": [{"List": "tasks-list", "Selected": true, "Fields": [{"Target": "about", "Column": "label"}, {"Target": "remove", "Column": "href", "Property": "Visible"}]}],
  "Slots": [{"Target": "place", "Name": "drawing", "Args": [{"Name": "of", "Widget": "tasks-list", "Column": "href"}]}],
  "Wires": [{"SenderID": "remove", "Signal": "Clicked", "Command": "tasks.remove", "Args": [{"Name": "key", "Widget": "tasks-list"}, {"Name": "at", "Widget": "tasks-list", "Column": "href"}],
    "Confirm": {"Title": "Remove it?", "Body": {"Widget": "tasks-list", "Column": "label"}, "OK": "Remove"}}]}` + "`" + `
`

// A page about one row of a list: what it says, what the host draws of it, and a
// question before what is done to it.
func TestTheRowSelected(t *testing.T) {
	r := open(t, choicePage)
	r.want("gaps", r.Gaps(), []string(nil))
	r.want("title", r.Title()+" "+r.Width(), "Tasks of garden lg")
	r.want("no row yet", r.drawn, []string{"{}"})
	r.next("tasks.list").done(json.RawMessage(answer), nil)
	r.frame()
	r.want("the first row", r.text("about"), "Dig")
	r.want("drawn", r.drawn, []string{"{}", `{"of":"/dig"}`})
	r.tree().Select(r.tree().VisibleNodes()[1])
	r.want("another", r.text("about"), "Line 3")
	remove := core.FindByID(r.View, "remove").(*inputs.Button)
	remove.TriggerClick()
	r.want("question", r.questions, []Question{{"Remove it?", "Line 3", "Remove"}})
	r.want("calls before yes", len(r.calls), 0)
	r.yes()
	c := r.next("tasks.remove")
	r.want("arguments", c.args, map[string]any{"key": "a1", "at": "/dig#3"})
	c.done(json.RawMessage(`{}`), nil)
	r.next("tasks.list").done(json.RawMessage(`{"rows":[{"key":"z","label":"Rest"}]}`), nil)
	r.frame()
	r.want("after it is gone", r.text("about"), "Rest")
	r.want("nothing to draw of it", r.drawn[len(r.drawn)-1], "{}")
	r.want("a column it has not", remove.IsVisible(), false)
	r.Close()
	r.yes()
	r.want("calls once closed", len(r.calls), 0)
}

const formPage = `package views

type Form struct{}

func (form *Form) Build() {
	tasks_list := inputs.NewTree("tasks-list")
	form.AddChild(tasks_list)
	late := inputs.NewCheckbox("late", []string{"Later"})
	form.AddChild(late)
	at := datetime.NewDateTimePicker("at")
	form.AddChild(at)
	send := inputs.NewButton("send", "Send")
	form.AddChild(send)
}

const FormBindings = ` + "`" + `{
  "Lists": [{"Target": "tasks-list", "Handler": "tasks.list", "Args": [{"Name": "at", "Widget": "at", "Output": "Value"}]}],
  "Records": [{"List": "tasks-list", "Fields": [{"Target": "late", "Column": "late", "Property": "Checked", "Once": true},
    {"Target": "at", "Column": "at", "Property": "Value", "Once": true}, {"Target": "send", "Column": "send"}]}],
  "Wires": [
    {"SenderID": "send", "Signal": "Clicked", "Command": "open", "Args": [
      {"Name": "head", "List": "tasks-list", "Column": "head"}, {"Name": "late", "Widget": "late"}, {"Name": "at", "Widget": "at", "Output": "Value"}]}]}` + "`" + `
`

// A form that its handler fills in the first time, and that is the person's from then on.
func TestAForm(t *testing.T) {
	r := open(t, formPage)
	r.want("gaps", r.Gaps(), []string(nil))
	c := r.next("tasks.list")
	if at, said := c.args["at"]; said {
		t.Errorf("no time is sent as %v", at)
	}
	c.done(json.RawMessage(`{"rows":[],"head":"h1","late":true,"at":"2027-01-02T09:00:00Z","send":"Later"}`), nil)
	r.calls = nil
	r.frame()
	late := core.FindByID(r.View, "late").(*inputs.Checkbox)
	r.want("filled in", late.Checked(), true)
	late.SetChecked(false)
	r.Refresh()
	c = r.next("tasks.list")
	sent, err := time.Parse(time.RFC3339, c.args["at"].(string))
	if err != nil || !sent.Equal(time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("the time sent is %v", c.args["at"])
	}
	c.done(json.RawMessage(`{"rows":[],"head":"h2","late":true,"send":"Now"}`), nil)
	r.want("the person's", late.Checked(), false)
	send := core.FindByID(r.View, "send").(*inputs.Button)
	r.want("not once", send.Text, "Now")
	send.TriggerClick()
	if len(r.ran) != 1 || !strings.Contains(r.ran[0], `"head":"h2"`) || !strings.Contains(r.ran[0], `"late":false`) {
		t.Errorf("sent %v", r.ran)
	}
}
