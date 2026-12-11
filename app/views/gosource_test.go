package views

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"

	_ "github.com/ricochet2200/glimmer/charts"
	_ "github.com/ricochet2200/glimmer/editors"
	_ "github.com/ricochet2200/glimmer/inputs"
	_ "github.com/ricochet2200/glimmer/layout"
)

const gosourceTestView = `package views

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (status *Status) Build() {
	status.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	card := inputs.NewContainer("card")
	status.AddChild(card)
	name := inputs.NewLabel("name", "")
	card.AddChild(name)
	reload := inputs.NewButton("reload", "Refresh")
	card.AddChild(reload)

	// Wires
	reload.SubscribeClicked(func() { status.refresh() })
}

func (status *Status) refresh() {}

const StatusBindings = ` + "`" + `{
  "Records": [
    {"Target": "card", "Table": "", "Fields": [{"Target": "name", "Column": "name"}]}
  ],
  "Wires": [
    {"SenderID": "reload", "Signal": "Clicked", "Command": "refresh"}
  ]
}` + "`" + `
`

// DocFromGoSource parses layout + Bindings without executing: the served
// root is a real Container (the hand-written receiver unwraps to a
// synthetic wrapper), records/wires come from the const.
func TestDocFromGoSource_LayoutAndBindings(t *testing.T) {
	doc, reasons := DocFromGoSource("status.glimmer.go", []byte(gosourceTestView), catalog.New())
	if len(reasons) != 0 {
		t.Fatalf("reasons = %v", reasons)
	}
	if doc.Root.Type != "Container" || doc.Root.ID != "status-root" {
		t.Errorf("root = %+v, want synthetic status-root Container", doc.Root)
	}
	if len(doc.Root.Children) != 1 || doc.Root.Children[0].ID != "card" {
		t.Errorf("root children = %+v, want the card", doc.Root.Children)
	}
	if len(doc.Records) != 1 || doc.Records[0].Fields[0].Column != "name" {
		t.Errorf("records = %+v", doc.Records)
	}
	if len(doc.Wires) != 1 || doc.Wires[0].Command != "refresh" {
		t.Errorf("wires = %+v", doc.Wires)
	}
}

// Series and funnels ride the Bindings const like records and wires, so a
// migrated view keeps its chart bindings (the objectives view's samples
// chart and bugs funnel would otherwise go silent).
func TestDocFromGoSource_SeriesAndFunnels(t *testing.T) {
	src := `package views

import (
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (o *Objectives) Build() {
	o.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	root := inputs.NewContainer("root")
	o.AddChild(root)
	samples := charts.NewChart("samples")
	root.AddChild(samples)
	funnel := charts.NewChart("funnel")
	root.AddChild(funnel)
}

const ObjectivesBindings = ` + "`" + `{
  "Records": [
    {"Target": "root", "Table": "objectives", "Fields": [{"Target": "samples", "Column": "title"}]}
  ],
  "Series": [
    {"Target": "samples", "Scope": "root", "QueryField": "objectiveSamplesSeries", "FilterColumn": "objectiveId", "FilterFrom": "id"}
  ],
  "Funnels": [
    {"Target": "funnel", "TicketKind": "bugs"}
  ]
}` + "`" + `
`
	doc, reasons := DocFromGoSource("objectives.glimmer.go", []byte(src), catalog.New())
	if len(reasons) != 0 {
		t.Fatalf("reasons = %v", reasons)
	}
	if len(doc.Series) != 1 || doc.Series[0].QueryField != "objectiveSamplesSeries" {
		t.Errorf("series = %+v", doc.Series)
	}
	if len(doc.Funnels) != 1 || doc.Funnels[0].TicketKind != "bugs" {
		t.Errorf("funnels = %+v", doc.Funnels)
	}
}

func TestDocFromGoSource_NoBuildRejected(t *testing.T) {
	_, reasons := DocFromGoSource("bad.glimmer.go", []byte("package views\n"), catalog.New())
	if len(reasons) == 0 {
		t.Error("source without Build accepted")
	}
}

func TestDocFromGoSource_BadBindingsRejected(t *testing.T) {
	src := "package views\n\nfunc (s *Status) Build() {}\n\nconst StatusBindings = `{nope`\n"
	_, reasons := DocFromGoSource("bad.glimmer.go", []byte(src), catalog.New())
	if len(reasons) == 0 {
		t.Error("bad Bindings JSON accepted")
	}
}

func TestServedRoot_UnwrapOnlyStandIns(t *testing.T) {
	reg := catalog.New()
	kids := []models.NodeJSON{{Type: "Label", ID: "name"}}
	// A root naming no catalog entry is the hand-written receiver: wrap
	// it so the served tree is real widgets all the way down.
	wrapped := servedRoot("status.glimmer.go", models.NodeJSON{Type: "Status", Children: kids}, reg)
	if wrapped.Type != "Container" || wrapped.ID != "status-root" {
		t.Errorf("wrapped = %+v, want synthetic status-root Container", wrapped)
	}
	if len(wrapped.Children) != 1 || wrapped.Children[0].ID != "name" {
		t.Errorf("wrapped children = %+v, want the parsed children", wrapped.Children)
	}
	// A root that resolves stays untouched.
	real := servedRoot("card.glimmer.go", models.NodeJSON{Type: "Container", ID: "card", Children: kids}, reg)
	if real.Type != "Container" || real.ID != "card" {
		t.Errorf("real = %+v, want unchanged", real)
	}
}

const datasetTestView = `package views

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (list *List) Build() {
	list.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	tree := inputs.NewTree("rows")
	list.AddChild(tree)
}

const ListBindings = ` + "`" + `{
  "Datasets": [
    {"Name": "rows", "Target": "TARGET", "Table": "acme_Notes", "Columns": ["title"]}
  ]
}` + "`" + `
`

// A served file carries list datasets in its Bindings const.
func TestDocFromGoSource_Datasets(t *testing.T) {
	src := strings.ReplaceAll(datasetTestView, "TARGET", "rows")
	doc, reasons := DocFromGoSource("list.glimmer.go", []byte(src), catalog.New())
	if len(reasons) != 0 {
		t.Fatalf("reasons = %v", reasons)
	}
	if len(doc.Datasets) != 1 || doc.Datasets[0].Table != "acme_Notes" || doc.Datasets[0].Target != "rows" {
		t.Errorf("datasets = %+v", doc.Datasets)
	}
}

// A dataset naming a widget the tree lacks is rejected with a reason.
func TestDocFromGoSource_DatasetUnknownTarget(t *testing.T) {
	src := strings.ReplaceAll(datasetTestView, "TARGET", "nope")
	doc, reasons := DocFromGoSource("list.glimmer.go", []byte(src), catalog.New())
	if doc != nil || len(reasons) == 0 || !strings.Contains(strings.Join(reasons, ";"), "unknown widget") {
		t.Fatalf("doc=%v reasons=%v, want unknown-target rejection", doc, reasons)
	}
}
