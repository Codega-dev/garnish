package servedpage

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

const questionPage = `package views

type Ask struct{}

func (ask *Ask) Build() {
	ask_all := inputs.NewContainer("ask-all")
	ask_one := inputs.NewContainer("ask-one")
	ask_take := inputs.NewRadioButton("ask-take", []string{"Tea", "Water"})
	ask_one.AddChild(ask_take)
	ask_all.AddChild(ask_one)
	ask.AddChild(ask_all)
}

const AskBindings = ` + "`" + `{
  "Lists": [{"Target": "ask-all", "Card": "ask-one", "Handler": "tasks.ask", "Args": [{"Name": "so_far", "List": "ask-all", "Column": "so_far"}]}],
  "Records": [{"Target": "card", "List": "ask-all", "Selected": true, "Fields": [{"Target": "ask-take", "Column": "about", "Property": "Descriptions"}]}],
  "Wires": [{"SenderID": "ask-take", "Signal": "Changed", "Command": "refresh", "Args": [{"Name": "of", "FromKey": true}, {"Name": "take", "Widget": "ask-take"}]}]}` + "`" + `
`

// A question for every row: its texts are a list, which may have commas in it, and a
// choice goes to the list's handler with the row it is about and what was chosen before.
func TestAQuestionForEveryRow(t *testing.T) {
	r := open(t, questionPage)
	const rows = `{"so_far":%,"rows":[{"key":"a","record":{"about":["Hot, with milk","Cold"]}},{"key":"b","record":{"about":["Green"]}}]}`
	answer := func(so string) json.RawMessage {
		return json.RawMessage(slices.Concat([]byte(`{"so_far":`+so+`,`), []byte(rows[len(`{"so_far":%,`):])))
	}
	r.next("tasks.ask").done(answer(`[]`), nil)
	r.frame()
	var takes []*inputs.RadioButton
	for _, card := range core.FindByID(r.View, "ask-all").Children() {
		takes = append(takes, core.FindByID(card, "ask-take").(*inputs.RadioButton))
	}
	r.want("the questions", len(takes), 2)
	r.want("one", takes[0].Descriptions, []string{"Hot, with milk", "Cold"})
	r.want("the other", takes[1].Descriptions, []string{"Green"})
	takes[1].Layout(render.Rect{W: 400, H: 300})
	at := render.Point{X: 10}
	for at.Y < 300 && takes[1].OptionAtPoint(at) != 1 {
		at.Y++
	}
	takes[1].OnMouseDown(&core.MouseEvent{Pos: at, Button: core.MouseButtonLeft})
	c := r.next("tasks.ask")
	r.want("about", c.args["of"], "b")
	r.want("taken", c.args["take"], "Water")
	c.done(answer(`["b"]`), nil)
	r.frame()
	r.want("still there", takes[1].Value(), "Water")
	r.View.Refresh()
	c = r.next("tasks.ask")
	r.want("once", c.args["take"], nil)
	r.want("what the server keeps", c.args["so_far"], []any{"b"})
}
