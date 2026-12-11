package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// withLightTheme installs themes.Light() as the active theme for the
// duration of the test and restores the previous theme on cleanup.
func withLightTheme(t *testing.T) {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
}

// TestPalette_HasNoOtherSection verifies the single vocabulary has no
// "Other" bucket: every widget groups under its catalog Category.
func TestPalette_HasNoOtherSection(t *testing.T) {
	withLightTheme(t)

	sections := GlimmerSections(catalog.New())
	for _, sec := range sections {
		if sec.Title == "Other" {
			t.Errorf("unexpected %q section; entries=%v", sec.Title, sec.Entries)
		}
	}
}

// TestPalette_WidgetsSectionHoldsPartsNotTools verifies the garnish-owned
// Widgets section lists droppable parts (WorkflowStateCard) but not
// Theme-page-internal tools: FontCard is constructed in code and stays out
// of the widget list by design.
func TestPalette_WidgetsSectionHoldsPartsNotTools(t *testing.T) {
	withLightTheme(t)

	sections := GlimmerSections(catalog.New())
	if got := lookupEntry(sections, "WorkflowStateCard"); got == nil {
		t.Error("WorkflowStateCard missing from the palette")
	}
	if got := lookupEntry(sections, "FontCard"); got != nil {
		t.Error("FontCard should not be palette-listed; it is constructed in code by the Theme page")
	}
}

// TestPalette_RegroupedWidgets verifies the desktop/canvas widgets group by
// role: DockArea with containers, the editors and file widgets with inputs,
// Graph and Diagram with display.
func TestPalette_RegroupedWidgets(t *testing.T) {
	withLightTheme(t)

	sections := GlimmerSections(catalog.New())
	byTitle := map[string]PaletteSection{}
	for _, sec := range sections {
		byTitle[sec.Title] = sec
	}

	for typ, title := range map[string]string{
		"DockArea":       "Containers",
		"Editor":         "Inputs",
		"GoEditor":       "Inputs",
		"FileExplorer":   "Inputs",
		"OpenFileDialog": "Inputs",
		"Graph":          "Display",
		"Diagram":        "Display",
	} {
		sec, ok := byTitle[title]
		if !ok {
			t.Errorf("missing %q section; got titles=%v", title, sectionTitles(sections))
			continue
		}
		if !sectionContains(sec, typ) {
			t.Errorf("%q section missing %q", title, typ)
		}
	}
}

// TestPalette_LabelsAreCanonical verifies the palette shows the name the
// code constructs with: Label always equals Type, never an alias.
func TestPalette_LabelsAreCanonical(t *testing.T) {
	withLightTheme(t)

	sections := GlimmerSections(catalog.New())

	for _, typ := range []string{"Tree", "TextInput", "TabView", "Separator", "RadioButton"} {
		got := lookupEntry(sections, typ)
		if got == nil {
			t.Errorf("entry %q not found in any section", typ)
			continue
		}
		if got.Label != typ {
			t.Errorf("entry %q Label: got %q, want %q", typ, got.Label, typ)
		}
	}
	// ToolTip is an overlay/portal widget (Overlay: true), so it stays
	// hidden from the palette by design — like Menu and Dialog.
	if got := lookupEntry(sections, "ToolTip"); got != nil {
		t.Errorf("overlay ToolTip should be hidden from the palette")
	}
}

// TestPalette_IncludesKanban verifies the board widget is offered in the
// widgets pane under both themes: a widget the designer can't place can't
// be bound either.
func TestPalette_IncludesKanban(t *testing.T) {
	for name, setTheme := range map[string]func(*testing.T){
		"light": func(t *testing.T) {
			prev := theme.Active()
			theme.SetTheme(themes.Light())
			t.Cleanup(func() { theme.SetTheme(prev) })
		},
		"dark": func(t *testing.T) {
			prev := theme.Active()
			theme.SetTheme(themes.Dark())
			t.Cleanup(func() { theme.SetTheme(prev) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			setTheme(t)
			got := lookupEntry(GlimmerSections(catalog.New()), "Kanban")
			if got == nil {
				t.Fatal("Kanban missing from the palette")
			}
		})
	}
}

// TestPalette_KanbanDropLandsOnCanvas verifies the pane entry survives the
// drop: a palette drag of Kanban onto the canvas creates the node. Listing
// without landing is the failure the widgets-pane complaint describes.
func TestPalette_KanbanDropLandsOnCanvas(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	d := newTestDesigner(t)
	if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Kanban"}) {
		t.Fatal("canvas rejected a Kanban palette drop")
	}
	kids := d.canvas.Doc().Root.Children
	if len(kids) != 1 || kids[0].Type != "Kanban" {
		t.Fatalf("dropped children = %+v, want one Kanban", kids)
	}
}

// TestPalette_BadgeOverlayDropLandsOnCanvas verifies a BadgeOverlay drop
// constructs through the generic ctor path: the constructor's nil host
// default compiles, and the host is added afterwards as the overlay's child.
func TestPalette_BadgeOverlayDropLandsOnCanvas(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	d := newTestDesigner(t)
	if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "BadgeOverlay"}) {
		t.Fatal("canvas rejected a BadgeOverlay palette drop")
	}
	kids := d.canvas.Doc().Root.Children
	if len(kids) != 1 || kids[0].Type != "BadgeOverlay" {
		t.Fatalf("dropped children = %+v, want one BadgeOverlay", kids)
	}
	cn := d.canvas.FindCanvasNode(kids[0].ID)
	if cn == nil {
		t.Fatal("no canvas node for the dropped BadgeOverlay")
	}
	ov, ok := cn.Widget.(*inputs.BadgeOverlay)
	if !ok {
		t.Fatalf("live widget is %T, want *inputs.BadgeOverlay", cn.Widget)
	}
	// The canvas wraps every live child in a CanvasNode; the seeded host is
	// the wrapped bell button.
	host := ov.Host()
	if wrap, ok := host.(*widgets.CanvasNode); ok {
		host = wrap.Widget
	}
	bell, ok := host.(*inputs.Button)
	if !ok {
		t.Fatalf("overlay host is %T, want the catalog's bell *inputs.Button", ov.Host())
	}
	if bell.IconName != "notifications" {
		t.Fatalf("bell icon = %q, want notifications", bell.IconName)
	}
	if len(kids[0].Children) != 1 || kids[0].Children[0].Type != "Button" {
		t.Fatalf("doc children = %+v, want the bell Button as the declared host", kids[0].Children)
	}
}

// TestPalette_Tier1DropsLandOnCanvas verifies the remaining tier-1 display
// widgets drop onto the canvas and create their nodes, like every other
// palette entry.
func TestPalette_Tier1DropsLandOnCanvas(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	d := newTestDesigner(t)
	for i, typ := range []string{"AvatarGroup", "BadgeOverlay", "EmptyState"} {
		if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: typ}) {
			t.Fatalf("canvas rejected a %s palette drop", typ)
		}
		kids := d.canvas.Doc().Root.Children
		if len(kids) != i+1 {
			t.Fatalf("after dropping %s children = %+v", typ, kids)
		}
		// A drop lands at the canvas's drop index, not necessarily last, so
		// find the new node by type.
		var found *models.NodeJSON
		for k := range kids {
			if kids[k].Type == typ {
				found = &kids[k]
			}
		}
		if found == nil {
			t.Fatalf("after dropping %s children = %+v", typ, kids)
		}
		if cn := d.canvas.FindCanvasNode(found.ID); cn == nil || cn.Widget == nil {
			t.Fatalf("no live widget for the dropped %s", typ)
		}
	}
}

func sectionTitles(secs []PaletteSection) []string {
	out := make([]string, len(secs))
	for i, s := range secs {
		out[i] = s.Title
	}
	return out
}

func sectionContains(sec PaletteSection, typ string) bool {
	for _, e := range sec.Entries {
		if e.Type == typ {
			return true
		}
	}
	return false
}

func lookupEntry(secs []PaletteSection, typ string) *PaletteEntry {
	for _, sec := range secs {
		for i := range sec.Entries {
			if sec.Entries[i].Type == typ {
				return &sec.Entries[i]
			}
		}
	}
	return nil
}
