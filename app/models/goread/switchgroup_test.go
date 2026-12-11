package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/sourcetrip"
)

// TestParseNewSwitchGroupDesugars pins the Switch preset's parse contract:
// NewSwitchGroup(id, labels...) normalizes to an editable ButtonGroup —
// members from the labels, the Switch variant from the preset (first option
// selected, no none state: no AllowNone prop) — and SetSwitchOn lands on
// the SwitchOn prop. The constructor is gone from the document; the rail it
// built is not.
func TestParseNewSwitchGroupDesugars(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	g := inputs.NewSwitchGroup("s", "Off", "On")
	g.SetSwitchOn(true)
	p.AddChild(g)
}
`)
	doc, err := ParseSource("p.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	n := doc.Root.Children[0]
	if n.Type != "ButtonGroup" {
		t.Errorf("type = %q, want ButtonGroup", n.Type)
	}
	members, _ := n.Props["members"].([]interface{})
	if len(members) != 2 {
		t.Fatalf("members = %v, want 2 entries", n.Props["members"])
	}
	for i, want := range []string{"Off", "On"} {
		m, _ := members[i].(map[string]interface{})
		if m["Label"] != want {
			t.Errorf("member %d label = %v, want %q", i, m["Label"], want)
		}
	}
	if n.Props["VariantName"] != "Switch" {
		t.Errorf("VariantName = %v, want Switch", n.Props["VariantName"])
	}
	if n.Props["AllowNone"] != nil {
		t.Errorf("AllowNone = %v, want absent (a switch always has a state)", n.Props["AllowNone"])
	}
	if n.Props["SwitchOn"] != true {
		t.Errorf("SwitchOn = %v, want true", n.Props["SwitchOn"])
	}
}

// TestParseNewSwitchGroupRoundTripsAsSwitchVariant pins the save side of the
// preset: a parsed NewSwitchGroup rail emits as the designed Switch form —
// the ApplyVariant ButtonGroup/Switch line plus one AddButton per label —
// and never AllowNone or SetActive: a switch starts on its first option
// until a wire drives it.
func TestParseNewSwitchGroupRoundTripsAsSwitchVariant(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	g := inputs.NewSwitchGroup("s", "Off", "On")
	p.AddChild(g)
}
`)
	doc, err := ParseSource("p.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	n := doc.Root.Children[0]
	lines, _, _ := sourcetrip.Emit("*inputs.ButtonGroup", "s", "s", n.Props)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, `"ButtonGroup", "Switch"`) {
		t.Errorf("emitted lines missing the Switch variant:\n%s", joined)
	}
	if got := strings.Count(joined, "AddButton("); got != 2 {
		t.Errorf("AddButton calls = %d, want 2:\n%s", got, joined)
	}
	if strings.Contains(joined, "AllowNone") {
		t.Errorf("AllowNone survived the round-trip:\n%s", joined)
	}
	if strings.Contains(joined, "SetActive") {
		t.Errorf("a switch rail grew a SetActive:\n%s", joined)
	}
}
