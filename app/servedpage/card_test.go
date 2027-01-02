package servedpage

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/render"
)

const cardsPage = `package views

type Cards struct{}

func (cards *Cards) Build() {
	all := inputs.NewContainer("all")
	cards.AddChild(all)
	card := inputs.NewContainer("card")
	card.SetLayout(layout.NewHorizontalLayout(8))
	all.AddChild(card)
	name := inputs.NewLabel("name", "")
	card.AddChild(name)
	more := inputs.NewButton("more", "More")
	card.AddChild(more)
	about := inputs.NewContainer("about")
	about.SetVisible(false)
	card.AddChild(about)
	tasks_list := inputs.NewTree("tasks-list")
	tasks_list.HideRoot = true
	about.AddChild(tasks_list)
	place := inputs.NewContainer("place")
	about.AddChild(place)
}

const CardsBindings = ` + "`" + `{
  "Stack": ["card"],
  "Lists": [{"Target": "all", "Handler": "tasks.projects", "Card": "card", "On": ["tasks.changed"]},
    {"Target": "tasks-list", "Handler": "tasks.list", "Lazy": true, "Args": [{"Name": "project", "FromKey": true}]}],
  "Records": [{"List": "all", "Selected": true, "Fields": [{"Target": "name", "Column": "label"}, {"Target": "about", "Column": "open", "Property": "Visible", "Once": true}]}],
  "Slots": [{"Target": "place", "Name": "drawing", "Args": [{"Name": "of", "Column": "href"}]}],
  "Wires": [{"SenderID": "more", "Signal": "Clicked", "Command": "toggle", "Args": [{"Name": "a", "Value": "about"}]},
    {"SenderID": "tasks-list", "Signal": "Activated", "Command": "open", "Args": [{"Name": "task", "FromKey": true}]}]}` + "`" + `
`

type cardRig struct {
	*rig
	heard   map[string]func()
	stopped int
}

func openCards(t *testing.T) *cardRig {
	t.Helper()
	r := &cardRig{rig: &rig{T: t}, heard: map[string]func(){}}
	v, err := New("cards", cardsPage, Options{Owner: "tasks", Words: words,
		Call: func(handler string, args map[string]any, done func(json.RawMessage, error)) {
			r.calls = append(r.calls, call{handler, args, done})
		},
		Commands: Commands{"open": func(a Args) { r.ran = append(r.ran, a.Text("task")) }},
		Subscribe: func(channel string, heard func()) func() {
			r.heard[channel] = heard
			return func() { r.stopped++ }
		},
		Slots: map[string]func(Args) core.Widget{"drawing": func(a Args) core.Widget {
			r.drawn = append(r.drawn, a.Text("of"))
			return inputs.NewLabel("drawing", "")
		}}})
	if err != nil {
		t.Fatal(err)
	}
	r.View = v
	r.win = mainwindow.NewMainWindow(v)
	r.frame()
	return r
}

func (r *cardRig) cards() []core.Widget {
	return core.FindByID(r.View, "all").Base().Children()
}

func (r *cardRig) names() (out []string) {
	for _, c := range r.cards() {
		out = append(out, core.FindByID(c, "name").(*inputs.Label).Text)
	}
	return out
}

func (r *cardRig) click(card int) {
	core.FindByID(r.cards()[card], "more").(*inputs.Button).TriggerClick()
	r.frame()
}

func (r *cardRig) answer(handler, rows string) call {
	r.Helper()
	c := r.next(handler)
	c.done(json.RawMessage(`{"rows":[`+rows+`]}`), nil)
	r.frame()
	return c
}

const garden, shed, roof = `{"key":"g","label":"Garden","record":{"href":"/g","open":true}}`, `{"key":"s","label":"Shed","record":{"href":"/s"}}`,
	`{"key":"r","label":"Roof","record":{"href":"/r"}}`

func TestCards(t *testing.T) {
	r := openCards(t)
	r.want("gaps", r.Gaps(), []string(nil))
	r.want("the pattern itself is not shown", len(r.cards()), 0)
	r.answer("tasks.projects", garden+","+shed)
	r.want("cards", r.names(), []string{"Garden", "Shed"})

	// What is shown from the start is asked for, and what is not only once it is opened.
	r.want("its row", r.answer("tasks.list", `{"key":"dig","label":"Dig"}`).args["project"], "g")
	r.want("calls", len(r.calls), 0)
	r.want("drawn", r.drawn, []string{"/g"})
	r.click(1)
	r.want("the other's row", r.answer("tasks.list", `{"key":"sweep","label":"Sweep"}`).args["project"], "s")
	r.want("drawn", r.drawn, []string{"/g", "/s"})

	// A message brings the cards up to date: those that stay are the same ones, as the
	// person left them.
	second := r.cards()[1]
	r.click(0)
	r.heard["tasks.changed"]()
	r.answer("tasks.projects", `{"key":"g","label":"Garden 2","record":{"href":"/g","open":true}},`+roof+","+shed)
	r.want("cards", r.names(), []string{"Garden 2", "Roof", "Shed"})
	r.want("the same card", r.cards()[2] == second, true)
	r.want("closed by hand", core.FindByID(r.cards()[0], "about").Base().IsVisible(), false)
	r.want("only the open one asks again", r.answer("tasks.list", "").args["project"], "s")
	r.want("calls", len(r.calls), 0)
	r.click(0)
	r.want("asked once opened", r.answer("tasks.list", "").args["project"], "g")

	r.Refresh()
	r.answer("tasks.projects", shed)
	r.want("cards", r.names(), []string{"Shed"})
	late := r.next("tasks.list")
	r.Refresh()
	r.answer("tasks.projects", "")
	r.want("cards", len(r.cards()), 0)
	late.done(json.RawMessage(`{"rows":[{"key":"x","label":"Late"}]}`), nil)

	r.Close()
	r.want("stopped hearing", r.stopped, 1)
}

// In a page as narrow as a phone the parts of a card are below each other, also in one that
// is made then, and beside each other again in a wide one.
func TestCards_Stack(t *testing.T) {
	r := openCards(t)
	r.answer("tasks.projects", shed)
	below := func() (out []bool) {
		for _, c := range r.cards() {
			_, vertical := c.Base().LayoutEngine().(*layout.VerticalLayout)
			out = append(out, vertical)
		}
		return out
	}
	r.Layout(render.Rect{W: 1200, H: 800})
	r.want("wide", below(), []bool{false})
	r.Layout(render.Rect{W: 390, H: 800})
	r.want("narrow", below(), []bool{true})
	r.Refresh()
	next := r.next("tasks.projects")
	next.done(json.RawMessage(`{"rows":[`+shed+","+roof+`]}`), nil)
	r.want("with one more", below(), []bool{true, true})
	r.Layout(render.Rect{W: 1200, H: 800})
	r.want("wide again", below(), []bool{false, false})
}

func TestCards_AnotherOrder(t *testing.T) {
	r := openCards(t)
	r.answer("tasks.projects", shed+","+roof)
	r.Refresh()
	r.answer("tasks.projects", roof+","+shed)
	r.want("cards", r.names(), []string{"Roof", "Shed"})
}

// What the person did to a card stays when another moves past it, and when the list could
// not be read.
func TestCards_WhatIsWrittenStays(t *testing.T) {
	r := openCards(t)
	r.answer("tasks.projects", shed+","+roof+`,{"key":"p","label":"Pond"}`)
	kept := slices.Clone(r.cards()[:2])
	r.Refresh()
	r.answer("tasks.projects", `{"key":"p","label":"Pond"},`+shed+","+roof)
	r.want("cards", r.names(), []string{"Pond", "Shed", "Roof"})
	r.want("those that did not move", []bool{r.cards()[1] == kept[0], r.cards()[2] == kept[1]}, []bool{true, true})
	r.Refresh()
	r.next("tasks.projects").done(nil, errors.New("the server is away"))
	r.frame()
	r.want("cards after a failure", r.names(), []string{"Pond", "Shed", "Roof"})
	r.want("the same one", r.cards()[1] == kept[0], true)
	r.Refresh()
	r.answer("tasks.projects", shed)
	r.want("once it is back", r.names(), []string{"Shed"})
}

func TestInOrder(t *testing.T) {
	for _, c := range []struct{ was, now, stay string }{
		{"", "ab", ""}, {"ab", "", ""}, {"abc", "abc", "abc"}, {"abc", "cab", "ab"}, {"abcd", "bdca", "bc"}, {"abc", "xay", "a"}, {"abcde", "eabcd", "abcd"},
	} {
		got := inOrder(strings.Split(c.was, ""), strings.Split(c.now, ""), nil)
		if len(got) != len(c.stay) {
			t.Errorf("%s to %s: %v stay, want %s", c.was, c.now, got, c.stay)
		}
	}
	got := inOrder([]string{"a", "b", "c", "d"}, []string{"b", "c", "d", "a"}, func(k string) bool { return k == "a" })
	if len(got) != 1 || !got["a"] {
		t.Errorf("%v stay, want the one that is held", got)
	}
}
