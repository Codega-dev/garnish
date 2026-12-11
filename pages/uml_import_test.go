package pages

import (
	"errors"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/uml"
)

// isolateAppSettings points the settings loader at an empty config dir, so a
// test that reaches importServerSchema gets tokenless defaults. CurrentDSL then
// fails before opening a connection, which keeps these tests off the network
// while still exercising the real fetch-arming path.
func isolateAppSettings(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)         // windows
	t.Setenv("XDG_CONFIG_HOME", dir) // linux
	t.Setenv("HOME", dir)            // darwin
}

// umlStatus reads the toolbar status line the page writes through setDSLStatus.
func umlStatus(u *Uml) string {
	lbl, _ := core.FindByID(u, "uml-dsl-status").(*inputs.Label)
	if lbl == nil {
		return ""
	}
	return lbl.Text
}

// TestPollImport_StaleResultRefetchesInsteadOfBlanking reproduces the boot race:
// Wire starts a fetch for one document and SetDocument starts another before it
// lands. The late result belongs to a document that is no longer open, and
// dropping it silently left the page permanently blank — the fetch channel had
// already been cleared, so nothing ever retried.
func TestPollImport_StaleResultRefetchesInsteadOfBlanking(t *testing.T) {
	isolateAppSettings(t)

	current := models.New()
	u := newUmlForImportTest(current)
	current.Tables = []models.Table{{NodeID: "Kept", Name: "Kept"}}

	superseded := models.New()
	u.pendingImport <- schemaImport{
		dsl:    "table Gone {\n  id uuid pk\n}",
		tables: []models.Table{{NodeID: "Gone", Name: "Gone"}},
		doc:    superseded,
	}
	u.pollImport()

	if len(u.doc.Tables) != 1 || u.doc.Tables[0].Name != "Kept" {
		t.Errorf("a stale result overwrote the open document: %+v", u.doc.Tables)
	}
	if u.pendingImport == nil {
		t.Fatal("a stale result must re-arm the fetch; leaving it nil is the blank page")
	}
}

// TestImportServerSchema_EachFetchOwnsItsChannel: two fetches in flight must not
// contend for one slot. Sharing a buffered(1) channel let the loser block
// forever and deliver into a channel pollImport had already dropped.
func TestImportServerSchema_EachFetchOwnsItsChannel(t *testing.T) {
	isolateAppSettings(t)

	doc := models.New()
	u := newUmlForImportTest(doc)

	u.importServerSchema()
	first := u.pendingImport
	u.importServerSchema()
	second := u.pendingImport

	if first == nil || second == nil {
		t.Fatal("both fetches must arm a channel")
	}
	if first == second {
		t.Error("a superseded fetch still shares the live channel; its result can displace the current one")
	}
	// Neither goroutine can block: each owns a buffered slot nobody else claims.
	if cap(first) < 1 || cap(second) < 1 {
		t.Errorf("fetch channels must be buffered, got caps %d and %d", cap(first), cap(second))
	}
}

// TestPollImport_ReportsEveryDeadEnd: each way an import can end with nothing
// drawn must say so. These paths used to return silently, which is why "no
// tables" and "no status line" looked identical to a broken page.
func TestPollImport_ReportsEveryDeadEnd(t *testing.T) {
	cases := []struct {
		name string
		res  func(doc *models.Document) schemaImport
	}{
		{"fetch failed", func(d *models.Document) schemaImport {
			return schemaImport{err: errors.New("connection refused"), doc: d}
		}},
		{"server has no schema", func(d *models.Document) schemaImport {
			return schemaImport{doc: d}
		}},
		{"parsed zero tables", func(d *models.Document) schemaImport {
			return schemaImport{dsl: "# nothing but a comment", doc: d}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := models.New()
			u := newUmlForImportTest(doc)
			u.Build() // the status label lives in the designer-owned widget tree

			u.pendingImport <- c.res(doc)
			u.pollImport()

			if got := umlStatus(u); got == "" {
				t.Error("import dead-ended without telling the user why")
			}
		})
	}
}

// TestPollImport_NoSchemaRecordedReadsAsAnInvitation: omni answers with a 404
// until something has been applied. That is a first-run state, not a fault, and
// must not be reported as a failure.
func TestPollImport_NoSchemaRecordedReadsAsAnInvitation(t *testing.T) {
	got := importErrorMessage(errors.New("server returned 404: no schema recorded"), 0)
	if got == "" || strings.Contains(got, "failed") {
		t.Errorf("a never-applied schema should read as an invitation, got %q", got)
	}
	if fail := importErrorMessage(errors.New("connection refused"), 0); !strings.Contains(fail, "failed") {
		t.Errorf("a real error should still read as a failure, got %q", fail)
	}
	// A malformed local delta file fails the whole parse, server tables included.
	withDelta := importErrorMessage(errors.New("parse error at line 3"), 4)
	if !strings.Contains(withDelta, "schema/*.dsl") {
		t.Errorf("an overlaid delta should be named as a suspect, got %q", withDelta)
	}
}

// TestSetDocument_NilClosesCleanly: Designer publishes a nil document when the
// last canvas tab closes. Forwarding that into the binder used to dereference it
// on the next seed.
func TestSetDocument_NilClosesCleanly(t *testing.T) {
	doc := models.New()
	u := newUmlForImportTest(doc)
	u.Build()

	u.pendingImport <- schemaImport{
		dsl:    "table A {\n  id uuid pk\n}",
		tables: []models.Table{{NodeID: "A", Name: "A"}},
		doc:    doc,
	}
	u.pollImport()
	if len(u.binder.diagram.Graph().Nodes()) == 0 {
		t.Fatal("setup: expected a seeded node")
	}

	u.SetDocument(nil) // must not panic

	if got := len(u.binder.diagram.Graph().Nodes()); got != 0 {
		t.Errorf("closing the last canvas should clear the diagram, %d nodes left", got)
	}
	if u.draftDSL != "" {
		t.Errorf("draftDSL should clear with the document, got %q", u.draftDSL)
	}
	if umlStatus(u) == "" {
		t.Error("closing the last canvas should explain the empty diagram")
	}
}

// TestAutoArrange_IsNotAUserEdit: arranging is deterministic layout the app
// computed for itself, not something the user changed. Reporting each of the
// moved nodes as an edit ran one full project save per table — on an untitled
// canvas that writes a new page into the project directory and regenerates its
// sources, and the document churn that followed tore the diagram back down.
func TestAutoArrange_IsNotAUserEdit(t *testing.T) {
	doc := models.New()
	u := &Uml{
		BaseWidget:   core.NewBaseWidget("uml"),
		autoArranged: map[*models.Document]bool{},
		doc:          doc,
	}
	saves := 0
	u.binder = NewUMLBinder(uml.NewDiagram("d"), doc, func() { saves++ }, nil)

	doc.Tables = []models.Table{
		{NodeID: "A", Name: "A"}, {NodeID: "B", Name: "B"}, {NodeID: "C", Name: "C"},
	}
	u.binder.SetDocument(doc)

	u.autoArrange()

	if saves != 0 {
		t.Errorf("auto-arrange reported %d user edit(s); a computed layout must not dirty the project", saves)
	}
	// Positions must still reach the document — only the save is withheld.
	moved := false
	for _, tbl := range u.doc.Tables {
		if tbl.X != 0 || tbl.Y != 0 {
			moved = true
			break
		}
	}
	if !moved {
		t.Error("suppressing the save also lost the arranged positions")
	}
	// A real edit still saves.
	u.binder.mutated()
	if saves != 1 {
		t.Errorf("after the quiet window a genuine edit must save, got %d", saves)
	}
}
