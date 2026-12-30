package servedpage

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// loadPage has one button with wire as what it does.
func loadPage(wire string) string {
	return `package views

type Load struct{}

func (load *Load) Build() {
	file := inputs.NewButton("file", "Open")
	load.AddChild(file)
	find := inputs.NewTextInput("find")
	load.AddChild(find)
}

const LoadBindings = ` + "`" + `{"Wires": [` + wire + `]}` + "`"
}

// picker is a host's dialog, which the test answers.
type picker struct {
	endings [][]string
	done    func(string, []byte, error)
}

func openLoad(t *testing.T, wire string) (*rig, *picker) {
	p := &picker{}
	r := openWith(t, loadPage(wire), func(o *Options) {
		o.PickFile = func(endings []string, done func(string, []byte, error)) {
			p.endings, p.done = append(p.endings, endings), done
		}
	})
	return r, p
}

func (r *rig) click(id string) { core.FindByID(r.View, id).(*inputs.Button).TriggerClick() }

const loadWire = `{"SenderID": "file", "Signal": "Clicked", "Command": "tasks.load", "Then": [],
  "Args": [{"Name": "to", "Value": "the shed"}, {"Name": "file", "File": ".csv .txt"}]}`

func TestAFileForAHandler(t *testing.T) {
	r, p := openLoad(t, loadWire)
	r.want("gaps", r.Gaps(), []string(nil))
	r.click("file")
	r.want("endings", p.endings, [][]string{{".csv", ".txt"}})
	r.want("before it is chosen", len(r.calls), 0)
	p.done("old.csv", nil, errors.New("it is larger than 5 MB"))
	r.want("a file that cannot be had", []any{len(r.calls), r.ran}, []any{0, []string{`message {"error":true,"text":"old.csv could not be read: it is larger than 5 MB"}`}})
	r.click("file")
	p.done("new.csv", []byte("a,b"), nil)
	c := r.next("tasks.load")
	r.want("the file", c.args, map[string]any{"to": "the shed", "file": map[string]any{"name": "new.csv", "data": "YSxi"}})
	c.done(json.RawMessage(`{}`), nil)
	r.click("file")
	r.want("the person is asked each time", []int{len(p.endings), len(r.calls)}, []int{3, 0})
	r.Close()
	p.done("late.csv", []byte("a"), nil)
	r.want("chosen after the page is closed", len(r.calls), 0)
}

// A page gets no file but for a handler of its owner, after a press.
func TestAFileThatNobodyGets(t *testing.T) {
	for _, c := range []struct{ wire, gap string }{
		{`{"SenderID": "file", "Signal": "Clicked", "Command": "wages.load", "Args": [{"Name": "file", "File": ".csv"}]}`, "not for wages.load"},
		{`{"SenderID": "file", "Signal": "Clicked", "Command": "open", "Args": [{"Name": "href", "File": ".csv"}]}`, "not for open"},
		{`{"SenderID": "file", "Signal": "Clicked", "Command": "tasks.load", "Args": [{"Name": "a", "File": ".csv"}, {"Name": "b", "File": ".csv"}]}`, "a second file"},
		{`{"SenderID": "find", "Signal": "Changed", "Command": "tasks.load", "Args": [{"Name": "file", "File": ".csv"}]}`, "after a press"},
		{`{"SenderID": "file", "Signal": "Clicked", "Command": "tasks.go", "Then": [{"Command": "tasks.load", "Args": [{"Name": "file", "File": ".csv"}]}]}`, "before a command"},
	} {
		r, p := openLoad(t, c.wire)
		if gaps := strings.Join(r.Gaps(), "\n"); !strings.Contains(gaps, c.gap) {
			t.Errorf("%s: gaps %q, want %q", c.wire, gaps, c.gap)
		}
		r.click("file")
		core.FindByID(r.View, "find").(*inputs.TextInput).SetText("a")
		for _, call := range r.calls {
			if call.args["file"] != nil {
				t.Errorf("%s: %s got a file", c.wire, call.handler)
			}
			call.done(json.RawMessage(`{}`), nil)
		}
		r.want(c.wire+": asked for a file", len(p.endings), 0)
		r.want(c.wire+": the host's", len(r.ran), 0)
	}

	r := open(t, loadPage(loadWire))
	if gaps := strings.Join(r.Gaps(), "\n"); !strings.Contains(gaps, "cannot ask for a file") {
		t.Errorf("gaps: %s", gaps)
	}
	r.click("file")
	r.want("an application without a dialog", len(r.calls), 0)
}

// savePage has a list that selects its first row, a field and a button, and wire on one of them.
func savePage(wire string) string {
	return `package views

type Keep struct{}

func (keep *Keep) Build() {
	list := inputs.NewTree("list")
	keep.AddChild(list)
	find := inputs.NewTextInput("find")
	keep.AddChild(find)
	file := inputs.NewButton("file", "Save")
	keep.AddChild(file)
}

const KeepBindings = ` + "`" + `{"Lists": [{"Target": "list", "Handler": "tasks.list", "On": ["tasks"], "SelectFirst": true}], "Wires": [` + wire + `]}` + "`"
}

const saveArgs = `"Args": [{"Name": "name", "Value": "list.csv"}, {"Name": "text", "Value": "a"}]`

// A page that fills itself gives no file: not when it opens, nor when it is asked again, by the
// clock or for a message of the server's, nor for what is typed.
func TestNoFileWithoutAPress(t *testing.T) {
	for _, wire := range []string{
		`{"SenderID": "list", "Signal": "SelectionChanged", "Command": "save", ` + saveArgs + `}`,
		`{"SenderID": "list", "Signal": "SelectionChanged", "Command": "tasks.file", "Then": [{"Command": "save", ` + saveArgs + `}]}`,
		`{"SenderID": "find", "Signal": "Changed", "Command": "save", ` + saveArgs + `}`,
		`{"SenderID": "find", "Signal": "Changed", "Wait": 300, "Command": "tasks.file", "Then": [{"Command": "save", ` + saveArgs + `}]}`,
	} {
		after, saved, chosen := tickAt(t), 0, 0
		var heard func()
		r := openWith(t, savePage(wire), func(o *Options) {
			o.Commands["save"] = func(Args) { saved++ }
			o.Subscribe = func(_ string, run func()) func() { heard = run; return func() {} }
		})
		if gaps := strings.Join(r.Gaps(), "\n"); !strings.Contains(gaps, "after a press") {
			t.Errorf("%s: gaps %q", wire, gaps)
		}
		core.FindByID(r.View, "list").(*inputs.Tree).SubscribeSelectionChanged(func(*inputs.TreeNode) { chosen++ })
		// answer has the list be full and empty in turn, so that it selects its first row anew.
		full := false
		answer := func() {
			for len(r.calls) > 0 {
				c := r.calls[0]
				r.calls = r.calls[1:]
				if c.handler != "tasks.list" {
					c.done(json.RawMessage(`{}`), nil)
					continue
				}
				rows := `[]`
				if full = !full; full {
					rows = `[{"key":"a","label":"a"}]`
				}
				c.done(json.RawMessage(`{"again":1,"rows":`+rows+`}`), nil)
			}
			r.frame()
		}
		answer()
		for i := range 4 {
			after(time.Duration(i+1) * 2 * time.Second)
			r.frame()
			answer()
			heard()
			answer()
			r.Refresh()
			answer()
			core.FindByID(r.View, "find").(*inputs.TextInput).SetText(strings.Repeat("a", i+1))
			r.frame()
			answer()
		}
		if chosen < 4 {
			t.Errorf("the list selected a row %d times", chosen)
		}
		r.want(wire+": saved", saved, 0)
	}
}

func TestAFileAfterAPress(t *testing.T) {
	for _, wire := range []string{
		`{"SenderID": "file", "Signal": "Clicked", "Command": "save", ` + saveArgs + `}`,
		`{"SenderID": "file", "Signal": "Clicked", "Command": "tasks.file", "Then": [{"Command": "save", ` + saveArgs + `}]}`,
		`{"SenderID": "file", "Signal": "Clicked", "Command": "save", "Confirm": {"Title": "Save it?"}, ` + saveArgs + `}`,
	} {
		var saved []Args
		r := openWith(t, savePage(wire), func(o *Options) {
			o.Commands["save"] = func(a Args) { saved = append(saved, a) }
			o.Subscribe = func(string, func()) func() { return func() {} }
		})
		r.want(wire+": gaps", r.Gaps(), []string(nil))
		r.next("tasks.list").done(json.RawMessage(`{"rows":[]}`), nil)
		r.click("file")
		if r.yes != nil {
			r.yes()
		}
		for _, c := range r.calls {
			c.done(json.RawMessage(`{}`), nil)
		}
		r.want(wire, saved, []Args{{"name": "list.csv", "text": "a"}})
	}
}
