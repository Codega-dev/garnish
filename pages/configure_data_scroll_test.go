package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// wideSchemaMeta mirrors the bugs table the report came from: eleven plain
// fields plus two foreign keys, which is more rows than the wizard's dialog can
// show at once.
func wideSchemaMeta(table string) []schemaColumn {
	switch table {
	case "persons":
		return []schemaColumn{
			{Name: "createdAt", Base: "timestamptz"},
			{Name: "email", Base: "text"},
			{Name: "id", Base: "uuid"},
			{Name: "kind", Base: "enum", EnumValues: []string{"human", "plugin"}},
			{Name: "name", Base: "text"},
		}
	case "groups":
		return []schemaColumn{
			{Name: "createdAt", Base: "timestamptz"},
			{Name: "id", Base: "uuid"},
			{Name: "kind", Base: "text"},
			{Name: "name", Base: "text"},
			{Name: "path", Base: "ltree"},
		}
	case "bugs":
		return []schemaColumn{
			{Name: "assigneeId", Base: "uuid", IsFK: true, FKTable: "persons"},
			{Name: "createdAt", Base: "timestamptz"},
			{Name: "data", Base: "jsonb"},
			{Name: "description", Base: "text"},
			{Name: "filedBy", Base: "text"},
			{Name: "groupId", Base: "uuid", IsFK: true, FKTable: "groups"},
			{Name: "id", Base: "uuid"},
			{Name: "kind", Base: "text"},
			{Name: "path", Base: "ltree"},
			{Name: "severity", Base: "enum", EnumValues: []string{"low", "high"}},
			{Name: "source", Base: "enum", EnumValues: []string{"human", "ai"}},
			{Name: "title", Base: "text"},
			{Name: "updatedAt", Base: "timestamptz"},
		}
	}
	return nil
}

// wideColumnsWizard is the wizard over wideSchemaMeta, still on the Source step
// — where it opens.
func wideColumnsWizard(t *testing.T) *ConfigureData {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.Datasets = []models.Dataset{{Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "bugs"}}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsFor = func(table string) []string { return columnNames(wideSchemaMeta(table)) }
	cx.columnsMeta = wideSchemaMeta

	ct := NewConfigureData()
	ct.Configure("grid", cx)
	return ct
}

// TestConfigureDataModal_ScrollsWhenTheSchemaLandsLate is the regression for
// "the page isn't scrollable until I check a box".
//
// The field list comes from the omni server, so the wizard can open before the
// schema is in hand — with a short list, which is the height the dialog sized
// itself to. Once the fields arrive the list is taller than the screen, but a
// shown dialog is detached from the widget tree: nothing re-measured it, so the
// wheel stayed dead. Ticking a field only appeared to fix it because a commit
// re-Shows the modal.
func TestConfigureDataModal_ScrollsWhenTheSchemaLandsLate(t *testing.T) {
	const screenW, screenH = 1000, 760

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.Datasets = []models.Dataset{{Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "bugs"}}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	loaded := false
	schema := func(table string) []schemaColumn {
		if !loaded {
			return nil
		}
		return wideSchemaMeta(table)
	}
	cx.columnsFor = func(table string) []string { return columnNames(schema(table)) }
	cx.columnsMeta = schema

	ct := NewConfigureData()
	ct.Configure("grid", cx)
	ct.stepper.SetActiveStep(1)

	host := core.NewBaseWidget("host")
	host.SetBounds(render.Rect{X: 0, Y: 0, W: screenW, H: screenH})
	modal := configureDataModal(ct, host, screenW, screenH)
	t.Cleanup(modal.Close)

	loaded = true
	ct.rebuildColumns(ct.dataset()) // what the schema's arrival triggers
	modal.Update()                  // the per-frame pass a shown overlay now gets

	if h := modal.Bounds().H; h > screenH {
		t.Errorf("dialog is %dpx tall on a %dpx screen — it should cap and scroll, not run off the bottom", h, screenH)
	}
	before := ct.Bounds().Y
	modal.OnWheel(&core.WheelEvent{ID: core.NextEventID(), DY: -3})
	if ct.Bounds().Y == before {
		t.Errorf("wheel did nothing once the fields arrived (content Y stayed %d): the dialog never noticed its content grew", before)
	}
}

// Expanding a relation group grows the list too, and that goes through no
// commit at all — the dialog has to keep up with it the same way.
func TestConfigureDataModal_ScrollsAfterExpandingARelation(t *testing.T) {
	const screenW, screenH = 1000, 760

	ct := wideColumnsWizard(t)
	host := core.NewBaseWidget("host")
	host.SetBounds(render.Rect{X: 0, Y: 0, W: screenW, H: screenH})
	modal := configureDataModal(ct, host, screenW, screenH)
	t.Cleanup(modal.Close)
	ct.stepper.SetActiveStep(1)
	modal.Update()

	// Scroll to the bottom of the un-expanded list, then open both relations —
	// the caret click, which commits nothing.
	for i := 0; i < 40; i++ {
		modal.OnWheel(&core.WheelEvent{ID: core.NextEventID(), DY: -3})
	}
	atBottom := ct.Bounds().Y
	for n := range ct.relNodeName {
		n.Expanded = true
	}
	ct.colsTree.SetRoot(ct.colsTree.Root()) // re-flatten the visible rows
	modal.Update()

	for i := 0; i < 40; i++ {
		modal.OnWheel(&core.WheelEvent{ID: core.NextEventID(), DY: -3})
	}
	if ct.Bounds().Y >= atBottom {
		t.Errorf("expanding the relations added rows but the scroll extent didn't grow (bottom stayed %d)", atBottom)
	}
}
