package cards

import (
	"os"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/windowconfig"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

func mainWidgetRootNode() *models.NodeJSON {
	return &models.NodeJSON{Type: "MainWidget", ID: "main", Props: map[string]interface{}{}}
}

func mainPageRootNode() *models.NodeJSON {
	return &models.NodeJSON{Type: "MainPage", ID: "mainPage", Props: map[string]interface{}{}}
}

// TestRefreshVariantCombo_MainWidgetRootShowsLayouts pins the user's core
// complaint: a MainWidget document root (a root stand-in with no catalog
// variants of its own) must still offer the six app-level layouts in the
// persistent Variant combo — previously refreshVariantCombo hid it because
// the glimmer catalog knows no "MainWidget" base.
func TestRefreshVariantCombo_MainWidgetRootShowsLayouts(t *testing.T) {
	in := NewInspector()
	in.SetSelection(mainWidgetRootNode())
	in.SetRootSelected(true)

	if in.variantCombo == nil {
		t.Fatal("inspector has no variant combo")
	}
	if !in.variantCombo.Base().IsVisible() {
		t.Fatal("Variant combo should be visible for the MainWidget root")
	}
	layouts := models.MainWidgetLayouts()
	if got := len(in.variantCombo.Options()); got != len(layouts) {
		t.Fatalf("combo options = %d, want one per layout (%d)", got, len(layouts))
	}
	for i, l := range layouts {
		if in.variantCombo.Options()[i] != l.Label {
			t.Errorf("option %d = %q, want %q", i, in.variantCombo.Options()[i], l.Label)
		}
	}

	// A non-root MainWidget-typed node keeps the combo hidden (no dead
	// control where no re-skin can run).
	in.SetSelection(mainWidgetRootNode())
	in.SetRootSelected(false)
	if in.variantCombo.Base().IsVisible() {
		t.Error("combo should hide for a non-root MainWidget node")
	}
}

// TestRefreshVariantCombo_MainPageRootShowsLayouts pins the dogfood
// counterpart: garnish's own MainPage root offers the same six app-level
// layouts (its chrome re-skins through the same host hook), so the combo
// must not hide just because the root type isn't MainWidget.
func TestRefreshVariantCombo_MainPageRootShowsLayouts(t *testing.T) {
	in := NewInspector()
	in.SetSelection(mainPageRootNode())
	in.SetRootSelected(true)

	if in.variantCombo == nil {
		t.Fatal("inspector has no variant combo")
	}
	if !in.variantCombo.Base().IsVisible() {
		t.Fatal("Variant combo should be visible for the MainPage root")
	}
	layouts := models.MainWidgetLayouts()
	if got := len(in.variantCombo.Options()); got != len(layouts) {
		t.Fatalf("combo options = %d, want one per layout (%d)", got, len(layouts))
	}

	// A non-root MainPage-typed node keeps the combo hidden.
	in.SetSelection(mainPageRootNode())
	in.SetRootSelected(false)
	if in.variantCombo.Base().IsVisible() {
		t.Error("combo should hide for a non-root MainPage node")
	}
}

// TestSelectLayoutVariant_RecordsAndForwards pins the pick path: the kind
// is recorded for pre-selection, then forwarded to the host hook (which
// owns undo/rebuild, so no second commit fires here). Unknown kinds are
// refused; a missing hook still commits through fireChange.
func TestSelectLayoutVariant_RecordsAndForwards(t *testing.T) {
	in := NewInspector()
	node := mainWidgetRootNode()
	in.SetSelection(node)
	in.SetRootSelected(true)

	var picked []string
	in.SetOnLayoutVariant(func(kind string) { picked = append(picked, kind) })
	in.selectLayoutVariant("sidebar")
	if node.Props["Shell"] != "sidebar" {
		t.Errorf("Props[Shell] = %v, want sidebar", node.Props["Shell"])
	}
	if len(picked) != 1 || picked[0] != "sidebar" {
		t.Errorf("forwarded kinds = %v, want exactly [sidebar]", picked)
	}

	in.selectLayoutVariant("nope")
	if node.Props["Shell"] != "sidebar" {
		t.Errorf("unknown kind overwrote the record: %v", node.Props["Shell"])
	}
	if len(picked) != 1 {
		t.Errorf("unknown kind forwarded: %v", picked)
	}

	in.SetOnLayoutVariant(nil)
	committed := false
	in.SetOnChange(func() { committed = true })
	in.selectLayoutVariant("top-bar")
	if node.Props["Shell"] != "top-bar" {
		t.Errorf("Props[Shell] = %v, want top-bar", node.Props["Shell"])
	}
	if !committed {
		t.Error("hookless pick should still commit")
	}
}

// TestInspector_CurrentLayoutKind pins pre-selection: the recorded Shell
// wins (normalized onto the AppShell variant name), otherwise the chrome
// decides, otherwise the rail.
func TestInspector_CurrentLayoutKind(t *testing.T) {
	in := NewInspector()
	node := mainWidgetRootNode()
	node.Props["Shell"] = "drawer"
	in.SetSelection(node)
	if got := in.currentLayoutKind(); got != "Drawer" {
		t.Errorf("recorded legacy layout = %q, want the variant name Drawer", got)
	}
	delete(node.Props, "Shell")
	in.SetSelection(node)
	if got := in.currentLayoutKind(); got != "Rail" {
		t.Errorf("bare root layout = %q, want %q", got, models.LayoutRailName())
	}
	in.SetSelection(nil)
	if got := in.currentLayoutKind(); got != "Rail" {
		t.Errorf("nil selection layout = %q, want %q", got, models.LayoutRailName())
	}
}

// TestRefreshLayoutVariantCombo_PreselectsLegacyKind pins the combo
// pre-selection over a recorded legacy kebab-case Shell: currentLayoutKind
// normalizes it onto the variant name, so the option carrying that value is
// the one selected.
func TestRefreshLayoutVariantCombo_PreselectsLegacyKind(t *testing.T) {
	in := NewInspector()
	node := mainWidgetRootNode()
	node.Props["Shell"] = "sidebar"
	in.SetSelection(node)
	in.SetRootSelected(true)

	in.refreshLayoutVariantCombo()
	layouts := models.MainWidgetLayouts()
	want := -1
	for i, l := range layouts {
		if l.Kind == "Sidebar" {
			want = i
		}
	}
	if want < 0 {
		t.Fatalf("layouts offer no Sidebar option: %+v", layouts)
	}
	if in.variantCombo == nil {
		t.Fatal("inspector has no variant combo")
	}
	if in.variantCombo.Selected != want {
		t.Errorf("combo Selected = %d, want %d (the Sidebar option)", in.variantCombo.Selected, want)
	}
}

// TestWindowRows_SurfaceProjectChoice pins the Window rows in the Fields
// table: a MainWidget root with a project directory surfaces width,
// height, and fullscreen seeded from configs/window.json; without a
// directory (or off the root) there are no rows.
func TestWindowRows_SurfaceProjectChoice(t *testing.T) {
	dir := t.TempDir()
	want := windowconfig.WindowConfig{Width: 1600, Height: 900, Fullscreen: true}
	if err := windowconfig.Save(dir, want); err != nil {
		t.Fatal(err)
	}

	in := NewInspector()
	in.SetSelection(mainWidgetRootNode())
	in.SetRootSelected(true)
	in.WindowDir = dir
	rows := in.windowRows()
	if len(rows) != 4 {
		t.Fatalf("window rows = %d, want header + 3 fields", len(rows))
	}
	if rows[0].Kind != inputs.PropertySection {
		t.Errorf("first window row kind = %v, want the Window section", rows[0].Kind)
	}
	keys := map[string]bool{}
	for _, r := range rows[1:] {
		keys[string(r.Key)] = true
	}
	for _, k := range []string{"window:width", "window:height", "window:fullscreen"} {
		if !keys[k] {
			t.Errorf("window rows missing %q", k)
		}
	}

	in.WindowDir = ""
	if rows := in.windowRows(); len(rows) != 0 {
		t.Errorf("no project dir should yield no rows, got %d", len(rows))
	}

	in.WindowDir = dir
	in.SetRootSelected(false)
	if rows := in.windowRows(); len(rows) != 0 {
		t.Errorf("non-root selection should yield no rows, got %d", len(rows))
	}
}

// TestInspector_FreshShellHidesEmptySlots pins the declared shell: a Button
// selection (a non-convertible type) keeps the container-type combo hidden and
// the custom-fields slot padding-free, so the empty slot measures no height
// and leaves no band under the header.
func TestInspector_FreshShellHidesEmptySlots(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Button", ID: "Button1", Props: map[string]interface{}{"VariantName": "Filled"}})
	in.Measure(render.Constraints{MaxW: 320, MaxH: 800})
	in.Layout(render.Rect{W: 320, H: 800})

	cmb, ok := core.FindByID(in, "ip-header-convert").(*inputs.ComboBox)
	if !ok {
		t.Fatal("ip-header-convert absent from the inspector shell")
	}
	if cmb.Base().IsVisible() {
		t.Error("ip-header-convert should be hidden for a Button selection")
	}
	cf, ok := core.FindByID(in, "custom-fields").(*inputs.Container)
	if !ok {
		t.Fatal("custom-fields absent from the inspector shell")
	}
	if pad := cf.EffectivePadding(); pad != (render.Box{}) {
		t.Errorf("custom-fields padding = %+v, want zero", pad)
	}
	if h := cf.Measure(render.Constraints{MaxW: 320, MaxH: 800}).H; h != 0 {
		t.Errorf("custom-fields measured height = %d, want 0", h)
	}
}

// TestWindowRows_CommitPersists pins the write path: editing a Window cell
// saves window.json (the doc itself is untouched — the choice is project
// configuration, not a widget prop).
func TestWindowRows_CommitPersists(t *testing.T) {
	dir := t.TempDir()
	in := NewInspector()
	in.SetSelection(mainWidgetRootNode())
	in.SetRootSelected(true)
	in.WindowDir = dir

	rows := in.windowRows()
	if len(rows) != 4 {
		t.Fatalf("window rows = %d, want header + 3 fields", len(rows))
	}
	if rows[1].Key != "window:width" {
		t.Fatalf("second window row = %q, want window:width", rows[1].Key)
	}
	in.OnPropertyEdited(inputs.PropertyEdited{Key: rows[1].Key, Value: 1280})
	if got := windowconfig.Load(dir).Width; got != 1280 {
		t.Errorf("saved width = %d, want 1280", got)
	}
	if _, err := os.Stat(windowconfig.Path(dir)); err != nil {
		t.Errorf("window.json not written: %v", err)
	}
}
