package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

const splitSrc = `package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	g := inputs.NewSplitButton("s", %s)
	p.AddChild(g)
}
`

func TestNewSplitButtonReadsAsSplitGroup(t *testing.T) {
	src := strings.Replace(splitSrc, "%s", `"Save", "Save and close", "Save as draft"`, 1)
	doc, err := ParseSource("p.glimmer.go", []byte(src), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	n := doc.Root.Children[0]
	if n.Type != "ButtonGroup" {
		t.Fatalf("type = %q, want ButtonGroup", n.Type)
	}
	if n.Props["VariantName"] != "Split" {
		t.Errorf("VariantName = %v, want Split", n.Props["VariantName"])
	}
	members, _ := n.Props["members"].([]interface{})
	if len(members) != 3 {
		t.Fatalf("members = %v, want 3", n.Props["members"])
	}
	for i, want := range []string{"Save", "Save and close", "Save as draft"} {
		m, _ := members[i].(map[string]interface{})
		if m["Label"] != want {
			t.Errorf("member %d label = %v, want %q", i, m["Label"], want)
		}
	}
}

func TestNewSplitButtonNonLiteralRefused(t *testing.T) {
	src := strings.Replace(splitSrc, "%s", `"Save", label`, 1)
	_, err := ParseSource("p.glimmer.go", []byte(src), catalog.New())
	if err == nil || !strings.Contains(err.Error(), "string literals") {
		t.Fatalf("err = %v, want a string-literal refusal", err)
	}
}
