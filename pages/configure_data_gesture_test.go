package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// gestureFunctionColumnsFixture builds the wizard on a Tree bound to a
// Function Call source with two columns already authored, advanced to the
// Columns step — the same shape the shot harness stages, built here from the
// app's own constructors so product-behaviour tests run without the shots
// tag.
func gestureFunctionColumnsFixture() *ConfigureData {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid", Props: map[string]interface{}{
		"Columns": []interface{}{
			map[string]interface{}{"Field": "Variant", "Title": "Variant"},
			map[string]interface{}{"Field": "Text", "Title": "Text", "CellType": "TextInput"},
		},
	}})
	doc.Datasets = []models.Dataset{{
		Name:       "grid",
		Target:     "grid",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "VariantMatrixSource"},
	}}
	ct := NewConfigureData()
	ct.Configure("grid", bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"tickets", "users"} },
		columnsFor: func(string) []string { return nil },
		template:   func() (ids, labels []string) { return nil, nil },
		functionSources: func() []models.FuncSource {
			return []models.FuncSource{{Recv: "Variants", Name: "VariantMatrixSource"}}
		},
		funcColumns: func(recv, name string) []funcColumn {
			return []funcColumn{
				{Name: "Variant", Field: "Variant"},
				{Name: "Text", Field: "Text", CellType: "TextInput"},
				{Name: "Start icon", Field: "IconName", CellType: "TextInput"},
				{Name: "Full width", Field: "FullWidth", CellType: "Checkbox"},
				{Name: "Icon above", Field: "IconAbove", CellType: "Checkbox"},
			}
		},
		kind:   bindRows,
		commit: func() {},
	})
	ct.showStep("Bind")
	return ct
}

// gestureFunctionColumnsDialog wraps the fixture in the modal Dialog shape
// the wizard's drag gestures execute in.
func gestureFunctionColumnsDialog(host core.Widget, screenW, screenH int) (*ConfigureData, *dialogs.Dialog) {
	ct := gestureFunctionColumnsFixture()
	modal := dialogs.NewDialog("configure-data")
	modal.Title = "Configure data — grid"
	modal.MaxWidthVariant = dialogs.DialogMaxWidthMD
	modal.FullWidth = true
	modal.SetContent(ct)
	modal.SetParent(host)

	closeBtn := inputs.NewButton("configure-close", "")
	closeBtn.SetVariant(theme.ButtonIcon)
	closeBtn.SetFlat(true)
	closeBtn.SetIconName(theme.IconClose)
	closeBtn.SubscribeClicked(func() { modal.Close() })
	modal.AddHeaderAction(closeBtn)

	modal.Show(screenW, screenH)
	return ct, modal
}

// includeTick returns the tick widget on the Columns row for field. The ticks
// are the Tree's own EditBool cells, so they hang off the Tree's rendered
// children rather than the widget tree core.FindByID walks.
func includeTick(t *testing.T, ct *ConfigureData, field string) *inputs.Checkbox {
	t.Helper()
	vis := ct.colsTree.VisibleNodes()
	i := -1
	for j, n := range vis {
		if ct.rowField(n, n.Label) == field {
			i = j
			break
		}
	}
	if i < 0 {
		t.Fatalf("no row for field %q on the Columns list", field)
	}
	cy, ok := ct.colsTree.RowCenterY(i)
	if !ok {
		t.Fatalf("row %q has no laid-out center", field)
	}
	// The tick is the Checkbox the Tree renders for the row's used cell; it
	// sits in column 0, whose X span starts at the tree's left edge.
	x0, w0 := ct.colsTree.Bounds().X, ct.colsTree.ColumnWidths()[0]
	for _, child := range ct.colsTree.Children() {
		cb, isCB := child.(*inputs.Checkbox)
		if !isCB {
			continue
		}
		b := cb.Bounds()
		if b.Y <= cy && cy < b.Y+b.H && b.X >= x0 && b.X < x0+w0 {
			return cb
		}
	}
	t.Fatalf("no include tick for field %q on the Columns list", field)
	return nil
}

// tickField clicks the include tick on the Columns row for field, through the
// real dispatcher. Including a field is the Columns step's primary action.
func (g *gestureHarness) tickField(t *testing.T, ct *ConfigureData, field string) {
	t.Helper()
	cb := includeTick(t, ct, field)
	r, ok := cb.OptionRect(0)
	if !ok {
		r = cb.Bounds()
	}
	if r.W == 0 || r.H == 0 {
		t.Fatalf("include tick for %q has no laid-out rect", field)
	}
	g.click(render.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
}

// TestConfigureDataWizardTick_RealLoop reproduces the user-visible gesture end
// to end: the wizard open as a modal Dialog (the openBindingWizard shape), and
// a click on an unused field's tick driven through the REAL per-frame loop —
// MainWindow.UpdateRoot → DispatchFrame → dispatcher — with scripted input.
// Controller-level tests passed while the live app still failed for the drag
// this replaced, so the primary gesture keeps a test that IS the live app,
// minus the physical mouse.
func TestConfigureDataWizardTick_RealLoop(t *testing.T) {
	host := core.NewBaseWidget("approot")
	g := newGestureHarness(t, host, 1400, 900)

	ct, modal := gestureFunctionColumnsDialog(host, 1400, 900)
	defer modal.Close()

	cols := ct.colsTree
	if cols == nil {
		t.Fatal("wizard fixture has no columns list")
	}
	// One list: the two authored columns and the source's unused fields alike.
	if cols.RowIndexByLabel("Start icon") < 0 {
		t.Fatalf("columns list does not offer the unused 'Start icon' field; rows=%d",
			len(cols.Root().Children))
	}
	g.tickField(t, ct, "IconName")

	got := columnFields(ct.cx.doc(), "grid")
	want := []string{"Variant", "Text", "IconName"}
	if !equalStrs(got, want) {
		t.Errorf("after ticking 'Start icon': columns = %v, want %v\ndnd trace:\n  %s",
			got, want, strings.Join(g.trace, "\n  "))
	}
}

// TestConfigureDataWizardJourney_SourceReclickThenTick replays the exact
// journey the live GLIMMER_DND_TRACE captured: the wizard opens on the
// SOURCE step over a Tree already bound to a function source, the user
// clicks the ALREADY-selected Function Call card, clicks Continue, and then
// includes a field. Before the fixes, the radio re-click DESELECTED
// (SelectableList's exclusive-toggle clear), Changed fired with Index -1,
// applySourceKind's default branch read that as Standalone and DELETED the
// dataset — so the Columns step arrived with nothing to configure.
func TestConfigureDataWizardJourney_SourceReclickThenTick(t *testing.T) {
	host := core.NewBaseWidget("approot")
	g := newGestureHarness(t, host, 1400, 900)

	ct := gestureFunctionColumnsFixture()
	ct.stepper.SetActiveStep(0)
	modal := configureDataModal(ct, host, 1400, 900)
	defer modal.Close()

	// Mirror openBindingWizard's live relayout-on-commit (guarded Hide/Show).
	ct.cx.commit = func() {
		modal.Close()
		modal.Show(1400, 900)
	}

	if testSourceKind(ct) == nil || testSourceKind(ct).SelectedIndex != srcKindFunction {
		t.Fatalf("fixture should open with the Function kind selected, got %v", testSourceKind(ct))
	}

	// Click the already-selected Function Call card (title band, above the
	// embedded function picker).
	r, ok := testSourceKind(ct).OptionRect(srcKindFunction)
	if !ok {
		t.Fatal("Function card has no option rect")
	}
	g.click(render.Point{X: r.X + 16, Y: r.Y + 14})

	if testSourceKind(ct).SelectedIndex != srcKindFunction {
		t.Fatalf("radio re-click deselected the source kind (index %d) — radios must keep their selection", testSourceKind(ct).SelectedIndex)
	}
	if ds := ct.dataset(); ds == nil || ds.SourceFunc == nil {
		t.Fatalf("dataset destroyed by re-clicking the selected source kind (the live failure): %+v", ds)
	}

	// Continue → Filter → Bind.
	next, ok := core.FindByID(ct, "SourceNext").(*inputs.Button)
	if !ok {
		t.Fatal("SourceNext button missing")
	}
	nb := next.Bounds()
	g.click(render.Point{X: nb.X + nb.W/2, Y: nb.Y + nb.H/2})
	fnext, ok := core.FindByID(ct, "FilterNext").(*inputs.Button)
	if !ok {
		t.Fatal("FilterNext button missing")
	}
	fb := fnext.Bounds()
	g.click(render.Point{X: fb.X + fb.W/2, Y: fb.Y + fb.H/2})

	if ct.colsTree.RowIndexByLabel("Start icon") < 0 {
		t.Fatalf("Columns step arrived with nothing to pick — the dataset must have lost its function source\ndnd trace:\n  %s",
			strings.Join(g.trace, "\n  "))
	}

	// The user's gesture: include a field from the Columns list.
	g.tickField(t, ct, "IconName")

	got := columnFields(ct.cx.doc(), "grid")
	want := []string{"Variant", "Text", "IconName"}
	if !equalStrs(got, want) {
		t.Errorf("after the journey tick: columns = %v, want %v\ndnd trace:\n  %s",
			got, want, strings.Join(g.trace, "\n  "))
	}
}

// TestConfigureDataDesignerJourney_GearToTick is the FULL-STACK replay: a
// real Designer, a doc parsed (goread) from a really-emitted (gowrite)
// variants.glimmer.go with a bound function-source Tree, the REAL
// openBindingWizard entry (the gear path — modal, relayout hooks, OnUpdate
// pump, funcColumns scanned from the actual garnish/widgets sources), then
// scripted mouse frames: Continue to the Columns step and tick the "Variant"
// field. Every layer between the user's mouse and the doc is the production
// one.
func TestConfigureDataDesignerJourney_GearToTick(t *testing.T) {
	d := newTestDesigner(t)
	g := newGestureHarness(t, d, 1400, 900)

	doc0 := models.New()
	doc0.AddChild("root", models.NodeJSON{Type: "Tree", ID: "Tree1"})
	doc0.Datasets = []models.Dataset{{
		Name:       "Tree1",
		Target:     "Tree1",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "VariantMatrixSource"},
	}}
	src, err := gowrite.EmitFile(d.registry, doc0, "cards", "Variants")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	doc, err := goread.ParseSource("variants.glimmer.go", src, d.registry)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	d.canvas = widgets.NewCanvas(d.registry, doc, func(string) {}, func() {})
	// Point the canvas at a copy of the real Variants card files so
	// funcSourceColumns scans the actual Variants.VariantMatrixSourceColumns
	// declaration. A copy, not the cards dir itself: opening the wizard
	// registers every value function its directory declares process-wide
	// (datasetio.RegisterFunc is never withdrawn), and registering the whole
	// cards package would leave string functions behind for every later test,
	// and later -count iteration, to find.
	cardsDir := t.TempDir()
	for _, name := range []string{"variants.go", "variants.glimmer.go"} {
		body, err := os.ReadFile(filepath.Join("..", "cards", name))
		if err != nil {
			t.Fatalf("read cards/%s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(cardsDir, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d.canvas.Path = filepath.Join(cardsDir, "variants.glimmer.go")

	d.openBindingWizard("Tree1")

	modal := dispatch.Captured()
	if modal == nil {
		t.Fatal("openBindingWizard did not show a capturing modal")
	}
	cols, _ := core.FindByID(modal, "Tree8").(*inputs.Tree)
	next, _ := core.FindByID(modal, "SourceNext").(*inputs.Button)
	wiz := findConfigureDataIn(modal)
	if cols == nil || next == nil || wiz == nil {
		t.Fatal("wizard widgets missing from the shown modal")
	}

	nb := next.Bounds()
	g.click(render.Point{X: nb.X + nb.W/2, Y: nb.Y + nb.H/2})

	fnext, _ := core.FindByID(modal, "FilterNext").(*inputs.Button)
	if fnext == nil {
		t.Fatal("FilterNext button missing from the shown modal")
	}
	fb := fnext.Bounds()
	g.click(render.Point{X: fb.X + fb.W/2, Y: fb.Y + fb.H/2})

	if cols.RowIndexByLabel("Variant") < 0 {
		t.Fatalf("Columns list missing 'Variant' — funcColumns scan of ../cards failed? visible=%d",
			len(cols.VisibleNodes()))
	}
	g.tickField(t, wiz, "Variant")

	got := columnFields(doc, "Tree1")
	want := []string{"Variant"}
	if !equalStrs(got, want) {
		t.Errorf("full Designer journey tick: columns = %v, want %v\ndnd trace:\n  %s",
			got, want, strings.Join(g.trace, "\n  "))
	}
}

// findConfigureDataIn returns the wizard inside a shown modal.
func findConfigureDataIn(w core.Widget) *ConfigureData {
	if ct, ok := w.(*ConfigureData); ok {
		return ct
	}
	for _, ch := range w.Children() {
		if ct := findConfigureDataIn(ch); ct != nil {
			return ct
		}
	}
	return nil
}

// findTreeIn returns the first inputs.Tree in w's subtree (for locating a
// ComboBox popup's option list).
func findTreeIn(w core.Widget) *inputs.Tree {
	if t, ok := w.(*inputs.Tree); ok {
		return t
	}
	for _, ch := range w.Children() {
		if t := findTreeIn(ch); t != nil {
			return t
		}
	}
	return nil
}

// TestConfigureDataWizardJourney_BindFromScratchThenTick replays the state
// the user's variants.glimmer.go is actually in: the Tree has NO persisted
// binding (the radio-deselect bug destroyed it and the doc was saved), so
// the wizard opens UNBOUND on the Source step. The full journey, all real
// clicks through the dispatcher: click the Function Call card, open the
// embedded function combo, pick FieldsSource from its popup, Continue, then
// include the "Show" field.
func TestConfigureDataWizardJourney_BindFromScratchThenTick(t *testing.T) {
	host := core.NewBaseWidget("approot")
	g := newGestureHarness(t, host, 1400, 900)

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "Tree1"})
	committed := 0
	cx := testBindingContext(doc, "Tree1", bindRows, &committed)
	cx.functionSources = func() []models.FuncSource {
		return []models.FuncSource{{Recv: "Variants", Name: "FieldsSource"}, {Recv: "Variants", Name: "StyleSource"}}
	}
	cx.funcColumns = func(recv, name string) []funcColumn {
		if name != "FieldsSource" {
			return nil
		}
		return []funcColumn{
			{Name: "Show", Field: "Show"},
			{Name: "Field", Field: "Field"},
			{Name: "Value", Field: "Value"},
		}
	}
	ct := NewConfigureData()
	ct.Configure("Tree1", cx)
	modal := configureDataModal(ct, host, 1400, 900)
	defer modal.Close()
	ct.cx.commit = func() {
		modal.Close()
		modal.Show(1400, 900)
	}

	if testSourceKind(ct).SelectedIndex == srcKindFunction {
		t.Fatal("fixture must start UNBOUND (not on the Function kind)")
	}

	// 1. Click the Function Call card.
	r, ok := testSourceKind(ct).OptionRect(srcKindFunction)
	if !ok {
		t.Fatal("Function card has no option rect")
	}
	g.click(render.Point{X: r.X + 16, Y: r.Y + 14})
	if testSourceKind(ct).SelectedIndex != srcKindFunction {
		t.Fatalf("clicking the Function card did not select it (index %d)", testSourceKind(ct).SelectedIndex)
	}

	// 2. Open the embedded function combo and pick FieldsSource from its popup.
	trig := testSourceFunc(ct).Trigger().Bounds()
	g.click(render.Point{X: trig.X + trig.W/2, Y: trig.Y + trig.H/2})
	if !testSourceFunc(ct).Expanded() {
		t.Fatal("clicking the function combo trigger did not open its popup")
	}
	popTree := findTreeIn(testSourceFunc(ct).Popup())
	if popTree == nil {
		t.Fatal("function combo popup has no option list")
	}
	oy, ok := popTree.RowCenterY(popTree.RowIndexByLabel("FieldsSource"))
	if !ok {
		t.Fatal("FieldsSource option not laid out in the combo popup")
	}
	g.click(render.Point{X: popTree.Bounds().X + 40, Y: oy})

	ds := ct.dataset()
	if ds == nil || ds.SourceFunc == nil || ds.SourceFunc.Name != "FieldsSource" {
		t.Fatalf("picking FieldsSource did not bind the dataset: %+v", ds)
	}

	// 3. Continue → Filter → Bind.
	next, ok := core.FindByID(ct, "SourceNext").(*inputs.Button)
	if !ok {
		t.Fatal("SourceNext button missing")
	}
	nb := next.Bounds()
	g.click(render.Point{X: nb.X + nb.W/2, Y: nb.Y + nb.H/2})
	fnext, ok := core.FindByID(ct, "FilterNext").(*inputs.Button)
	if !ok {
		t.Fatal("FilterNext button missing")
	}
	fb := fnext.Bounds()
	g.click(render.Point{X: fb.X + fb.W/2, Y: fb.Y + fb.H/2})

	if ct.colsTree.RowIndexByLabel("Show") < 0 {
		t.Fatalf("Columns step offers no fields after binding from scratch\ndnd trace:\n  %s",
			strings.Join(g.trace, "\n  "))
	}

	// 4. Include "Show" — the first column of a fresh binding.
	g.tickField(t, ct, "Show")

	got := columnFields(ct.cx.doc(), "Tree1")
	want := []string{"Show"}
	if !equalStrs(got, want) {
		t.Errorf("after binding from scratch and ticking: columns = %v, want %v\ndnd trace:\n  %s",
			got, want, strings.Join(g.trace, "\n  "))
	}
}

// TestConfigureDataFunctionSource_KeylessSchemaStillPicks is the regression
// for the live "the row does nothing": the real FieldsSourceColumns literal
// declared Titles but no Field keys, so every row mapped to "" and the edit
// was refused. A keyless (positional) schema must key rows by Name —
// listable, includable (Title-only authored column, still rendered
// positionally), and removable.
func TestConfigureDataFunctionSource_KeylessSchemaStillPicks(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.Datasets = []models.Dataset{{
		Name:       "grid",
		Target:     "grid",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "FieldsSource"},
	}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.funcColumns = func(recv, name string) []funcColumn {
		return []funcColumn{
			{Name: "Show"}, // no Field — positional source
			{Name: "Value"},
		}
	}
	ct := NewConfigureData()
	ct.Configure("grid", cx)

	rows := ct.colsTree.Root().Children
	if len(rows) != 2 {
		t.Fatalf("columns list rows = %d, want 2", len(rows))
	}
	// The row must carry its Name as the field identity; keyed by "" the tick
	// would edit nothing — the live bug.
	if got := ct.rowField(rows[0], rows[0].Label); got != "Show" {
		t.Fatalf("keyless row keyed %q, want its Name %q", got, "Show")
	}

	ct.toggleField("Show", true)
	maps := colMaps(doc.FindByID("grid"))
	if len(maps) != 1 {
		t.Fatalf("including the field did not author a column: %v", maps)
	}
	if got := entryString(maps, 0, "Title"); got != "Show" {
		t.Fatalf("authored Title = %q, want Show", got)
	}
	if f := entryString(maps, 0, "Field"); f != "" {
		t.Fatalf("keyless schema must author a positional (Field-less) column, got Field=%q", f)
	}
	if ctype := entryString(maps, 0, "CellType"); ctype != "" {
		t.Fatalf("no CellType should be authored, got %q", ctype)
	}
	if !ct.fieldIncluded("Show") {
		t.Fatal("keyless field not reported as included after being ticked")
	}

	ct.toggleField("Show", false)
	if maps := colMaps(doc.FindByID("grid")); len(maps) != 0 {
		t.Fatalf("unticking did not remove the Title-keyed column: %v", maps)
	}
}

// TestApplySourceKind_NeverDestroysExistingBinding pins the two state guards:
// re-affirming the Function kind while the combo has no valid pick keeps the
// existing SourceFunc, and an out-of-range kind index (nothing selected) is a
// no-op.
func TestApplySourceKind_NeverDestroysExistingBinding(t *testing.T) {
	ct, doc := funcSourceCx(t)
	testSourceFunc(ct).Selected = -1 // unsynced combo over a live binding

	ct.applySourceKind(srcKindFunction)
	if ds := datasetForTarget(doc, "grid"); ds == nil || ds.SourceFunc == nil {
		t.Fatalf("Function-kind re-apply with no combo pick destroyed the binding: %+v", ds)
	}
	ct.applySourceKind(-1)
	if ds := datasetForTarget(doc, "grid"); ds == nil || ds.SourceFunc == nil {
		t.Fatalf("kind index -1 (nothing selected) destroyed the binding: %+v", ds)
	}
}

// TestConfigure_SyncsComboToStoredFunc: when the in-scope scan misses the
// dataset's bound function, Configure appends it to the combo options (the
// same treatment the table combo gives the current table) so the combo never
// sits unselected over a live binding.
func TestConfigure_SyncsComboToStoredFunc(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.Datasets = []models.Dataset{{
		Name:       "grid",
		Target:     "grid",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "VariantMatrixSource"},
	}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	// The scan only finds a DIFFERENT function — the stored one is missing.
	cx.functionSources = func() []models.FuncSource {
		return []models.FuncSource{{Recv: "Variants", Name: "StyleSource"}}
	}
	ct := NewConfigureData()
	ct.Configure("grid", cx)

	if testSourceFunc(ct).Selected < 0 {
		t.Fatalf("combo unselected over a live binding: Selected=%d, options must include the stored func", testSourceFunc(ct).Selected)
	}
	if got := ct.funcSources[testSourceFunc(ct).Selected]; got.Name != "VariantMatrixSource" {
		t.Fatalf("combo selection = %+v, want the stored VariantMatrixSource", got)
	}
}

// TestConfigureDataWizardDrag_GripReorder_RealLoop drags a Columns row BY ITS
// GRIP GUTTER (the ⠿ affordance the user actually grabs) to reorder within
// the tree, through the real loop.
func TestConfigureDataWizardDrag_GripReorder_RealLoop(t *testing.T) {
	host := core.NewBaseWidget("approot")
	g := newGestureHarness(t, host, 1400, 900)

	ct, modal := gestureFunctionColumnsDialog(host, 1400, 900)
	defer modal.Close()

	cols := ct.colsTree
	vy, ok := cols.RowCenterY(cols.RowIndexByLabel("Variant"))
	if !ok {
		t.Fatal("cols row 'Variant' has no laid-out center")
	}
	ty, ok := cols.RowCenterY(cols.RowIndexByLabel("Text"))
	if !ok {
		t.Fatal("cols row 'Text' has no laid-out center")
	}
	// Grab TEXT's grip and drop it on the upper half of Variant — the slot
	// opens before the first row and holds (deterministic under the live
	// gap preview) → Text moves to the front.
	from := render.Point{X: cols.Bounds().X + 10, Y: ty}
	to := render.Point{X: cols.Bounds().X + 10, Y: vy - 6}

	g.drag(from, to, 6)

	got := columnFields(ct.cx.doc(), "grid")
	want := []string{"Text", "Variant"}
	if !equalStrs(got, want) {
		t.Errorf("after grip reorder: columns = %v, want %v\ndnd trace:\n  %s",
			got, want, strings.Join(g.trace, "\n  "))
	}
}

// TestConfigureDataWizardTick_RemoveThenAddToEmpty_RealLoop walks the whole
// user story: untick both columns, leaving the target with NONE, then include
// one again — the wizard's starting state for a fresh binding. Every field
// stays on the list throughout, so there is no state where the user has
// nothing left to click.
func TestConfigureDataWizardTick_RemoveThenAddToEmpty_RealLoop(t *testing.T) {
	host := core.NewBaseWidget("approot")
	g := newGestureHarness(t, host, 1400, 900)

	ct, modal := gestureFunctionColumnsDialog(host, 1400, 900)
	defer modal.Close()
	// Each tick rebuilds the list, so the rows the next click aims at are new
	// widgets — mirror openBindingWizard's relayout-on-commit that positions
	// them. Without it the second click would aim at a stale layout.
	ct.cx.commit = func() {
		modal.Close()
		modal.Show(1400, 900)
	}

	g.tickField(t, ct, "Text")
	g.tickField(t, ct, "Variant")
	if got := columnFields(ct.cx.doc(), "grid"); len(got) != 0 {
		t.Fatalf("after unticking both columns: columns = %v, want none\ndnd trace:\n  %s",
			got, strings.Join(g.trace, "\n  "))
	}
	if n := len(ct.colsTree.Root().Children); n != 5 {
		t.Fatalf("unticking removed rows from the list: %d rows, want all 5 fields still offered", n)
	}

	g.tickField(t, ct, "Variant")

	got := columnFields(ct.cx.doc(), "grid")
	want := []string{"Variant"}
	if !equalStrs(got, want) {
		t.Errorf("re-including a field from an empty binding: columns = %v, want %v\ndnd trace:\n  %s",
			got, want, strings.Join(g.trace, "\n  "))
	}
}
