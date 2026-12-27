package conformance

import "testing"

const iconButtonImports = `package widgets

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

`

// TestCheckIconButtonContent_flagsNakedIconButton pins the rule's contract:
// an Icon-variant button with empty text and no glyph anywhere is flagged;
// the same button dressed directly, dressed through a wire() helper, or
// carrying text is silent.
func TestCheckIconButtonContent_flagsNakedIconButton(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"naked.go": iconButtonImports +
			"func Build(host Host) {\n" +
			"	b := inputs.NewButton(\"b\", \"\")\n" +
			"	catalog.ApplyVariant(b, \"Button\", \"Icon\")\n" +
			"	host.AddChild(b)\n" +
			"}\n",
		"dressed.go": iconButtonImports +
			"func Build(host Host) {\n" +
			"	b := inputs.NewButton(\"b\", \"\")\n" +
			"	catalog.ApplyVariant(b, \"Button\", \"Icon\")\n" +
			"	b.SetStartIcon(\"back\")\n" +
			"	host.AddChild(b)\n" +
			"}\n",
		"iconname.go": iconButtonImports +
			"func Build(host Host) {\n" +
			"	b := inputs.NewButton(\"b\", \"\")\n" +
			"	catalog.ApplyVariant(b, \"Button\", \"Icon\")\n" +
			"	b.SetIconName(\"back\")\n" +
			"	host.AddChild(b)\n" +
			"}\n",
		"emptyname.go": iconButtonImports +
			"func Build(host Host) {\n" +
			"	b := inputs.NewButton(\"b\", \"\")\n" +
			"	catalog.ApplyVariant(b, \"Button\", \"Icon\")\n" +
			"	b.SetIconName(\"\")\n" +
			"	host.AddChild(b)\n" +
			"}\n",
		"text.go": iconButtonImports +
			"func Build(host Host) {\n" +
			"	b := inputs.NewButton(\"b\", \"Hi\")\n" +
			"	catalog.ApplyVariant(b, \"Button\", \"Icon\")\n" +
			"	host.AddChild(b)\n" +
			"}\n",
	})

	got := CheckIconButtonContent(cfg)
	if n := len(findingsIn(got, "naked.go")); n != 1 {
		t.Errorf("naked icon button: want 1 finding, got %d: %+v", n, findingsIn(got, "naked.go"))
	}
	if n := len(findingsIn(got, "emptyname.go")); n != 1 {
		t.Errorf("SetIconName of an empty name shows nothing: want 1 finding, got %d", n)
	}
	for _, name := range []string{"dressed.go", "iconname.go", "text.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
}

// TestCheckIconButtonContent_excusesWireDressedButton replays the dialog
// idiom that motivates the ID-suffix join: Build declares the button under
// a local var, wire() re-resolves it through FindByID and passes it to a
// dressing helper. Tracking the Build var alone would flag this dressed
// button; the suffix join must excuse it.
func TestCheckIconButtonContent_excusesWireDressedButton(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"dialog.go": iconButtonImports +
			"func (d *D) Build() {\n" +
			"	_back := inputs.NewButton(d.ID()+\".back\", \"\")\n" +
			"	catalog.ApplyVariant(_back, \"Button\", \"Icon\")\n" +
			"	host.AddChild(_back)\n" +
			"}\n" +
			"func (d *D) wire() {\n" +
			"	d.backBtn = core.FindByID(d, id+\".back\").(*inputs.Button)\n" +
			"	styleToolbarButton(d.backBtn, \"Back\", \"arrow\")\n" +
			"}\n",
		// Same shape but the helper call is missing: the button is naked
		// despite the FindByID resolution, so it still flags.
		"unresolved.go": iconButtonImports +
			"func (d *D) Build() {\n" +
			"	_back := inputs.NewButton(d.ID()+\".back\", \"\")\n" +
			"	catalog.ApplyVariant(_back, \"Button\", \"Icon\")\n" +
			"	host.AddChild(_back)\n" +
			"}\n" +
			"func (d *D) wire() {\n" +
			"	d.backBtn = core.FindByID(d, id+\".back\").(*inputs.Button)\n" +
			"	d.backBtn.SubscribeClicked(func() {})\n" +
			"}\n",
	})

	got := CheckIconButtonContent(cfg)
	if n := len(findingsIn(got, "dialog.go")); n != 0 {
		t.Errorf("wire-dressed button: want 0 findings, got %d: %+v", n, findingsIn(got, "dialog.go"))
	}
	if n := len(findingsIn(got, "unresolved.go")); n != 1 {
		t.Errorf("resolved-but-undressed button: want 1 finding, got %d: %+v", n, findingsIn(got, "unresolved.go"))
	}
}
