package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/uml"
)

// The bug the user actually met, and the reason every existing test missed it:
// the tests started from an EMPTY document, so pollImport's position-merge had
// nothing to merge and the imported NodeIDs survived. The app starts from the
// document the designer publishes, and that one carried 33 tables whose NodeID
// was "" — a shape written by an older save. The merge copied that empty id
// over each freshly-imported one, Graph.AddNode rejected all 33 with "empty
// node id", every error was discarded, and the status line counted the model
// and reported "Auto-arranged 33 table(s)." over an empty grid.

// legacyDoc is a document as an older save left it: tables with names and no
// NodeID.
func legacyDoc(names ...string) *models.Document {
	doc := models.New()
	for _, n := range names {
		doc.Tables = append(doc.Tables, models.Table{Name: n}) // NodeID deliberately absent
	}
	return doc
}

func TestPollImport_LegacyDocumentWithoutNodeIDsStillDraws(t *testing.T) {
	u, d := newUmlWithDiagram(t)
	u.SetDocument(legacyDoc("Users", "Orders", "Items"))

	// The server answers with properly-identified tables, as dslimport builds
	// them (NodeID == Name).
	ch := make(chan schemaImport, 1)
	ch <- schemaImport{
		dsl: "table Users {}\ntable Orders {}\ntable Items {}\n",
		tables: []models.Table{
			{NodeID: "Users", Name: "Users"},
			{NodeID: "Orders", Name: "Orders"},
			{NodeID: "Items", Name: "Items"},
		},
		doc: u.doc,
	}
	u.pendingImport = ch
	u.pollImport()

	if got := len(d.Graph().Nodes()); got != 3 {
		t.Fatalf("the diagram drew %d of 3 table(s) — status says %q", got, umlStatus(u))
	}
	for _, want := range []string{"Users", "Orders", "Items"} {
		if d.Graph().Node(want) == nil {
			t.Errorf("no node for %q", want)
		}
	}
	// ...and the document heals: the tables now carry the identity they need.
	for _, tb := range u.doc.Tables {
		if tb.NodeID == "" {
			t.Errorf("table %q still has no NodeID after import", tb.Name)
		}
	}
}

// A saved position must still win — the merge exists to preserve layout, and
// repairing the identity must not throw that away.
func TestPollImport_SavedPositionsSurviveTheIdentityRepair(t *testing.T) {
	u, d := newUmlWithDiagram(t)
	prior := models.New()
	prior.Tables = []models.Table{{NodeID: "Users", Name: "Users", X: 640, Y: 480}}
	u.SetDocument(prior)

	ch := make(chan schemaImport, 1)
	ch <- schemaImport{
		dsl:    "table Users {}\n",
		tables: []models.Table{{NodeID: "Users", Name: "Users"}},
		doc:    u.doc,
	}
	u.pendingImport = ch
	u.pollImport()

	n := d.Graph().Node("Users")
	if n == nil {
		t.Fatalf("Users was not drawn — status %q", umlStatus(u))
	}
	if n.X != 640 || n.Y != 480 {
		t.Errorf("saved position lost: got (%d,%d), want (640,480)", n.X, n.Y)
	}
}

// When the diagram genuinely cannot hold a node, the page must say so rather
// than count the model. This is the assertion that would have turned a blank
// canvas into a one-line explanation.
func TestPollImport_UndrawableTablesAreReported(t *testing.T) {
	u, _ := newUmlWithDiagram(t)
	u.SetDocument(models.New())

	ch := make(chan schemaImport, 1)
	ch <- schemaImport{
		dsl: "table Users {}\n",
		tables: []models.Table{
			{NodeID: "Users", Name: "Users"},
			{NodeID: "Users", Name: "Users"}, // duplicate id — the graph rejects the second
		},
		doc: u.doc,
	}
	u.pendingImport = ch
	u.pollImport()

	got := umlStatus(u)
	if !strings.Contains(got, "could not be drawn") {
		t.Errorf("status %q does not report the table the diagram refused", got)
	}
}

// newUmlWithDiagram builds a wired UML page with a laid-out canvas, and returns
// the page and its diagram.
func newUmlWithDiagram(t *testing.T) (*Uml, *uml.Diagram) {
	t.Helper()
	u := unmountAtEnd(t, NewUml())
	u.Layout(render.Rect{X: 0, Y: 0, W: 1200, H: 800})
	d, _ := core.FindByID(u, "uml-canvas").(*uml.Diagram)
	if d == nil {
		t.Fatal("no uml-canvas diagram")
	}
	if u.binder == nil {
		u.binder = &UMLBinder{diagram: d, doc: models.New()}
	}
	return u, d
}
