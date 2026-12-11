package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
)

// findChild returns the first descendant node with the given ID, or nil.
func findChild(n *models.NodeJSON, id string) *models.NodeJSON {
	if n.ID == id {
		return n
	}
	for i := range n.Children {
		if got := findChild(&n.Children[i], id); got != nil {
			return got
		}
	}
	return nil
}

// roundTrip parses src, emits it, and re-parses the emitted bytes — the
// designer's open → save → open cycle. Returns the re-parsed document.
func roundTrip(t *testing.T, src string) *models.Document {
	t.Helper()
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	doc2, err := goread.ParseSource("rt.glimmer.go", out, reg)
	if err != nil {
		t.Fatalf("re-ParseSource: %v\n--- emitted ---\n%s", err, out)
	}
	return doc2
}

// TestRoundTrip_AvatarLabelCtorArg guards the reader capturing NewAvatar's
// 2nd ctor arg (the initials) — previously dropped to the empty
// CtorExtraArgs default, blanking the avatar on save.
func TestRoundTrip_AvatarLabelCtorArg(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	av := inputs.NewAvatar("av", "MP")
	rt.AddChild(av)
}
`
	doc := roundTrip(t, src)
	av := findChild(&doc.Root, "av")
	if av == nil {
		t.Fatalf("avatar node missing after round-trip")
	}
	if got, _ := av.Props["Label"].(string); got != "MP" {
		t.Errorf("Avatar Label = %q after round-trip, want %q", got, "MP")
	}
}

// TestRoundTrip_ChipLabelCtorArg guards the reader/writer carrying NewChip's
// 2nd ctor arg (the chip label) like Button/Label — previously dropped to the
// CtorExtraArgs "" default, blanking a chip's text on save (e.g. the type
// badges in configure_data's binding step).
func TestRoundTrip_ChipLabelCtorArg(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	tag := inputs.NewChip("tag", "int")
	tag.ChipVariant = inputs.ChipOutlined
	tag.ChipSize = inputs.ChipSizeSmall
	rt.AddChild(tag)
}
`
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if !strings.Contains(string(out), `NewChip("tag", "int")`) {
		t.Errorf("emitted chip lost its label; want NewChip(\"tag\", \"int\"):\n%s", out)
	}
	// The label rides the constructor, not a `tag.Label = …` assignment (Chip
	// has no exported Label field — it maps to Button.Label.Text), so guard
	// against a spurious field write that wouldn't compile.
	if strings.Contains(string(out), "tag.Label") {
		t.Errorf("chip label must ride the constructor, not a field assignment:\n%s", out)
	}
	doc2 := roundTrip(t, src)
	if tag := findChild(&doc2.Root, "tag"); tag == nil {
		t.Fatal("chip node missing after round-trip")
	} else if got, _ := tag.Props["text"].(string); got != "int" {
		t.Errorf("chip text = %q after round-trip, want %q", got, "int")
	}
}

// TestRoundTrip_ButtonIconNameField guards an icon button surviving round-trip
// in its merged form: a plain Button styled as the ButtonIcon variant with its
// icon set through the IconName field (which replaced the old NewIconButton
// constructor + StartIcon method). The field form is what round-trips — the
// SetStartIcon method form was dropped on save.
func TestRoundTrip_ButtonIconNameField(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	ib := inputs.NewButton("ib", "")
	ib.IconName = "menu"
	ib.Variant = theme.ButtonIcon
	rt.AddChild(ib)
}
`
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, `ib.SetIconName("menu")`) {
		t.Errorf("emitted source dropped the icon (IconName field):\n%s", s)
	}
	// Convergence: the legacy `ib.Variant = theme.ButtonIcon` enum assignment
	// migrates to the unified catalog.ApplyVariant form (which a built app
	// actually applies — style + any field overrides).
	if !strings.Contains(s, `catalog.ApplyVariant(ib, "Button", "Icon")`) {
		t.Errorf("ButtonIcon variant did not migrate to catalog.ApplyVariant:\n%s", s)
	}
	if strings.Contains(s, `ib.Variant = theme.ButtonIcon`) {
		t.Errorf("legacy enum assignment should be superseded by ApplyVariant:\n%s", s)
	}
}

// TestRoundTrip_ApplyVariantConverged guards the unified variant form: a
// catalog.ApplyVariant(w, "Base", "Name") call parses back to VariantName and
// re-emits identically (goread special-cases the package-qualified call).
func TestRoundTrip_ApplyVariantConverged(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	b := inputs.NewButton("b", "Home")
	catalog.ApplyVariant(b, "Button", "Nav")
	rt.AddChild(b)
}
`
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if s := string(out); !strings.Contains(s, `catalog.ApplyVariant(b, "Button", "Nav")`) {
		t.Errorf("converged variant did not round-trip:\n%s", s)
	}
}

// TestRoundTrip_ButtonIconPlusField guards that an icon button's other fields
// round-trip alongside the icon. Here a bool field (Checkable) makes the round
// with the IconName + ButtonIcon variant.
func TestRoundTrip_ButtonIconPlusField(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	ib := inputs.NewButton("ib", "")
	ib.IconName = "menu"
	ib.Variant = theme.ButtonIcon
	ib.SetCheckable(true)
	rt.AddChild(ib)
}
`
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, `ib.SetIconName("menu")`) {
		t.Errorf("icon (IconName field) dropped:\n%s", s)
	}
	if !strings.Contains(s, "ib.SetCheckable(true)") {
		t.Errorf("Button field (Checkable) did not round-trip:\n%s", s)
	}
}

// TestRoundTrip_ButtonMenuCommandAction guards a menu item's action
// surviving the round-trip: MenuItem.OnClick is a func() the schema can't
// serialize directly, so it's modeled as a "command" element field whose
// id serializes as command.Cmd("id"). The emitted source must carry the
// command.Cmd call (and import glimmer/command), and a re-parse must
// recover the id string under the element's OnClick key.
func TestRoundTrip_ButtonMenuCommandAction(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/command"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/menus"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	b := inputs.NewButton("b", "Actions")
	b.Menu = []menus.MenuItem{{Label: "Rename", OnClick: command.Cmd("group.rename")}, {Label: "Delete", OnClick: command.Cmd("group.delete")}}
	rt.AddChild(b)
}
`
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, `command.Cmd("group.rename")`) || !strings.Contains(s, `command.Cmd("group.delete")`) {
		t.Errorf("emitted source dropped a menu-item command action:\n%s", s)
	}
	if !strings.Contains(s, `"github.com/ricochet2200/glimmer/command"`) {
		t.Errorf("emitted source missing the glimmer/command import:\n%s", s)
	}

	doc2, err := goread.ParseSource("rt.glimmer.go", out, reg)
	if err != nil {
		t.Fatalf("re-ParseSource: %v\n--- emitted ---\n%s", err, s)
	}
	b := findChild(&doc2.Root, "b")
	if b == nil {
		t.Fatalf("button node missing after round-trip")
	}
	items, _ := b.Props["Menu"].([]interface{})
	if len(items) != 2 {
		t.Fatalf("Menu = %#v after round-trip, want 2 items", b.Props["Menu"])
	}
	first, _ := items[0].(map[string]interface{})
	if got, _ := first["OnClick"].(string); got != "group.rename" {
		t.Errorf("first menu item OnClick = %q after round-trip, want %q", got, "group.rename")
	}
}

// TestRoundTrip_LabelIconTintIconNameForm guards IconTint surviving alongside
// an IconName-set icon. IconTint used to be consumed by a Label special case
// that stored it under a synthetic lowercase prop and re-emitted it only for
// the material-glyph Icon form; it now rides the generic schema-field path
// under its own name, like any other bool.
func TestRoundTrip_LabelIconTintIconNameForm(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	ic := inputs.NewLabel("ic", "")
	ic.IconName = "hub"
	ic.IconTint = true
	rt.AddChild(ic)
}
`
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if !strings.Contains(string(out), "ic.IconTint = true") {
		t.Errorf("emitted source dropped IconTint:\n%s", out)
	}
	doc2, err := goread.ParseSource("rt.glimmer.go", out, reg)
	if err != nil {
		t.Fatalf("re-ParseSource: %v", err)
	}
	ic := findChild(&doc2.Root, "ic")
	if ic == nil {
		t.Fatalf("label node missing after round-trip")
	}
	if got, _ := ic.Props["IconTint"].(bool); !got {
		t.Errorf("Label IconTint = %v after round-trip, want true", got)
	}
}
