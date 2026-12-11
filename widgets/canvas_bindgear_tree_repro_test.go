package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/render"
)

// TestContextMenu_ConfigureDataForBindable: right-clicking a bindable widget
// offers "Configure data…", and it opens the wizard — the reliable entry point
// that doesn't depend on the floating gear's size/placement. A non-bindable
// widget doesn't get the item (no dead control).
func TestContextMenu_ConfigureDataForBindable(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "lbl"})
	doc.AddChild("root", models.NodeJSON{Type: "Separator", ID: "sep"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }

	c.handleContextMenu("grid", render.Point{X: 10, Y: 10})
	click := configureDataItem(t, c)
	if click == nil {
		t.Fatal("right-clicking a Tree should offer 'Configure data…'")
	}
	click()
	if opened != "grid" {
		t.Fatalf("Configure data… opened %q, want grid", opened)
	}

	// A Label declares a bindable Input (a scalar aggregate value sink) — it
	// gets the item too.
	c.handleContextMenu("lbl", render.Point{X: 10, Y: 10})
	click = configureDataItem(t, c)
	if click == nil {
		t.Fatal("right-clicking a Label should offer 'Configure data…' (value sink)")
	}
	click()
	if opened != "lbl" {
		t.Fatalf("Configure data… opened %q, want lbl", opened)
	}

	// A Separator has no rows, options, or Inputs surface — no item.
	c.handleContextMenu("sep", render.Point{X: 10, Y: 10})
	if configureDataItem(t, c) != nil {
		t.Error("a non-bindable widget must not get the 'Configure data…' item")
	}
}

// configureDataItem returns the OnClick of the "Configure data…" context item,
// or nil when the current menu doesn't have it.
func configureDataItem(t *testing.T, c *Canvas) func() {
	t.Helper()
	if c.contextMenu == nil {
		return nil
	}
	for _, it := range c.contextMenu.Items {
		if it.Label == "Configure data…" {
			return it.OnClick
		}
	}
	return nil
}

// configureStepperItem returns the OnClick of the "Configure stepper…"
// context item, or nil when the current menu doesn't have it.
func configureStepperItem(t *testing.T, c *Canvas) func() {
	t.Helper()
	if c.contextMenu == nil {
		return nil
	}
	for _, it := range c.contextMenu.Items {
		if it.Label == "Configure stepper…" {
			return it.OnClick
		}
	}
	return nil
}

// TestContextMenu_ConfigureStepperForStepChild: right-clicking a step page
// (a Container inside a Stepper) offers "Configure stepper…" targeting the
// rail — rail clicks select step content, so the stepper itself is otherwise
// hard to target, and syncing steps is the common intent. A container that is
// not a step gets no such item.
func TestContextMenu_ConfigureStepperForStepChild(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Stepper", ID: "flow"})
	doc.AddChild("flow", models.NodeJSON{Type: "Container", ID: "step0"})
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "plain"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }

	c.handleContextMenu("step0", render.Point{X: 10, Y: 10})
	click := configureStepperItem(t, c)
	if click == nil {
		t.Fatal("right-clicking a step page should offer 'Configure stepper…'")
	}
	click()
	if opened != "flow" {
		t.Fatalf("Configure stepper… opened %q, want the parent rail", opened)
	}

	c.handleContextMenu("plain", render.Point{X: 10, Y: 10})
	if configureStepperItem(t, c) != nil {
		t.Error("a non-step container must not get the 'Configure stepper…' item")
	}

	c.handleContextMenu("flow", render.Point{X: 10, Y: 10})
	if configureStepperItem(t, c) != nil {
		t.Error("the stepper itself must not get a redundant 'Configure stepper…' item (its own Configure data… covers it)")
	}
}

// TestContextMenu_ConfigureBoardForKanban: right-clicking a Kanban offers
// "Configure board…" (not the rows "Configure data…"), and it opens the
// board wizard — lanes are not columns.
func TestContextMenu_ConfigureBoardForKanban(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Kanban", ID: "board"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }

	c.handleContextMenu("board", render.Point{X: 10, Y: 10})
	if configureDataItem(t, c) != nil {
		t.Error("a Kanban must not offer the rows 'Configure data…' item")
	}
	click := configureBoardItem(c)
	if click == nil {
		t.Fatal("right-clicking a Kanban should offer 'Configure board…'")
	}
	click()
	if opened != "board" {
		t.Fatalf("'Configure board…' opened %q, want board", opened)
	}
}

// configureBoardItem returns the OnClick of the "Configure board…" context
// item, or nil when the current menu doesn't have it.
func configureBoardItem(c *Canvas) func() {
	if c.contextMenu == nil {
		return nil
	}
	for _, it := range c.contextMenu.Items {
		if it.Label == "Configure board…" {
			return it.OnClick
		}
	}
	return nil
}

// TestContextMenu_ConfigureDiagramForDiagram: right-clicking a Diagram offers
// "Configure diagram…" (not the rows "Configure data…"), and it opens the
// diagram wizard — typed slots and edge kinds, not columns.
func TestContextMenu_ConfigureDiagramForDiagram(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Diagram", ID: "diagram"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }

	c.handleContextMenu("diagram", render.Point{X: 10, Y: 10})
	if configureDataItem(t, c) != nil {
		t.Error("a Diagram must not offer the rows 'Configure data…' item")
	}
	var click func()
	if c.contextMenu != nil {
		for _, it := range c.contextMenu.Items {
			if it.Label == "Configure diagram…" {
				click = it.OnClick
			}
		}
	}
	if click == nil {
		t.Fatal("right-clicking a Diagram should offer 'Configure diagram…'")
	}
	click()
	if opened != "diagram" {
		t.Fatalf("'Configure diagram…' opened %q, want diagram", opened)
	}
}

// TestContextMenu_ConfigureGraphForGraph: right-clicking a Graph offers
// "Configure graph…" (not the rows "Configure data…"), and it opens the
// graph wizard — nodes plus edges, not columns.
func TestContextMenu_ConfigureGraphForGraph(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "flow"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }

	c.handleContextMenu("flow", render.Point{X: 10, Y: 10})
	if configureDataItem(t, c) != nil {
		t.Error("a Graph must not offer the rows 'Configure data…' item")
	}
	var click func()
	if c.contextMenu != nil {
		for _, it := range c.contextMenu.Items {
			if it.Label == "Configure graph…" {
				click = it.OnClick
			}
		}
	}
	if click == nil {
		t.Fatal("right-clicking a Graph should offer 'Configure graph…'")
	}
	click()
	if opened != "flow" {
		t.Fatalf("'Configure graph…' opened %q, want flow", opened)
	}
}

// TestContextMenu_ConfigureDataForContainer: right-clicking a stamping Container
// opens the wizard through "Configure data…" — the container's only binding
// entry point now that the floating gear is gone.
func TestContextMenu_ConfigureDataForContainer(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "cards", Children: []models.NodeJSON{
		{Type: "Container", ID: "card"},
	}})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }

	c.handleContextMenu("cards", render.Point{X: 10, Y: 10})
	click := configureDataItem(t, c)
	if click == nil {
		t.Fatal("right-clicking a Container should offer 'Configure data…'")
	}
	click()
	if opened != "cards" {
		t.Fatalf("Configure data… opened %q, want cards", opened)
	}
}
