package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// When the selection is a target of a shared static list, the header gear edits
// that list (the dataset's StaticItems) — not the widget's own Options — so
// every subscribed widget follows.
func TestInspector_GearEditsSharedListNotWidgetProps(t *testing.T) {
	ds := &models.Dataset{Name: "kinds", StaticItems: []string{"A", "B"}, Targets: []string{"r"}}
	in := NewInspector()
	in.SetSharedListFor(func(id string) *models.Dataset {
		if id == "r" {
			return ds
		}
		return nil
	})
	// The widget still carries a literal Options array; the gear must ignore it
	// in favour of the shared list.
	in.SetSelection(&models.NodeJSON{
		Type:  "RadioButton",
		ID:    "r",
		Props: map[string]interface{}{"Options": []interface{}{"stale"}},
	})

	if !in.optionsGear.Base().IsVisible() {
		t.Fatal("gear must be visible for a shared-list target")
	}
	in.openOptionsEditor()
	form, ok := in.optionsPopover.Content().(*OptionsForm)
	if !ok {
		t.Fatalf("popover content = %T, want *OptionsForm", in.optionsPopover.Content())
	}
	if form.Rows() != 2 {
		t.Fatalf("form should show the dataset's 2 items (not the widget's 1 Option), got %d", form.Rows())
	}

	// An edit flows to the dataset, leaving the widget's own props untouched.
	form.Collection().Add("C")
	form.Collection().SetLabel(0, "A!")
	if len(ds.StaticItems) != 3 || ds.StaticItems[0] != "A!" || ds.StaticItems[2] != "C" {
		t.Fatalf("gear edit should mutate the shared dataset, got %v", ds.StaticItems)
	}
	if opts, _ := in.node.Props["Options"].([]interface{}); len(opts) != 1 {
		t.Fatalf("widget's own Options must be untouched, got %v", in.node.Props["Options"])
	}
}

// An un-shared radio's option editor offers a "Share this list…" footer that
// invokes the promotion hook with the node id.
func TestInspector_ShareFooterPromotesUnsharedList(t *testing.T) {
	in := NewInspector()
	shared := ""
	in.SetOnShareList(func(id string) { shared = id })
	in.SetSelection(&models.NodeJSON{
		Type:  "RadioButton",
		ID:    "r",
		Props: map[string]interface{}{"Options": []interface{}{"A", "B"}},
	})
	in.openOptionsEditor()
	form := in.optionsPopover.Content().(*OptionsForm)
	btn := findShareButton(form)
	if btn == nil {
		t.Fatal("un-shared list should show a 'Share this list…' footer button")
	}
	btn.TriggerClick()
	if shared != "r" {
		t.Fatalf("share hook got %q, want r", shared)
	}
}

// A widget already bound to a shared list shows a caption, not the share button
// (no promoting an already-shared list).
func TestInspector_SharedListShowsCaptionNotButton(t *testing.T) {
	ds := &models.Dataset{Name: "kinds", StaticItems: []string{"A"}, Targets: []string{"r"}}
	in := NewInspector()
	in.SetOnShareList(func(string) {})
	in.SetSharedListFor(func(id string) *models.Dataset {
		if id == "r" {
			return ds
		}
		return nil
	})
	in.SetSelection(&models.NodeJSON{Type: "RadioButton", ID: "r"})
	in.openOptionsEditor()
	form := in.optionsPopover.Content().(*OptionsForm)
	if findShareButton(form) != nil {
		t.Error("an already-shared list must not offer the 'Share this list…' button")
	}
}

func findShareButton(w core.Widget) *inputs.Button { return findButtonID(w, "ip-share-list") }

func findButtonID(w core.Widget, id string) *inputs.Button {
	if b, ok := w.(*inputs.Button); ok && b.Base().ID() == id {
		return b
	}
	for _, ch := range w.Children() {
		if b := findButtonID(ch, id); b != nil {
			return b
		}
	}
	return nil
}

// An un-shared radio's footer also offers "Bind to data…", which opens the
// configure-data wizard (query-backed options — the tab-strip-matches-a-query
// case).
func TestInspector_FooterOffersBindToData(t *testing.T) {
	in := NewInspector()
	bound := ""
	in.SetOnShareList(func(string) {})
	in.SetOnConfigureData(func(id string) { bound = id })
	in.SetSelection(&models.NodeJSON{
		Type:  "RadioButton",
		ID:    "r",
		Props: map[string]interface{}{"Options": []interface{}{"A"}},
	})
	in.openOptionsEditor()
	form := in.optionsPopover.Content().(*OptionsForm)
	bind := findButtonID(form, "ip-bind-data")
	if bind == nil {
		t.Fatal("footer should offer 'Bind to data…'")
	}
	bind.TriggerClick()
	if bound != "r" {
		t.Fatalf("bind hook got %q, want r", bound)
	}
}

// A ButtonGroup rail has no inline member popover: the gear opens the
// button-group wizard, where the Source step owns the only member list.
func TestInspector_ButtonGroupGearOpensWizard(t *testing.T) {
	in := NewInspector()
	opened := ""
	in.SetOnConfigureData(func(id string) { opened = id })
	in.SetSelection(&models.NodeJSON{
		Type: "ButtonGroup",
		ID:   "rail",
		Props: map[string]interface{}{"members": []interface{}{
			map[string]interface{}{"Label": "Save"},
		}},
	})
	in.openOptionsEditor()
	if opened != "rail" {
		t.Fatalf("ButtonGroup gear should open the wizard, opened=%q", opened)
	}
	if in.optionsPopover != nil {
		t.Error("ButtonGroup gear must not open the inline member popover")
	}
}

// A ButtonGroup rail targeted by a shared static list edits that list in the
// popover — every subscribed widget follows — rather than its own members.
func TestInspector_ButtonGroupSharedListOpensPopover(t *testing.T) {
	ds := &models.Dataset{Name: "kinds", StaticItems: []string{"A", "B"}, Targets: []string{"rail"}}
	in := NewInspector()
	opened := ""
	in.SetOnConfigureData(func(id string) { opened = id })
	in.SetSharedListFor(func(id string) *models.Dataset {
		if id == "rail" {
			return ds
		}
		return nil
	})
	in.SetSelection(&models.NodeJSON{Type: "ButtonGroup", ID: "rail"})
	in.openOptionsEditor()
	if opened != "" {
		t.Fatalf("shared-list rail should edit the list, not the wizard (opened=%q)", opened)
	}
	if in.optionsPopover == nil {
		t.Fatal("shared-list rail should open the list popover")
	}
	form, ok := in.optionsPopover.Content().(*OptionsForm)
	if !ok {
		t.Fatalf("popover content = %T, want *OptionsForm", in.optionsPopover.Content())
	}
	if form.Rows() != 2 {
		t.Fatalf("form should show the dataset's 2 items, got %d", form.Rows())
	}
}

// A radio already bound to a query routes the gear straight to the wizard (no
// static options popover — its labels come from the query).
func TestInspector_QueryBoundRoutesToWizard(t *testing.T) {
	in := NewInspector()
	opened := ""
	in.SetOnConfigureData(func(id string) { opened = id })
	in.SetQueryBound(func(id string) bool { return id == "r" })
	in.SetSelection(&models.NodeJSON{Type: "RadioButton", ID: "r"})

	in.openOptionsEditor()
	if opened != "r" {
		t.Fatalf("query-bound radio should open the wizard, opened=%q", opened)
	}
	if in.optionsPopover != nil {
		t.Error("query-bound radio must not open the static options popover")
	}
}

func TestInspectorToolbarGearOpensWizard(t *testing.T) {
	in := NewInspector()
	opened := ""
	in.SetOnConfigureData(func(id string) { opened = id })
	in.SetSelection(&models.NodeJSON{Type: "Toolbar", ID: "bar"})
	in.openOptionsEditor()
	if opened != "bar" {
		t.Fatalf("Toolbar gear should open the wizard, opened=%q", opened)
	}
	if in.optionsPopover != nil {
		t.Error("Toolbar gear must not open the inline options popover")
	}
}
