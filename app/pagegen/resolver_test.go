package pagegen

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// customerEntities is the data half most layout tests bind against.
func customerEntities() []EntitySpec {
	return []EntitySpec{{
		Kind: EntityTable, Name: "Customers", Fields: []FieldSpec{
			{Name: "id", SQLType: "uuid", PK: true},
			{Name: "name", SQLType: "text"},
			{Name: "email", SQLType: "text"},
			{Name: "tier", SQLType: "enum(free,pro)"},
			{Name: "active", SQLType: "boolean"},
			{Name: "balance", SQLType: "numeric(12,2)"},
		},
	}}
}

// resolveAndEmit runs the whole layout half: resolve, emit, read back, render.
// Every layout test goes through it, because a document that cannot make that
// round trip is not a page whatever its shape looks like in memory.
func resolveAndEmit(t *testing.T, spec PageSpec) (*Page, []Gap, string) {
	t.Helper()
	reg := catalog.New()
	r := NewResolver(reg, spec.Entities)
	page, gaps := r.ResolvePage(spec.Pages[0])
	src, _, err := EmitPage(reg, page, "pages")
	if err != nil {
		t.Fatalf("EmitPage: %v\n--- source ---\n%s", err, src)
	}
	return page, gaps, string(src)
}

func TestResolvePage_FormAndTableRoundTrip(t *testing.T) {
	spec := PageSpec{
		Entities: customerEntities(),
		Pages: []PageLayout{{
			Name: "Customers",
			Root: Block{Primitive: "Page", Children: []Block{
				{Primitive: "Section", Props: map[string]any{"title": "New customer"}, Children: []Block{
					{Primitive: "Form", Entity: "Customers"},
				}},
				{Primitive: "Table", Entity: "Customers", Fields: []string{"name", "email", "tier"}},
			}},
		}},
	}

	page, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	if page.TypeName != "Customers" || page.FileName != "customers.glimmer.go" {
		t.Errorf("page identity = %q / %q", page.TypeName, page.FileName)
	}

	// The form fans the entity out by SQL type — that mapping is the whole
	// point of the composite, so assert the widget per column.
	for _, want := range []string{
		`inputs.NewTextInput("customers-name-input")`,
		`inputs.NewComboBox("customers-tier-input"`,
		`inputs.NewButtonGroup("customers-active-input"`,
		`"Off"`,
		`"On"`,
		`inputs.NewNumberInput("customers-balance-input")`,
		`inputs.NewButton("customers-save-button", "Save")`,
		`inputs.NewTree("customers-table")`,
		`inputs.TreeColumn{Title: "Name"`,
		`inputs.TreeColumn{Title: "Email"`,
		`catalog.ApplyVariant(customers_table, "Tree", "Table")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q", want)
		}
	}
	// The surrogate key is machinery, not content.
	if strings.Contains(src, `"customers-id-input"`) {
		t.Error("the form surfaced the primary key as an input")
	}
	if t.Failed() {
		t.Logf("emitted:\n%s", src)
	}

	// Both data blocks must reach the binder, with their fields in column
	// order — L2-4 has no other route back to the spec.
	if len(page.Bindables) != 2 {
		t.Fatalf("bindables = %d, want the form and the table", len(page.Bindables))
	}
	form, table := page.Bindables[0], page.Bindables[1]
	if form.Scope != BindRecord || form.Entity != "Customers" {
		t.Errorf("form bindable = %+v", form)
	}
	if len(form.FieldTargets) != len(form.Fields) {
		t.Errorf("record bindable must name a target per field: %+v", form)
	}
	if table.Scope != BindRows || strings.Join(table.Fields, ",") != "name,email,tier" {
		t.Errorf("table bindable = %+v", table)
	}
}

func TestResolvePage_DirectWidgetTierIsOpen(t *testing.T) {
	// Nothing here is a composite: these are catalog names, an alias, and a
	// misspelling — the tier that costs layer 1 no vocabulary at all.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Widgets",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Alert", Props: map[string]any{"ShowCloseButton": true}},
			{Primitive: "TextField", Props: map[string]any{"Label": "Search"}}, // alias of TextInput
			{Primitive: "progressbar"}, // case-insensitive
			{Primitive: "Sepatator"},   // misspelt Separator
		}},
	}}}

	_, gaps, src := resolveAndEmit(t, spec)
	for _, want := range []string{
		"inputs.NewNotificationList(", // Alert is retired: one Notice in a Stack list
		"Dismissible = true",          // ShowCloseButton carries over to the Notice
		"inputs.NewTextInput(",
		"inputs.NewProgressBar(",
		"inputs.NewSeparator(",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q", want)
		}
	}
	// A repaired spelling is a decision worth reporting even though it worked.
	if !hasGapWhere(gaps, "Sepatator", GapAmbiguous) {
		t.Errorf("a nearest-spelling match should be reported; gaps = %v", gaps)
	}
	if t.Failed() {
		t.Logf("emitted:\n%s", src)
	}
}

func TestResolvePage_UnknownPrimitiveKeepsChildren(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Dashboard",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "KanbanSwimlane", Children: []Block{
				{Primitive: "Label", Props: map[string]any{"Text": "Still here"}},
			}},
		}},
	}}}

	_, gaps, src := resolveAndEmit(t, spec)
	if !strings.Contains(src, `"Still here"`) {
		t.Errorf("children of an unresolvable block must survive:\n%s", src)
	}
	g, ok := findGap(gaps, "KanbanSwimlane", GapUnknownWidget)
	if !ok {
		t.Fatalf("want an unknown-widget gap, got %v", gaps)
	}
	// The gap is the model rung's prompt: it has to carry the closed set.
	if len(g.Candidates) < 20 {
		t.Errorf("unknown-widget gap should offer the catalog as candidates, got %d", len(g.Candidates))
	}
}

func TestResolvePage_NonContainerChildrenAreHoistedNotDropped(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Hoist",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Label", Props: map[string]any{"Text": "Heading"}, Children: []Block{
				{Primitive: "Button", Props: map[string]any{"Text": "Orphan"}},
			}},
		}},
	}}}

	_, gaps, src := resolveAndEmit(t, spec)
	if !strings.Contains(src, `"Orphan"`) {
		t.Errorf("hoisted child was dropped:\n%s", src)
	}
	if !hasGapWhere(gaps, "Label", GapDropped) {
		t.Errorf("hoisting must be reported; gaps = %v", gaps)
	}
}

func TestResolvePage_UnknownEntityStillRenders(t *testing.T) {
	spec := PageSpec{
		Entities: customerEntities(),
		Pages: []PageLayout{{
			Name: "Orders",
			Root: Block{Primitive: "Page", Children: []Block{
				{Primitive: "Table", Entity: "Orders"},                                  // no such entity
				{Primitive: "Table", Entity: "Customers", Fields: []string{"nickname"}}, // no such field
			}},
		}},
	}

	page, gaps, _ := resolveAndEmit(t, spec)
	if !hasGapKind(gaps, GapUnboundField) {
		t.Fatalf("want unbound-field gaps, got %v", gaps)
	}
	// A table we could not describe is still a table; it just has no columns
	// and never reaches the binder.
	if len(page.Bindables) != 0 {
		t.Errorf("bindables = %+v, want none", page.Bindables)
	}
}

func TestResolvePage_TabsAndDialogAndNav(t *testing.T) {
	spec := PageSpec{
		Entities: customerEntities(),
		Pages: []PageLayout{{
			Name: "Shell",
			Root: Block{Primitive: "Page", Props: map[string]any{"layout": "horizontal"}, Children: []Block{
				{Primitive: "Nav", Props: map[string]any{"items": []string{"Home", "Customers"}}},
				{Primitive: "Tabs", Children: []Block{
					{Primitive: "Section", Props: map[string]any{"title": "Overview"}},
					{Primitive: "Table", Entity: "Customers"},
				}},
				{Primitive: "Dialog", Props: map[string]any{"title": "Confirm"}, Children: []Block{
					{Primitive: "Actions", Props: map[string]any{"actions": []string{"Delete", "Cancel"}}},
				}},
			}},
		}},
	}

	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		"NewHorizontalLayout", // the root honoured the layout hint
		`inputs.NewTabView(`,  // tabs composite
		`AddTab("Overview"`,   // tab labels ride on the parent
		`dialogs.NewDialog(`,  // dialog composite
		`inputs.NewButton("shell-delete-button", "Delete")`,
		`catalog.ApplyVariant(shell_home_nav, "Button", "Nav")`, // nav rail buttons
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

// A variant hint on a tabs block reaches the TabView: composites that
// build their node by hand honour it explicitly (the stepper rail is a
// TabView variant, not a composite).
func TestResolvePage_TabsHonourVariant(t *testing.T) {
	spec := PageSpec{
		Pages: []PageLayout{{
			Name: "Shell",
			Root: Block{Primitive: "Page", Children: []Block{
				{Primitive: "Tabs", Props: map[string]any{"variant": "Stepper"}, Children: []Block{
					{Primitive: "Section", Props: map[string]any{"title": "Spec"}},
					{Primitive: "Section", Props: map[string]any{"title": "Holdout"}},
				}},
			}},
		}},
	}

	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewTabView(`,
		`"TabView", "Stepper"`,
		`AddTab("Spec"`,
		`AddTab("Holdout"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

// A chart block used to be a guaranteed Gap, because the catalog shipped no
// chart. It ships one now, and the composite that still reported "add a chart
// widget to glimmer" was worse than a plain miss: it told a model to go build
// something that already existed, and emitted an empty container in place of
// the plot.
func TestResolvePage_ChartResolvesToTheChartWidget(t *testing.T) {
	spec := PageSpec{
		Entities: []EntitySpec{{Kind: EntitySeries, Name: "Revenue", Fields: []FieldSpec{
			{Name: "recorded_at", SQLType: "timestamptz"},
			{Name: "amount", SQLType: "decimal"},
		}}},
		Pages: []PageLayout{{
			Name: "Revenue",
			Root: Block{Primitive: "Page", Children: []Block{
				{Primitive: "Chart", Entity: "Revenue", Props: map[string]any{"title": "Monthly revenue"}},
			}},
		}},
	}

	page, gaps, src := resolveAndEmit(t, spec)
	if hasGapKind(gaps, GapUnknownWidget) {
		t.Errorf("chart reported as an unknown widget; gaps = %v", gaps)
	}
	if !strings.Contains(src, "charts.NewChart(") {
		t.Errorf("emitted page has no Chart widget\n%s", src)
	}
	if !strings.Contains(src, "Monthly revenue") {
		t.Errorf("the chart's title hint was dropped\n%s", src)
	}

	// A chart consumes rows; without a bindable the data wizard has nothing to
	// attach a query to, and the plot stays empty however it is configured.
	var bound bool
	for _, b := range page.Bindables {
		if b.Entity == "Revenue" && b.Scope == BindRows {
			bound = true
		}
	}
	if !bound {
		t.Errorf("chart produced no rows bindable; got %+v", page.Bindables)
	}
}

func TestResolvePage_IDsAreUniqueAndStable(t *testing.T) {
	spec := PageSpec{
		Entities: customerEntities(),
		Pages: []PageLayout{{
			Name: "Twice",
			Root: Block{Primitive: "Page", Children: []Block{
				{Primitive: "Table", Entity: "Customers"},
				{Primitive: "Table", Entity: "Customers"},
				{Primitive: "Actions"},
				{Primitive: "Actions"},
			}},
		}},
	}

	reg := catalog.New()
	r := NewResolver(reg, spec.Entities)
	first, _ := r.ResolvePage(spec.Pages[0])

	seen := map[string]bool{}
	var walk func(models.NodeJSON)
	walk = func(n models.NodeJSON) {
		if n.ID == "" {
			t.Errorf("node %s has no ID", n.Type)
		}
		if seen[n.ID] {
			t.Errorf("duplicate node ID %q", n.ID)
		}
		seen[n.ID] = true
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(first.Document.Root)

	// Determinism matters more here than anywhere: a re-run that renames nodes
	// would churn the emitted file and break every binding that names one.
	second, _ := NewResolver(catalog.New(), spec.Entities).ResolvePage(spec.Pages[0])
	firstSrc, err := gowriteSource(t, first)
	if err != nil {
		t.Fatal(err)
	}
	secondSrc, err := gowriteSource(t, second)
	if err != nil {
		t.Fatal(err)
	}
	if firstSrc != secondSrc {
		t.Errorf("resolution is not deterministic:\n--- first ---\n%s\n--- second ---\n%s", firstSrc, secondSrc)
	}
}

func gowriteSource(t *testing.T, page *Page) (string, error) {
	t.Helper()
	src, _, err := EmitPage(catalog.New(), page, "pages")
	return string(src), err
}

func hasGapKind(gaps []Gap, kind GapKind) bool {
	for _, g := range gaps {
		if g.Kind == kind {
			return true
		}
	}
	return false
}

// hasGapWhere matches on a Where fragment, since layout gaps carry a path.
func hasGapWhere(gaps []Gap, fragment string, kind GapKind) bool {
	_, ok := findGap(gaps, fragment, kind)
	return ok
}

func findGap(gaps []Gap, fragment string, kind GapKind) (Gap, bool) {
	for _, g := range gaps {
		if g.Kind == kind && strings.Contains(g.Where, fragment) {
			return g, true
		}
	}
	return Gap{}, false
}

// TestShotRoundTrip_* is the screenshot-replica regression set: four
// hand-authored static PageSpecs (no entities, no templates) transcribed from
// glimmer/docs/shots PNGs, asserting the pipeline reproduces the scene
// factories' constructors, variants, and strings with zero gaps. A design
// model reaching for these shapes must land here without dropping content.
func TestShotRoundTrip_ButtonFilled(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Submit",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Button", Props: map[string]any{"id": "submit", "Text": "Submit", "Variant": "Filled"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewButton("submit-2", "Submit")`,
		`catalog.ApplyVariant(submit_2, "Button", "Filled")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

// The same button through the synonyms a design model actually emits:
// "label" for the visible string. applyProps must land it on Text.
func TestShotRoundTrip_ButtonLabelSynonym(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Submit",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Button", Props: map[string]any{"id": "submit", "label": "Submit", "Variant": "Filled"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	if !strings.Contains(src, `inputs.NewButton("submit-2", "Submit")`) {
		t.Errorf("label synonym did not reach the constructor\n%s", src)
	}
}

func TestShotRoundTrip_TextInputWithValue(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Input",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "TextInput", Props: map[string]any{"id": "hello", "Text": "Hello world"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewTextInput("input-hello")`,
		`.SetText("Hello world")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

// The same field through the "value" synonym a design model emits.
func TestShotRoundTrip_TextInputValueSynonym(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Input",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "TextInput", Props: map[string]any{"id": "hello", "value": "Hello world"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	if !strings.Contains(src, `.SetText("Hello world")`) {
		t.Errorf("value synonym did not reach SetText\n%s", src)
	}
}

func TestShotRoundTrip_CardWithActions(t *testing.T) {
	// A real inputs.Card: Headline and Supporting ride the card's own
	// method-backed fields, Elevated applies through catalog.ApplyVariant,
	// and the two buttons share one SetActions row.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "ListDetail",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Card", Props: map[string]any{
				"Headline":   "List + detail",
				"Supporting": "A table of records beside a detail pane showing the selected row.",
				"Variant":    "Elevated",
			}, Children: []Block{
				{Primitive: "Button", Props: map[string]any{"id": "open", "Text": "Open", "Variant": "Filled"}},
				{Primitive: "Button", Props: map[string]any{"id": "details", "Text": "Details", "Variant": "Text"}},
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewCard("list-detail-card")`,
		`catalog.ApplyVariant(list_detail_card, "Card", "Elevated")`,
		`.SetHeadline("List + detail")`,
		`.SetSupporting("A table of records beside a detail pane showing the selected row.")`,
		`inputs.NewButton("list-detail-open", "Open")`,
		`inputs.NewButton("list-detail-details", "Details")`,
		`.SetActions(list_detail_open, list_detail_details)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_DialogForm(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Subscribe",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Dialog", Props: map[string]any{"id": "newsletter", "title": "Subscribe to newsletter"}, Children: []Block{
				{Primitive: "Label", Props: map[string]any{"id": "desc", "Text": "To subscribe, enter your email address here."}},
				{Primitive: "TextInput", Props: map[string]any{"id": "email", "Label": "Email address", "Variant": "Filled"}},
				{Primitive: "Actions", Props: map[string]any{"variant": "Text", "actions": []string{"Cancel", "Subscribe"}}},
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`dialogs.NewDialog("subscribe-newsletter")`,
		`.Title = "Subscribe to newsletter"`,
		`inputs.NewLabel("subscribe-desc", "To subscribe, enter your email address here.")`,
		`inputs.NewTextInput("subscribe-email")`,
		`catalog.ApplyVariant(subscribe_email, "TextInput", "Filled")`,
		`.SetLabel("Email address")`,
		`inputs.NewButton("subscribe-cancel-button", "Cancel")`,
		`catalog.ApplyVariant(subscribe_cancel_button, "Button", "Text")`,
		`inputs.NewButton("subscribe-button", "Subscribe")`,
		`catalog.ApplyVariant(subscribe_button, "Button", "Text")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

// The batch below widens the replica set across widget families. Each test
// transcribes one glimmer/docs/shots PNG whose scene factory is the ground
// truth. Where the spec vocabulary cannot reach the factory, the test pins
// the honest gap instead of the widget.

func TestShotRoundTrip_AlertError(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Alert",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Alert", Props: map[string]any{"id": "alert", "Text": "Something went wrong.", "Variant": "Error"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		// Alert is retired: an Alert primitive is one Notice in a Stack list,
		// and its variant names the Notice's severity.
		`inputs.NewNotificationList("alert-2")`,
		`catalog.ApplyVariant(alert_2, "NotificationList", "Stack")`,
		`alert_2.MaxVisible = 1`,
		`", "Something went wrong.")`, // Body rides NewNotice(id, text)
		`.SetSeverity(inputs.NoticeError)`,
		`alert_2.AddNotice(`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_BadgeCount(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Badge",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Badge", Props: map[string]any{"id": "badge", "Variant": "Count", "Count": 5, "Fill": "#6555FF"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewBadge("badge-2")`,
		`catalog.ApplyVariant(badge_2, "Badge", "Count")`,
		`badge_2.SetCount(5)`,
		`badge_2.Fill = theme.ColorValue{Literal: color.RGBA{R: 0x65, G: 0x55, B: 0xff, A: 0xff}}`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_ChipFilled(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Chip",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Chip", Props: map[string]any{"id": "chip", "Text": "Filled", "Variant": "Filled"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewChip("chip-2", "Filled")`,
		`catalog.ApplyVariant(chip_2, "Chip", "Filled")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_SnackbarAction(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Snack",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Snackbar", Props: map[string]any{"id": "snack", "Message": "File deleted", "ActionLabel": "UNDO"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		// Snackbar is retired: a Snackbar primitive is one Notice in a
		// Toasts list, and its Message is the Notice's Body.
		`inputs.NewNotificationList("snack-2")`,
		`catalog.ApplyVariant(snack_2, "NotificationList", "Toasts")`,
		`", "File deleted")`, // Body rides NewNotice(id, text)
		`.ActionLabel = "UNDO"`,
		`snack_2.AddNotice(`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_CheckboxSelected(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Prefs",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Checkbox", Props: map[string]any{"id": "cb", "Options": []string{"Subscribe to newsletter"}, "Selected": []int{0}}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewCheckbox("prefs-cb"`,
		`"Subscribe to newsletter"`,
		`.Selected = map[int]bool{0: true}`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_SwitchOn(t *testing.T) {
	// Switch is a ButtonGroup preset now (see NewSwitchGroup): an Outlined
	// AllowNone rail with Off/On members, selection driven imperatively.
	// The replica normalizes to the editable group form.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Prefs",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "ButtonGroup", Props: map[string]any{
				"id":          "sw",
				"VariantName": "Switch",
				"members":     []string{"Off", "On"},
				"switchon":    true,
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewButtonGroup("prefs-sw"`,
		`"Off"`,
		`"On"`,
		`.SetSwitchOn(true)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_ComboBoxClosed(t *testing.T) {
	// The factory sets Label/HelperText through Trigger(); ComboBox
	// forwards both (combobox.go SetLabel/SetHelperText), so the flat
	// emission is behaviorally identical and round-trips directly.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Fruit",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "ComboBox", Props: map[string]any{
				"id":         "fruit",
				"Options":    []string{"Apple", "Banana", "Cherry"},
				"Label":      "Fruit",
				"HelperText": "Pick one",
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewComboBox("fruit-2", []string{"Apple", "Banana", "Cherry"})`,
		`fruit_2.SetLabel("Fruit")`,
		`fruit_2.SetHelperText("Pick one")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_NumberInput(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Qty",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "NumberInput", Props: map[string]any{"id": "num", "Label": "Number"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewNumberInput("qty-num")`,
		`.SetLabel("Number")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_TabViewStandard(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Tabs",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Tabs", Props: map[string]any{"id": "tabs", "tabs": []string{"One", "Two", "Three"}}, Children: []Block{
				{Primitive: "Label", Props: map[string]any{"Text": "Page 1 content"}},
				{Primitive: "Label", Props: map[string]any{"Text": "Page 2 content"}},
				{Primitive: "Label", Props: map[string]any{"Text": "Page 3 content"}},
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewTabView("tabs-2")`,
		`AddTab("One"`,
		`AddTab("Two"`,
		`AddTab("Three"`,
		`"Page 1 content"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_StepperHorizontal(t *testing.T) {
	// Pinned alongside the composite-vocabulary golden: "stepper" is a
	// deliberate addition (see TestCompositePrimitives_AreStable).
	// Step state rides method-backed fields: ActiveStep sets the rail,
	// completed stamps finished steps.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Steps",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Stepper", Props: map[string]any{
				"id":         "steps",
				"Variant":    "Horizontal",
				"steps":      []string{"Account", "Address", "Review"},
				"ActiveStep": 1,
				"completed":  []int{0},
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewStepper("steps-2")`,
		`catalog.ApplyVariant(steps_2, "Stepper", "Horizontal")`,
		`AddStep("Account"`,
		`AddStep("Address"`,
		`AddStep("Review"`,
		`.SetActiveStep(1)`,
		`.SetStepCompleted(0, true)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_SegmentedButtonGroup(t *testing.T) {
	// A Segmented rail is a ButtonGroup wearing the Segmented variant:
	// members stamp AddButtons and the selected option drives SetActive.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Align",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "ButtonGroup", Props: map[string]any{"id": "align", "VariantName": "Segmented", "members": []string{"Left", "Center", "Right"}, "selected": []int{1}}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewButtonGroup("align-2", 0)`,
		`catalog.ApplyVariant(align_2, "ButtonGroup", "Segmented")`,
		`align_2.AddButton("align_2_btn_0", "Left")`,
		`align_2.AddButton("align_2_btn_1", "Center")`,
		`align_2.AddButton("align_2_btn_2", "Right")`,
		`align_2.SetActive(1)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_DialogBasic(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Location",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Dialog", Props: map[string]any{"id": "loc", "title": "Use location service?"}, Children: []Block{
				{Primitive: "Label", Props: map[string]any{"id": "body", "Text": "Let Google help apps determine location."}},
				{Primitive: "Actions", Props: map[string]any{"variant": "Text", "actions": []string{"Disagree", "Agree"}}},
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`dialogs.NewDialog("location-loc")`,
		`.Title = "Use location service?"`,
		`inputs.NewButton("location-disagree-button", "Disagree")`,
		`inputs.NewButton("location-agree-button", "Agree")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_TreeColumns(t *testing.T) {
	// Fully static readout: headers from Fields, rows from the block's
	// own Rows list — no entity, no query, no gaps.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Files",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Table", Props: map[string]any{"id": "files", "Rows": []any{
				map[string]any{"Label": "doc.pdf", "Texts": []any{"doc.pdf", "24 KB", "Apr 2"}},
				map[string]any{"Label": "img.png", "Texts": []any{"img.png", "180 KB", "Apr 5"}},
				map[string]any{"Label": "video.mp4", "Texts": []any{"video.mp4", "4.2 MB", "Apr 7"}},
			}}, Fields: []string{"Name", "Size", "Modified"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewTree("files-2")`,
		`inputs.TreeColumn{Title: "Name"`,
		`inputs.TreeColumn{Title: "Size"`,
		`inputs.TreeColumn{Title: "Modified"`,
		`.SetRoot(&inputs.TreeNode{`,
		`"doc.pdf"`,
		`"24 KB"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_TreeHeadersOnly(t *testing.T) {
	// Headers without rows or entity: the shape survives, rows gap
	// honestly instead of vanishing silently.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Files",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Table", Props: map[string]any{"id": "files"}, Fields: []string{"Name", "Size", "Modified"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if !hasGapKind(gaps, GapUnboundField) {
		t.Errorf("expected a GapUnboundField for the row-less table, got %v", gaps)
	}
	if !strings.Contains(src, `inputs.TreeColumn{Title: "Name"`) {
		t.Errorf("headers did not survive\n%s", src)
	}
}

func TestShotRoundTrip_ChartSeriesless(t *testing.T) {
	// A chart with neither frames nor entity keeps its variant but
	// honestly reports the missing series.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Regions",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Chart", Props: map[string]any{"id": "regions", "Variant": "Bar"}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if !hasGapKind(gaps, GapUnboundField) {
		t.Errorf("expected a GapUnboundField for the series-less chart, got %v", gaps)
	}
	if !strings.Contains(src, `catalog.ApplyVariant(regions_2, "Chart", "Bar")`) {
		t.Errorf("variant did not survive\n%s", src)
	}
}

func TestShotRoundTrip_ChartBar(t *testing.T) {
	// Fully static series: literal frames, no entity, no query, no gaps.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Regions",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Chart", Props: map[string]any{"id": "regions", "Variant": "Bar", "Frames": []any{
				map[string]any{"Name": "by region", "Columns": []any{
					map[string]any{"Name": "region", "Values": []any{"us-east", "us-west", "eu-west", "ap-south", "sa-east"}},
					map[string]any{"Name": "requests", "Values": []any{420, 315, 268, 190, 96}},
				}},
			}}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`charts.NewChart("regions-2")`,
		`catalog.ApplyVariant(regions_2, "Chart", "Bar")`,
		`data.NewFrame("by region"`,
		`data.StringField("region", []string{"us-east", "us-west", "eu-west", "ap-south", "sa-east"})`,
		`data.NumberField("requests", []float64{420, 315, 268, 190, 96})`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_FlowStrip(t *testing.T) {
	// The search panel's pipeline strip: separate boxes and arrows, each
	// box selectable. Steps become Labels, boxes and arrows emit as
	// ordinary children so the strip round-trips without special calls.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Flow",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "flow-strip", Props: map[string]any{
				"id":    "pipe",
				"steps": []string{"Ingest", "Chunk", "Embed (ONNX, CPU)", "Binary-quantise", "vecstore"},
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`"Ingest"`,
		`"Chunk"`,
		`"Embed (ONNX, CPU)"`,
		`"Binary-quantise"`,
		`"vecstore"`,
		`"→"`,
		`catalog.ApplyVariant(flow_ingest_box, "Container", "Filled")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_StatStrip(t *testing.T) {
	// Values render default type: Label has no Mono typography in glimmer
	// yet (content-identical, style follow-up).
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Stats",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "stat-strip", Props: map[string]any{
				"id": "index",
				"stats": []any{
					map[string]any{"value": "48,210", "caption": "DOCUMENTS"},
					map[string]any{"value": "612,540", "caption": "VECTORS"},
					map[string]any{"value": "126 MB", "caption": "INDEX ON DISK"},
					map[string]any{"value": "4 min", "caption": "LAST SYNC"},
				},
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`"DOCUMENTS"`,
		`"48,210"`,
		`"VECTORS"`,
		`"612,540"`,
		`"INDEX ON DISK"`,
		`"126 MB"`,
		`"LAST SYNC"`,
		`"4 min"`,
		`UITextStyleOverline`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestPartRoutesFlowStrip(t *testing.T) {
	// A design round tags rows, not primitives: a Container carrying
	// part:"flow-strip" shapes as a flow strip, and the part key itself
	// never gaps as an unknown field.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Flow",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Container", Props: map[string]any{
				"id":    "pipe",
				"part":  "flow-strip",
				"steps": []string{"In", "Work", "Out"},
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{`"In"`, `"Work"`, `"Out"`, `"→"`} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}

func TestShotRoundTrip_ButtonGroupSwitch(t *testing.T) {
	// A two-segment switch rail without naming any registered variant:
	// Outlined + AllowNone are ordinary fields, members stamp AddButtons,
	// and switchon drives selection imperatively.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Prefs",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "ButtonGroup", Props: map[string]any{
				"id":        "sw",
				"Variant":   "Outlined",
				"AllowNone": true,
				"members":   []string{"Off", "On"},
				"switchon":  true,
			}},
		}},
	}}}
	_, gaps, src := resolveAndEmit(t, spec)
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	for _, want := range []string{
		`inputs.NewButtonGroup("prefs-sw"`,
		`"Off"`,
		`"On"`,
		`.SetSwitchOn(true)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
}
