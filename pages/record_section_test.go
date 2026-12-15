package pages

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/workflowgraph"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Record section's controls appear as the scope becomes able to use them:
// no table, no master picker; no master, no trigger picker. That is the house
// rule about dead controls, and it is the kind of thing that regresses quietly —
// a disabled combo still looks like a feature, so nobody reports it.

func recordSectionFor(t *testing.T, doc *models.Document, nodeID string) core.Widget {
	t.Helper()
	reg := recordReg()
	node := doc.FindByID(nodeID)
	if node == nil && doc.Root.ID == nodeID {
		node = &doc.Root
	}
	w := buildRecordSection(doc, node, reg, []string{"tickets", "bugs"},
		func(string) []schemaColumn { return ticketColumns }, func() {})
	if w == nil {
		t.Fatalf("no Record section for %q", nodeID)
	}
	return w
}

// comboByID returns the combo the section shows.
func comboByID(w core.Widget, id string) *inputs.ComboBox {
	cmb, _ := core.FindByID(w, id).(*inputs.ComboBox)
	if cmb == nil || !cmb.IsVisible() {
		return nil
	}
	return cmb
}

// An unset picker reads BLANK, not "(none)". The clear entry exists to be
// picked, not to be displayed — a combo resting on it looks like someone chose
// a value called "(none)" rather than like an empty field, and the inspector's
// other pickers (iconPickerCell) already show nothing when nothing is set.
//
// The trap is that ComboBox's Selected defaults to 0, so a picker that simply
// fails to find its current value lands on the first option — which is the
// clear entry. Selecting nothing has to be deliberate.
func TestRecordSection_AnUnsetPickerShowsBlankNotTheClearEntry(t *testing.T) {
	doc := detailFormDoc()
	sec := recordSectionFor(t, doc, "detail-card")

	table := comboByID(sec, "ed_recordSource")
	if table == nil {
		t.Fatal("no table picker")
	}
	if table.Selected != -1 {
		t.Errorf("unbound Record picker rests on option %d (%q), want nothing selected",
			table.Selected, table.Options()[table.Selected])
	}
	// The entry is still there to be picked — blank is how it DISPLAYS, not a
	// reason to drop the only way to clear the scope.
	if indexOfString(table.Options(), "(none)") != 0 {
		t.Errorf("options = %v, want the clear entry first", table.Options())
	}
}

// A scope with no master to pick hides "Record from" instead of offering
// an empty picker: with nothing exposing a selectable row the combo could
// only ever clear, so showing it is a dead control. (The model keeps the
// key — hiding is presentation, not deletion.)
func TestRecordSection_HidesMasterPickerWithNoCandidates(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card"})
	doc.AddChild("card", models.NodeJSON{Type: "Label", ID: "title"})
	setRecordSource(doc, "card", "tickets")
	sec := recordSectionFor(t, doc, "card")
	if comboByID(sec, "ed_recordFrom") != nil {
		t.Error("Record from picker shown with no candidate masters")
	}
	if comboByID(sec, "ed_recordSource") == nil {
		t.Error("Record picker itself must stay — only the master picker hides")
	}
}

// Same rule one level in: a bound scope with no master shows an empty "Record
// from", and an unbound field an empty "Bind field".
func TestRecordSection_UnsetMasterAndFieldPickersShowBlank(t *testing.T) {
	reg := recordReg()
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	sec := recordSectionFor(t, doc, "detail-card")

	master := comboByID(sec, "ed_recordFrom")
	if master == nil {
		t.Fatal("no master picker on a bound scope")
	}
	if master.Selected != -1 {
		t.Errorf("master picker rests on %q with no master chosen", master.Options()[master.Selected])
	}

	doc.FindByID("title").Type = "SynthText"
	scope := recordForTarget(doc, "detail-card")
	w := buildFieldBindSection(doc, doc.FindByID("title"), reg, scope, ticketColumns, nil, func() {})
	if w == nil {
		t.Fatal("no Bind field control")
	}
	field := comboIn(t, w)
	if field.Selected != -1 {
		t.Errorf("Bind field rests on %q with nothing bound", field.Options()[field.Selected])
	}
}

// A picker that HAS a value still shows it — the blank state must not swallow a
// real selection.
func TestRecordSection_ASetPickerShowsItsValue(t *testing.T) {
	reg := recordReg()
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	setFieldBinding(doc, "detail-card", "title", "title")
	sec := recordSectionFor(t, doc, "detail-card")

	table := comboByID(sec, "ed_recordSource")
	if table.Selected < 0 || table.Options()[table.Selected] != "tickets" {
		t.Errorf("Record picker shows option %d, want tickets", table.Selected)
	}

	doc.FindByID("title").Type = "SynthText"
	scope := recordForTarget(doc, "detail-card")
	field := comboIn(t, buildFieldBindSection(doc, doc.FindByID("title"), reg, scope, ticketColumns, nil, func() {}))
	if field.Selected < 0 || field.Options()[field.Selected] != "title" {
		t.Errorf("Bind field shows option %d, want title", field.Selected)
	}
}

// The "Data" picker sits directly above "Record" in the same panel and is the
// same control, so it follows the same rule — one showing blank beside one
// resting on "(none)" is the inconsistency this is meant to remove.
func TestDataSourceSection_AnUnsetPickerShowsBlankToo(t *testing.T) {
	doc := detailFormDoc()
	w := buildDataSourceSection(doc, doc.FindByID("tickets-table"), []string{"tickets", "bugs"}, func() {})
	if w == nil {
		t.Fatal("no Data picker for a data-ready widget")
	}
	cmb := comboIn(t, w)
	if cmb.Selected != -1 {
		t.Errorf("unbound Data picker rests on %q, want nothing selected", cmb.Options()[cmb.Selected])
	}

	setDataSource(doc, "tickets-table", "tickets")
	cmb = comboIn(t, buildDataSourceSection(doc, doc.FindByID("tickets-table"), []string{"tickets", "bugs"}, func() {}))
	if cmb.Selected < 0 || cmb.Options()[cmb.Selected] != "tickets" {
		t.Errorf("bound Data picker shows option %d, want tickets", cmb.Selected)
	}
}

// An unbound container offers only the table picker: there is no scope yet for a
// master or a trigger to belong to.
func TestRecordSection_UnboundContainerOffersOnlyTheTablePicker(t *testing.T) {
	doc := detailFormDoc()
	sec := recordSectionFor(t, doc, "detail-card")

	if comboByID(sec, "ed_recordSource") == nil {
		t.Error("no table picker on a container that could host a scope")
	}
	if comboByID(sec, "ed_recordFrom") != nil {
		t.Error("a master picker was rendered for a container that is not a scope")
	}
	if comboByID(sec, "ed_recordTrigger") != nil {
		t.Error("a trigger picker was rendered with no scope and no master")
	}
}

// With a table but no master — the reusable-detail-widget shape, whose id comes
// from its host — the master picker appears (that is the choice being offered)
// but the trigger picker does not: there is no output for it to switch between.
func TestRecordSection_BoundWithoutAMasterHidesTheTriggerPicker(t *testing.T) {
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	sec := recordSectionFor(t, doc, "detail-card")

	if comboByID(sec, "ed_recordFrom") == nil {
		t.Error("no master picker on a bound scope")
	}
	if comboByID(sec, "ed_recordTrigger") != nil {
		t.Error("a trigger picker was rendered with no master to trigger off")
	}
}

// Once a master is chosen the trigger picker appears, preselected to whichever
// output the key currently reads.
func TestRecordSection_AMasterRevealsTheTriggerPickerAtItsCurrentSetting(t *testing.T) {
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	setRecordKey(doc, "detail-card", "tickets-table", recordKeyOnActivate)
	sec := recordSectionFor(t, doc, "detail-card")

	trigger := comboByID(sec, "ed_recordTrigger")
	if trigger == nil {
		t.Fatal("no trigger picker on a scope with a master")
	}
	if got := trigger.Options()[trigger.Selected]; got != "Double-click" {
		t.Errorf("trigger shows %q, want the activation setting the scope actually holds", got)
	}
}

// The table picker preselects the bound table, and keeps offering a table the
// current schema no longer lists — dropping it would silently re-point the scope
// the next time the section is rebuilt.
func TestRecordSection_KeepsATableTheSchemaNoLongerLists(t *testing.T) {
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "retired-table")
	sec := recordSectionFor(t, doc, "detail-card")

	cmb := comboByID(sec, "ed_recordSource")
	if cmb == nil {
		t.Fatal("no table picker")
	}
	if got := cmb.Options()[cmb.Selected]; got != "retired-table" {
		t.Errorf("selected %q, want the bound table even though the schema dropped it", got)
	}
}

// A widget that cannot host a scope gets no section at all.
func TestRecordSection_NotOfferedOnAPlainField(t *testing.T) {
	reg := recordReg()
	doc := detailFormDoc()
	w := buildRecordSection(doc, doc.FindByID("title"), reg, []string{"tickets"}, nil, func() {})
	if w != nil {
		t.Error("a TextInput was offered a Record section")
	}
}

// --- stepper workflow engine ------------------------------------------------
// The step-sync engine a ticket-bound stepper is seeded from (states in rail
// order, one step per state, title-cased labels). The Configure-data wizard
// drives it; these tests pin its contract without any wizard.

var stepperTestStates = []WorkflowState{
	{ID: "st-detected", Name: "Detected"},
	{ID: "st-confirmed", Name: "Confirmed"},
	{ID: "st-fixed", Name: "Fixed"},
}

// A workflow lays out as a rail breadth-first from its entries, so seeded
// steps read in the order the ticket actually flows. Detached states still get
// a step — at the end, by name — because dropping a state silently would lose
// work the workflow still routes to.
func TestOrderedRailStates_BreadthFirstFromEntries(t *testing.T) {
	g := workflowgraph.Graph{Kind: "bugs",
		States: map[string]workflowgraph.State{
			"a": {ID: "a", Name: "Detected"},
			"b": {ID: "b", Name: "Confirmed"},
			"c": {ID: "c", Name: "Fixed"},
			"d": {ID: "d", Name: "Archived"},
		},
		Edges: []workflowgraph.Transition{
			{From: "Detected", To: "Confirmed"},
			{From: "Confirmed", To: "Fixed"},
		},
	}
	var got []string
	for _, st := range orderedRailStates(g) {
		got = append(got, st.ID)
	}
	want := []string{"d", "a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("ordered = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ordered = %v, want %v", got, want)
		}
	}
}

// A rework cycle has no entry state; the rail falls back to name order rather
// than dropping states or hanging. Same promise as above: every state seeds
// exactly one step.
func TestOrderedRailStates_CycleFallsBackToNameOrder(t *testing.T) {
	g := workflowgraph.Graph{Kind: "bugs",
		States: map[string]workflowgraph.State{
			"p": {ID: "p", Name: "Propose"},
			"c": {ID: "c", Name: "Changes"},
			"t": {ID: "t", Name: "Terminal"},
		},
		Edges: []workflowgraph.Transition{
			{From: "Propose", To: "Changes"},
			{From: "Changes", To: "Propose"},
			{From: "Changes", To: "Terminal"},
		},
	}
	var got []string
	for _, st := range orderedRailStates(g) {
		got = append(got, st.ID)
	}
	want := []string{"c", "p", "t"}
	if len(got) != len(want) {
		t.Fatalf("ordered = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ordered = %v, want %v", got, want)
		}
	}
}

// Binding a ticket table to a stepper seeds one step per workflow state —
// labelled by state name, keyed by state id — while keeping the author's own
// steps, and re-seeding is a no-op rather than duplicating.
func TestStepperSeed_AddsOneStepPerStateAndKeepsExisting(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Stepper", ID: "flow"})
	doc.AddChild("flow", models.NodeJSON{Type: "Container", ID: "done",
		Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Detected", "stepKey": "st-detected"}})
	doc.AddChild("flow", models.NodeJSON{Type: "Container", ID: "notes",
		Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Notes"}})

	if got := seedStepperSteps(doc, "flow", stepperTestStates); got != 2 {
		t.Fatalf("seeded %d steps, want 2 (confirmed + fixed; detected covered, notes kept)", got)
	}
	node := doc.FindByID("flow")
	if len(node.Children) != 4 {
		t.Fatalf("stepper holds %d children, want 4", len(node.Children))
	}
	for i, ch := range node.Children {
		if ch.Type != "Container" {
			t.Errorf("child %d: type %q, want Container (a droppable step page)", i, ch.Type)
		}
	}
	byKey := map[string]models.NodeJSON{}
	for _, ch := range node.Children {
		if key, _ := ch.Props["stepKey"].(string); key != "" {
			byKey[key] = ch
		}
	}
	for _, st := range stepperTestStates {
		ch, ok := byKey[st.ID]
		if !ok {
			t.Errorf("no step carries key %q after seeding", st.ID)
			continue
		}
		if lbl, _ := ch.Props["stepLabel"].(string); lbl != st.Name {
			t.Errorf("step %q label = %q, want %q", st.ID, lbl, st.Name)
		}
	}
	if got := seedStepperSteps(doc, "flow", stepperTestStates); got != 0 {
		t.Errorf("re-seed added %d steps, want 0", got)
	}
}

// titleCaseStepLabel renders server-side state names as step labels:
// underscore/space-separated words, first letter up, the rest down —
// mirroring cards.prettyStateName, the reference rendering for state
// names elsewhere in the designer.
func TestTitleCaseStepLabel(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"baseline", "Baseline"},
		{"needs_verification", "Needs Verification"},
		{"in_progress", "In Progress"},
		{"Detected", "Detected"},
		{"SFT Training", "Sft Training"},
		{"", ""},
	} {
		if got := titleCaseStepLabel(tc.in); got != tc.want {
			t.Errorf("titleCaseStepLabel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Seeded steps carry titled labels even when the workflow names its states
// lowercase, as the server does.
func TestStepperSeed_TitlesLowercaseStates(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Stepper", ID: "flow"})
	lower := []WorkflowState{
		{ID: "st-detected", Name: "detected"},
		{ID: "st-in-progress", Name: "in_progress"},
	}
	if got := seedStepperSteps(doc, "flow", lower); got != 2 {
		t.Fatalf("seeded %d steps, want 2", got)
	}
	want := map[string]string{"st-detected": "Detected", "st-in-progress": "In Progress"}
	for _, ch := range doc.FindByID("flow").Children {
		key, _ := ch.Props["stepKey"].(string)
		lbl, _ := ch.Props["stepLabel"].(string)
		if lbl != want[key] {
			t.Errorf("step %q label = %q, want %q", key, lbl, want[key])
		}
	}
}

// A pristine auto-seeded label (still folding to the raw state name) upgrades
// to title case; a renamed label is the author's and is never rewritten.
func TestStepperSeed_UpgradesPristineLabelsKeepsCustom(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Stepper", ID: "flow"})
	doc.AddChild("flow", models.NodeJSON{Type: "Container", ID: "s0",
		Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "detected", "stepKey": "st-detected"}})
	doc.AddChild("flow", models.NodeJSON{Type: "Container", ID: "s1",
		Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Confirmed", "stepKey": "st-confirmed"}})
	doc.AddChild("flow", models.NodeJSON{Type: "Container", ID: "s2",
		Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "My fixed words", "stepKey": "st-fixed"}})

	lower := []WorkflowState{
		{ID: "st-detected", Name: "detected"},
		{ID: "st-confirmed", Name: "confirmed"},
		{ID: "st-fixed", Name: "fixed"},
	}
	if got := seedStepperSteps(doc, "flow", lower); got != 0 {
		t.Fatalf("seeded %d steps, want 0 (all covered — labels only)", got)
	}
	kids := doc.FindByID("flow").Children
	if lbl, _ := kids[0].Props["stepLabel"].(string); lbl != "Detected" {
		t.Errorf("pristine label = %q, want the title-case upgrade", lbl)
	}
	if lbl, _ := kids[1].Props["stepLabel"].(string); lbl != "Confirmed" {
		t.Errorf("titled label = %q, want it untouched", lbl)
	}
	if lbl, _ := kids[2].Props["stepLabel"].(string); lbl != "My fixed words" {
		t.Errorf("custom label = %q, want the author's wording untouched", lbl)
	}
}

// matchTemplateTable resolves a table with no typed workflow to its template
// by name: the table carries the template name in table case modulo a plural.
// Exactly one match wins — the warning still names every state before Add, so
// a wrong guess meets human review instead of seeding silently.
func TestMatchTemplateTable_UniqueStemWins(t *testing.T) {
	ids := []workflowgraph.WorkflowID{
		{Kind: "bugs"},
		{TemplateID: "tpl-train"}, {TemplateID: "tpl-sft"},
	}
	names := map[string]string{"tpl-train": "training-run", "tpl-sft": "SFT Training"}
	got, ok := matchTemplateTable("sftTrainings", ids, names)
	if !ok || got.TemplateID != "tpl-sft" {
		t.Fatalf("match = %+v %v, want the SFT Training template", got, ok)
	}
	// Kinds never match as templates, even when their name would stem-match.
	if _, ok := matchTemplateTable("bugs", ids, names); ok {
		t.Error("matched a kind entry as a template")
	}
}

func TestMatchTemplateTable_AmbiguousOrAbsentMisses(t *testing.T) {
	ids := []workflowgraph.WorkflowID{
		{TemplateID: "tpl-1"}, {TemplateID: "tpl-2"},
	}
	// Two templates folding to the same stem: no guess, picker instead.
	names := map[string]string{"tpl-1": "SFT Training", "tpl-2": "Sft_Training"}
	if _, ok := matchTemplateTable("sftTrainings", ids, names); ok {
		t.Error("two stem matches resolved, want the explicit picker instead")
	}
	// Nothing close: no guess.
	if _, ok := matchTemplateTable("users", ids, names); ok {
		t.Error("unrelated table matched a template")
	}
	// Empty table: no guess.
	if _, ok := matchTemplateTable("", ids, names); ok {
		t.Error("empty table matched a template")
	}
}

// queryWithRetry survives the dev server's transient failures (a refused
// connection on restart): the first error retries once on a fresh budget and
// its result wins. A persistent failure still surfaces — the retry is one,
// not a loop — and a cancelled caller aborts without spending the retry.
func TestQueryWithRetry_RetriesOnceThenWins(t *testing.T) {
	calls := 0
	do := func(context.Context) (json.RawMessage, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("connection refused")
		}
		return json.RawMessage(`{"ok":true}`), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := queryWithRetry(ctx, do)
	if err != nil || string(out) != `{"ok":true}` {
		t.Fatalf("out=%s err=%v, want the retried result", out, err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want exactly 2 (fail once, win on retry)", calls)
	}
}

func TestQueryWithRetry_SurfacesPersistentFailure(t *testing.T) {
	calls := 0
	do := func(context.Context) (json.RawMessage, error) {
		calls++
		return nil, errors.New("down")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := queryWithRetry(ctx, do); err == nil {
		t.Fatal("persistent failure reported success")
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want exactly 2 (no endless loop)", calls)
	}
}

func TestQueryWithRetry_CancelledCallerSkipsRetry(t *testing.T) {
	calls := 0
	do := func(context.Context) (json.RawMessage, error) {
		calls++
		return nil, errors.New("down")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := queryWithRetry(ctx, do); err == nil {
		t.Fatal("cancelled context reported success")
	}
	if calls != 0 {
		t.Fatalf("calls = %d, want 0 (cancelled before the first attempt)", calls)
	}
}
