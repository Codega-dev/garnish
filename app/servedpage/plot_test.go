package servedpage

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// starsPage is a chart of stars with those that are selected beside it.
const starsPage = `package views

type Stars struct{}

func (stars *Stars) Build() {
	about := inputs.NewLabel("about", "")
	stars.AddChild(about)
	state := inputs.NewContainer("state")
	stars.AddChild(state)
	body := inputs.NewContainer("body")
	body.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	stars.AddChild(body)
	chart := charts.NewScatter3D("chart")
	chart.X = "x"
	chart.Y = "y"
	chart.Z = "z"
	chart.ColorBy = "kind"
	chart.LabelBy = "label"
	body.AddChild(chart)
	side := inputs.NewContainer("side")
	side.SetFixedSize(theme.Active().Tokens.Space(50), 0)
	body.AddChild(side)
	card := inputs.NewContainer("card")
	side.AddChild(card)
	name := inputs.NewLabel("name", "")
	card.AddChild(name)
	drop := inputs.NewButton("drop", "Drop")
	card.AddChild(drop)
	rest := inputs.NewLabel("rest", "Not all are listed")
	stars.AddChild(rest)
	find := inputs.NewButton("find", "Find")
	stars.AddChild(find)
	box := inputs.NewButton("box", "Select a box")
	stars.AddChild(box)
}

const StarsBindings = ` + "`" + `{
  "Stack": ["body"],
  "Lists": [
    {"Target": "state", "Handler": "sky.state", "Follow": true, "Args": [{"Name": "part", "Param": "part"}]},
    {"Target": "chart", "Handler": "sky.stars", "Follow": true, "Needs": ["made"], "Args": [{"Name": "made", "List": "state", "Column": "made"}]},
    {"Target": "side", "Card": "card", "Of": "chart", "First": 2}],
  "Records": [
    {"List": "chart", "Fields": [{"Target": "about", "Column": "selected"}]},
    {"List": "side", "Selected": true, "Fields": [{"Target": "name", "Column": "label"}]},
    {"List": "side", "Fields": [{"Target": "rest", "Column": "left", "Property": "Visible"}]}],
  "Wires": [
    {"SenderID": "drop", "Signal": "Clicked", "Command": "unselect", "Args": [{"Name": "list", "Value": "chart"}, {"Name": "key", "FromKey": true}]},
    {"SenderID": "box", "Signal": "Clicked", "Command": "set",
     "Args": [{"Name": "widget", "Value": "chart"}, {"Name": "property", "Value": "Drag"}, {"Name": "value", "Value": "select"}]},
    {"SenderID": "find", "Signal": "Clicked", "Command": "sky.find", "Then": [{"Command": "mark", "Args": [{"Name": "list", "Value": "chart"},
      {"Name": "x", "Answer": "x"}, {"Name": "y", "Answer": "y"}, {"Name": "z", "Answer": "z"}, {"Name": "radius", "Answer": "radius"}]}]}]}` + "`" + `
`

func TestPlot(t *testing.T) {
	params := map[string]any{"part": "north"}
	made, asked := "monday", map[string]int{}
	say := func(done func(json.RawMessage, error), a any) {
		raw, err := json.Marshal(a)
		done(raw, err)
	}
	v, err := New("stars", starsPage, Options{Owner: "sky", Words: NewVocabulary("Label", "Container", "Button", "Scatter3D"), Params: params,
		Call: func(handler string, args map[string]any, done func(json.RawMessage, error)) {
			asked[handler]++
			switch handler {
			case "sky.state":
				say(done, map[string]any{"made": made})
			case "sky.find":
				say(done, map[string]any{"x": 0, "y": 0, "z": 0, "radius": 1.5})
			case "sky.stars": // five of them, in windows of two, and made anew after the first
				version := "new"
				if asked[handler] == 1 {
					version = "old"
				}
				from := args["offset"].(int)
				var rows []Row
				for i := from; i < min(from+2, 5); i++ {
					rows = append(rows, Row{Key: fmt.Sprint(version, i), Label: fmt.Sprint("Star ", i), Record: map[string]any{"x": i, "y": 0, "z": 0, "kind": "giant"}})
				}
				total := 5
				say(done, map[string]any{"rows": rows, "total": total, "version": version})
			}
		}})
	if err != nil {
		t.Fatal(err)
	}
	if gaps := v.Gaps(); len(gaps) != 0 {
		t.Fatalf("gaps %q", gaps)
	}
	find := func(id string) core.Widget { return core.FindByID(v, id) }
	label := func(id string) string { return find(id).(*inputs.Label).Text }
	chart, side := find("chart").(*charts.Scatter3D), find("side")
	v.Update()
	if chart.Len() != 5 || asked["sky.stars"] != 5 { // old, new at two, and three of new
		t.Fatalf("%d points after %d askings", chart.Len(), asked["sky.stars"])
	}
	if p, _ := chart.Point(3); p.Label != "Star 3" || p.X != 3 || p.Group != "giant" {
		t.Errorf("a point is %+v", p)
	}
	if label("about") != "0" || len(side.Children()) != 0 {
		t.Errorf("%s selected and %d listed at first", label("about"), len(side.Children()))
	}

	chart.Select([]int{1, 2, 4})
	if label("about") != "3" || len(side.Children()) != 2 || !find("rest").Base().OwnVisible() {
		t.Fatalf("%s selected and %d listed", label("about"), len(side.Children()))
	}
	card := side.Children()[0]
	if got := core.FindByID(card, "name").(*inputs.Label).Text; got != "Star 1" {
		t.Errorf("the first card is of %s", got)
	}
	core.FindByID(card, "drop").(*inputs.Button).TriggerClick()
	if got := chart.Selected(); len(got) != 2 || got[0] != 2 || find("rest").Base().OwnVisible() {
		t.Errorf("after one is dropped %v are selected", got)
	}

	find("find").(*inputs.Button).TriggerClick()
	if got := chart.Selected(); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Errorf("round the mark %v are selected", got)
	}
	find("box").(*inputs.Button).TriggerClick()
	if chart.Drag != charts.ScatterSelect {
		t.Errorf("a drag does %s", chart.Drag)
	}

	before := asked["sky.stars"]
	params["part"] = "south"
	v.Update() // asks how the south is, which is made as the north was
	v.Update()
	if asked["sky.state"] != 2 || asked["sky.stars"] != before {
		t.Errorf("the state was asked for %d times, the stars %d", asked["sky.state"], asked["sky.stars"]-before)
	}
	made, params["part"] = "", "west"
	v.Update()
	v.Update()
	if chart.Len() != 0 || label("about") != "0" {
		t.Errorf("%d points of what is not made, %s selected", chart.Len(), label("about"))
	}

	wide := render.Rect{W: 1200, H: 800}
	v.Layout(wide)
	apart := func() bool { return side.Base().Bounds().X > chart.Bounds().X }
	if !apart() {
		t.Error("in a wide page the parts are not side by side")
	}
	v.Layout(render.Rect{W: 380, H: 800})
	if apart() || side.Base().Bounds().Y <= chart.Bounds().Y || side.Base().Bounds().W < 300 {
		t.Errorf("in a narrow page the chart is at %v and what is beside it at %v", chart.Bounds(), side.Base().Bounds())
	}
	v.Layout(wide)
	if !apart() {
		t.Error("in a page that is wide again the parts are not side by side")
	}
}
