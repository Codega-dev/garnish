package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/inputs"
)

// segmentedDoc parses src and returns the single child node plus any drops.
func segmentedDoc(t *testing.T, src string) (map[string]interface{}, []sourcetrip.Drop) {
	t.Helper()
	reg := catalog.New()
	doc, drops, err := ParseSourceWithDrops("seg.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	n := doc.Root.Children[0]
	if n.Type != "ButtonGroup" {
		t.Fatalf("type = %q, want ButtonGroup", n.Type)
	}
	return n.Props, drops
}

func memberLabels(t *testing.T, props map[string]interface{}, want []string) {
	t.Helper()
	raw, _ := props["members"].([]interface{})
	if len(raw) != len(want) {
		t.Fatalf("members = %v, want %d entries", props["members"], len(want))
	}
	for i, w := range want {
		m, _ := raw[i].(map[string]interface{})
		if m["Label"] != w {
			t.Errorf("member %d label = %v, want %q", i, m["Label"], w)
		}
	}
}

// TestReadLegacyToggleButtonGroupAsSegmented pins the saved-design reader:
// NewToggleButtonGroup with Options / SelectedIndex / Size reads as one
// Segmented ButtonGroup node with the same options and selection, and
// writing it back emits the ButtonGroup form with no trace of the old one.
func TestReadLegacyToggleButtonGroupAsSegmented(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	t := inputs.NewToggleButtonGroup("t", nil)
	t.Options = []string{"Left", "Center", "Right"}
	t.SelectedIndex = 1
	t.Size = inputs.SelectableSizeSmall
	p.AddChild(t)
}
`
	props, drops := segmentedDoc(t, src)
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["VariantName"] != "Segmented" {
		t.Errorf("VariantName = %v, want Segmented", props["VariantName"])
	}
	memberLabels(t, props, []string{"Left", "Center", "Right"})
	if props["Active"] != 1 {
		t.Errorf("Active = %v, want 1", props["Active"])
	}
	if props["Size"] != "ButtonSizeSmall" {
		t.Errorf("Size = %v, want ButtonSizeSmall", props["Size"])
	}

	reg := catalog.New()
	doc, err := ParseSource("seg.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := gowrite.EmitFile(reg, doc, "pages", "P")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s := string(out)
	for _, want := range []string{
		`inputs.NewButtonGroup("t", 0)`,
		`catalog.ApplyVariant(t, "ButtonGroup", "Segmented")`,
		`t.AddButton("t_btn_0", "Left")`,
		`t.AddButton("t_btn_1", "Center")`,
		`t.AddButton("t_btn_2", "Right")`,
		`t.SetSize(theme.ButtonSizeSmall)`,
		`t.SetActive(1)`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("emitted source missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "ToggleButtonGroup") {
		t.Errorf("emitted source still names the old form:\n%s", s)
	}
}

// TestReadLegacyMultiToggleAsSegmentedMulti pins the Mode mapping: a legacy
// toggle with selection.Multi reads as SegmentedMulti.
func TestReadLegacyMultiToggleAsSegmentedMulti(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/selection"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	t := inputs.NewToggleButtonGroup("t", nil)
	t.Options = []string{"A", "B"}
	t.Mode = selection.Multi
	p.AddChild(t)
}
`
	props, drops := segmentedDoc(t, src)
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["VariantName"] != "SegmentedMulti" {
		t.Errorf("VariantName = %v, want SegmentedMulti", props["VariantName"])
	}
	memberLabels(t, props, []string{"A", "B"})
}

// TestReadLegacyRadioSegmentedAsSegmented pins the RadioButton half: a radio
// with ApplyVariant(_, "RadioButton", "Segmented") reads as a Segmented
// ButtonGroup with the radio's options and selection. A Ring radio still
// reads as RadioButton.
func TestReadLegacyRadioSegmentedAsSegmented(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	r := inputs.NewRadioButton("r", []string{"A", "B"})
	catalog.ApplyVariant(r, "RadioButton", "Segmented")
	r.SelectedIndex = 0
	p.AddChild(r)
}
`
	props, drops := segmentedDoc(t, src)
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["VariantName"] != "Segmented" {
		t.Errorf("VariantName = %v, want Segmented", props["VariantName"])
	}
	memberLabels(t, props, []string{"A", "B"})
	// Active 0 reads back as the first segment selected, however the
	// widget spells its rest state: construct and ask the live rail.
	w := sourcetrip.Construct("*inputs.ButtonGroup", "r", props)
	bg, ok := w.(*inputs.ButtonGroup)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.ButtonGroup", w)
	}
	if bg.Active() != 0 {
		t.Errorf("Active() = %d, want 0", bg.Active())
	}

	ring := `package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	r := inputs.NewRadioButton("r", []string{"A", "B"})
	catalog.ApplyVariant(r, "RadioButton", "Ring")
	p.AddChild(r)
}
`
	reg := catalog.New()
	ringDoc, err := ParseSource("ring.glimmer.go", []byte(ring), reg)
	if err != nil {
		t.Fatalf("ParseSource (ring): %v", err)
	}
	if len(ringDoc.Root.Children) != 1 {
		t.Fatalf("ring: expected 1 child, got %d", len(ringDoc.Root.Children))
	}
	if typ := ringDoc.Root.Children[0].Type; typ != "RadioButton" {
		t.Errorf("ring radio type = %q, want RadioButton", typ)
	}
}

// TestReadLegacyReportsUnmappedProps pins the no-silent-loss rule: a legacy
// toggle carrying a prop the mapping does not model reports that line as a
// drop instead of dropping it quietly.
func TestReadLegacyReportsUnmappedProps(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	t := inputs.NewToggleButtonGroup("t", nil)
	t.Options = []string{"A", "B"}
	t.Color = inputs.WidgetColorError
	p.AddChild(t)
}
`
	props, drops := segmentedDoc(t, src)
	memberLabels(t, props, []string{"A", "B"})
	found := false
	for _, d := range drops {
		if d.Stmt == "Color = …" && d.Reason == sourcetrip.DropUnknownField {
			found = true
		}
	}
	if !found {
		t.Errorf("drops = %+v, want the Color line as an unknown-field drop", drops)
	}
}

// TestLegacyRadioSegmentedOptionsAssignReplacesCtorOptions pins Go's
// last-write rule for the options of a retired segmented control: an Options
// assign replaces the constructor's options rather than appending to them.
// The first case is the org_settings digest shape (the same three options on
// the constructor and the assign), which must read as three members, not six;
// the second assigns different options, which must read as the assign's only.
func TestLegacyRadioSegmentedOptionsAssignReplacesCtorOptions(t *testing.T) {
	const shape = `package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	r := inputs.NewRadioButton("settings-digest-seg", []string{"Daily", "Weekly", "Never"})
	catalog.ApplyVariant(r, "RadioButton", "Segmented")
	r.Options = OPTIONS
	r.SelectedIndex = 1
	p.AddChild(r)
}
`
	for _, tc := range []struct {
		name, options string
		want          []string
	}{
		{"same options restated", `[]string{"Daily", "Weekly", "Never"}`, []string{"Daily", "Weekly", "Never"}},
		{"different options assigned", `[]string{"On", "Off"}`, []string{"On", "Off"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			props, drops := segmentedDoc(t, strings.Replace(shape, "OPTIONS", tc.options, 1))
			if len(drops) != 0 {
				t.Fatalf("drops = %+v, want none", drops)
			}
			memberLabels(t, props, tc.want)
			if props["Active"] != 1 {
				t.Errorf("Active = %v, want 1", props["Active"])
			}
		})
	}
}

// TestLegacyToggleInPackageSize pins the in-package spellings: inside
// glimmer's own package inputs the retired constants are bare identifiers
// (SelectableSizeSmall, SelectableOrientationVertical), and they map exactly
// like their qualified spellings, with no drop.
func TestLegacyToggleInPackageSize(t *testing.T) {
	src := `package inputs

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	dir := NewToggleButtonGroup("dir", nil)
	dir.Options = []string{"Vertical", "Horizontal"}
	dir.Size = SelectableSizeSmall
	dir.Orientation = SelectableOrientationVertical
	p.AddChild(dir)
}
`
	props, drops := segmentedDoc(t, src)
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	memberLabels(t, props, []string{"Vertical", "Horizontal"})
	if props["Size"] != "ButtonSizeSmall" {
		t.Errorf("Size = %v, want ButtonSizeSmall", props["Size"])
	}
	if props["Vertical"] != true {
		t.Errorf("Vertical = %v, want true", props["Vertical"])
	}

	reg := catalog.New()
	doc, err := ParseSource("seg.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := gowrite.EmitFile(reg, doc, "inputs", "P")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s := string(out)
	for _, want := range []string{"dir.SetSize(theme.ButtonSizeSmall)", "dir.Vertical = true"} {
		if !strings.Contains(s, want) {
			t.Errorf("emitted source missing %q:\n%s", want, s)
		}
	}
}
