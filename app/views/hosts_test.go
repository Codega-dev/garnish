package views

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"

	_ "github.com/ricochet2200/glimmer/inputs"
	_ "github.com/ricochet2200/glimmer/layout"
)

// The bugs/requirements views declare renderer staging slots in Build().
// Without registry entries goread fails with "no catalog entry
// registered" — the reason those two kinds stayed JSON. With them the
// hosts parse to their staging types and a Wrap assignment survives as a
// prop, so the migrated sources are lossless.
const stagedHostsView = `package views

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (b *Bugs) Build() {
	b.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	root := inputs.NewContainer("root")
	title := inputs.NewLabel("title", "")
	root.AddChild(title)
	description := inputs.NewLabel("description", "")
	description.Wrap = true
	root.AddChild(description)
	evidence := NewEvidence("evidence")
	root.AddChild(evidence)
	pair := NewBeforeAfter("pair")
	root.AddChild(pair)
	preview := NewLiveWidget("preview")
	root.AddChild(preview)
	b.AddChild(root)
}
`

func stagedHostsReg() *catalog.Registry {
	reg := catalog.New()
	RegisterStagedHosts(reg)
	return reg
}

func typesByID(n models.NodeJSON, out map[string]string) {
	out[n.ID] = n.Type
	for i := range n.Children {
		typesByID(n.Children[i], out)
	}
}

func propsByID(n models.NodeJSON, out map[string]map[string]any) {
	if len(n.Props) > 0 {
		out[n.ID] = n.Props
	}
	for i := range n.Children {
		propsByID(n.Children[i], out)
	}
}

func TestStagedHosts_ParseToStagingTypes(t *testing.T) {
	doc, reasons := DocFromGoSource("bugs.glimmer.go", []byte(stagedHostsView), stagedHostsReg())
	if len(reasons) != 0 {
		t.Fatalf("reasons = %v", reasons)
	}
	types := map[string]string{}
	typesByID(doc.Root, types)
	for id, want := range map[string]string{
		"evidence": EvidenceType,
		"pair":     BeforeAfterType,
		"preview":  LiveWidgetType,
	} {
		if got := types[id]; got != want {
			t.Errorf("node %q type = %q, want %q (all nodes: %v)", id, got, want, types)
		}
	}
	props := map[string]map[string]any{}
	propsByID(doc.Root, props)
	if got, ok := props["description"]["Wrap"]; !ok || got != true {
		t.Errorf("description props = %v, want Wrap=true preserved", props["description"])
	}
	if reasons := ValidateDoc(doc); len(reasons) != 0 {
		t.Errorf("migrated doc rejected: %v", reasons)
	}
}

// A view file may place the default ticket detail view where it declares
// NewTicketDetails("details"): the staged-host registry parses it to
// TicketDetailsType, so the tickets host can fill that slot.
func TestStagedHosts_TicketDetailsParses(t *testing.T) {
	src := `package views

import "github.com/ricochet2200/glimmer/inputs"

func (d *Detailshost) Build() {
	root := inputs.NewContainer("root")
	details := NewTicketDetails("details")
	root.AddChild(details)
	after := inputs.NewLabel("after", "after")
	root.AddChild(after)
	d.AddChild(root)
}
`
	doc, reasons := DocFromGoSource("detailshost.glimmer.go", []byte(src), stagedHostsReg())
	if len(reasons) != 0 {
		t.Fatalf("reasons = %v", reasons)
	}
	types := map[string]string{}
	typesByID(doc.Root, types)
	if got := types["details"]; got != TicketDetailsType {
		t.Errorf("node \"details\" type = %q, want %q (all nodes: %v)", got, TicketDetailsType, types)
	}
	if _, reasons := DocFromGoSource("detailshost.glimmer.go", []byte(src), catalog.New()); len(reasons) == 0 {
		t.Error("bare registry accepted TicketDetails — the staged registration must be what admits it")
	}
}

// The entries are the load-bearing piece: a bare registry rejects the
// same source, which is exactly what kept these views on JSON.
func TestStagedHosts_BareRegistryRejects(t *testing.T) {
	if _, reasons := DocFromGoSource("bugs.glimmer.go", []byte(stagedHostsView), catalog.New()); len(reasons) == 0 {
		t.Error("bare registry accepted staging hosts — RegisterStagedHosts is a no-op")
	}
}
