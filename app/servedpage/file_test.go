package servedpage

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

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
