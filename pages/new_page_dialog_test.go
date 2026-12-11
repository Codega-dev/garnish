package pages

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/expert"
	"example.com/garnish/app/pagetemplates"
	"example.com/garnish/app/taskintake"
	"example.com/garnish/conformance"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The picker is the first thing a person sees of this feature, so these are the
// behaviours they would notice being wrong within a minute of opening it.

func newPicker(t *testing.T) *NewPageDialog {
	t.Helper()
	// Without a theme every token is its zero value; widgets that read one
	// during construction would see nonsense.
	if theme.Active() == nil || theme.Active().Tokens.SpacingBase == 0 {
		theme.SetTheme(themes.Light())
	}
	return unmountAtEnd(t, NewNewPageDialog())
}

func dialogCards(d *NewPageDialog) []*inputs.Card {
	var out []*inputs.Card
	for _, e := range d.entries {
		if e.card != nil {
			out = append(out, e.card)
		}
	}
	return out
}

// SetBrief is the chat /widget handoff: the description box carries the
// brief into the Generate flow, so assert the text lands in the field the
// Generate button files.
func TestSetBriefPrefillsDescription(t *testing.T) {
	d := newPicker(t)
	d.SetBrief("a combo box for timezones")
	search, ok := core.FindByID(d, "new-page-search").(*inputs.TextInput)
	if !ok || search == nil {
		t.Fatal("new-page-search field not found")
	}
	if search.Text() != "a combo box for timezones" {
		t.Errorf("search text = %q, want the brief", search.Text())
	}
	// Empty brief clears back to unfiltered.
	d.SetBrief("")
	if search.Text() != "" {
		t.Errorf("cleared brief = %q, want empty", search.Text())
	}
}

// Opening the picker must show something immediately: the blank starting points
// and every curated template.
func TestPickerOpensShowingEveryCuratedTemplate(t *testing.T) {
	d := newPicker(t)

	curated := pagetemplates.Curated()
	if len(curated) == 0 {
		t.Fatal("no curated templates")
	}
	want := len(curated) + 2 // Blank and Blank dialog
	if len(d.entries) != want {
		t.Errorf("picker shows %d cards, want %d (2 blanks + %d curated)",
			len(d.entries), want, len(curated))
	}
	seen := map[string]bool{}
	for _, e := range d.entries {
		if e.kind == NewPageTemplate {
			seen[e.tmpl.ID] = true
		}
	}
	for _, tmpl := range curated {
		if !seen[tmpl.ID] {
			t.Errorf("curated template %q is not offered", tmpl.ID)
		}
	}
}

// Every card must have a unique widget ID: FindByID and the designer's node
// bookkeeping both assume it, and duplicates make one card unreachable.
func TestPickerCardIDsAreUnique(t *testing.T) {
	d := newPicker(t)
	seen := map[string]bool{}
	for _, c := range dialogCards(d) {
		if seen[c.ID()] {
			t.Errorf("duplicate card ID %q", c.ID())
		}
		seen[c.ID()] = true
	}
}

// Exactly one card is selected at a time. A grid that lets two look chosen is
// the classic single-select bug, and the dialog owns selection precisely so
// that cannot happen.
func TestPickerSelectionIsExclusive(t *testing.T) {
	d := newPicker(t)
	if len(d.entries) < 3 {
		t.Fatal("need at least three cards")
	}
	for _, pick := range []int{0, 1, 2, len(d.entries) - 1, 0} {
		d.selectIndex(pick)
		var selected []string
		for i, e := range d.entries {
			if e.card != nil && e.card.Selected() {
				selected = append(selected, e.card.ID())
			}
			if (i == pick) != (e.card != nil && e.card.Selected()) {
				t.Errorf("after selecting %d, card %d selected=%v", pick, i, e.card.Selected())
			}
		}
		if len(selected) != 1 {
			t.Errorf("after selecting %d, %d cards look selected: %v", pick, len(selected), selected)
		}
	}
}

// An out-of-range selection must clear rather than panic or leave a stale one.
func TestPickerSelectionOutOfRangeClears(t *testing.T) {
	d := newPicker(t)
	for _, i := range []int{-1, -100, len(d.entries), len(d.entries) + 50} {
		d.selectIndex(i)
		if d.selected != -1 {
			t.Errorf("selectIndex(%d) left selected=%d", i, d.selected)
		}
		for _, c := range dialogCards(d) {
			if c.Selected() {
				t.Errorf("selectIndex(%d) left %q selected", i, c.ID())
			}
		}
	}
}

// A control that cannot function must be hidden, not shown inert — the house
// rule, and here it is load-bearing: "connect data" on a Blank page would do
// nothing at all.
func TestPickerHidesConnectForChoicesWithNoData(t *testing.T) {
	d := newPicker(t)
	for i, e := range d.entries {
		d.selectIndex(i)
		wantConnect := e.kind == NewPageTemplate && len(e.tmpl.Slots) > 0
		if got := d.connect.IsVisible(); got != wantConnect {
			label := "blank"
			if e.kind == NewPageTemplate {
				label = e.tmpl.ID
			}
			t.Errorf("card %q: connect visible=%v, want %v", label, got, wantConnect)
		}
		if !d.create.IsVisible() {
			t.Errorf("card %d: Create is hidden despite a selection", i)
		}
	}
	// Nothing selected: nothing to create.
	d.selectIndex(-1)
	if d.create.IsVisible() {
		t.Error("Create is offered with nothing selected")
	}
	if d.connect.IsVisible() {
		t.Error("connect is offered with nothing selected")
	}
}

// Typing narrows to templates only. A "Blank" card among the results for
// "dashboard" is noise, and worse, it is a card the query did not ask for.
func TestPickerSearchShowsOnlyTemplates(t *testing.T) {
	d := newPicker(t)
	d.search.SetText("dashboard")
	d.populate(false)

	if len(d.entries) == 0 {
		t.Fatal("searching \"dashboard\" found nothing")
	}
	for _, e := range d.entries {
		if e.kind != NewPageTemplate {
			t.Errorf("a non-template card survived a search: kind=%v", e.kind)
		}
	}
	if d.entries[0].tmpl.ID != "dashboard" {
		t.Errorf("top result for \"dashboard\" is %q", d.entries[0].tmpl.ID)
	}
	// Clearing the box restores the full grid.
	d.search.SetText("")
	d.populate(false)
	if len(d.entries) != len(pagetemplates.Curated())+2 {
		t.Errorf("clearing the search box left %d cards", len(d.entries))
	}
}

// Every template must be reachable by typing its own name, or a user who knows
// what they want cannot get to it.
//
// Two tiers. The full tier is this test. Under -short it is skipped and
// TestPickerFindsTemplateBatchByName is the stand-in: a representative batch
// spread across the registry, each still typed by name and by ID.
func TestPickerFindsEveryTemplateByName(t *testing.T) {
	if testing.Short() {
		t.Skip("TestPickerFindsEveryTemplateByName types every template's name and ID and is full-tier only; " +
			"under -short TestPickerFindsTemplateBatchByName keeps the promise: a representative batch spread " +
			"across pagetemplates.All(), each typed by its name and its ID with the same found assertion")
	}
	d := newPicker(t)
	for _, tmpl := range pagetemplates.All() {
		checkPickerFindsByName(t, d, tmpl)
	}
}

// TestPickerFindsTemplateBatchByName is the -short stand-in of
// TestPickerFindsEveryTemplateByName: instead of every template, a batch of at
// most five spread evenly across the registry (every template when the
// registry is that small), each typed by name and by ID.
func TestPickerFindsTemplateBatchByName(t *testing.T) {
	d := newPicker(t)
	all := pagetemplates.All()
	stride := 1
	if n := len(all); n > 5 {
		stride = (n + 4) / 5
	}
	for i, tmpl := range all {
		if i%stride != 0 {
			continue
		}
		checkPickerFindsByName(t, d, tmpl)
	}
}

// checkPickerFindsByName types a template's name and its ID into the search
// box and requires the template among the results.
func checkPickerFindsByName(t *testing.T, d *NewPageDialog, tmpl pagetemplates.Template) {
	t.Helper()
	for _, query := range []string{tmpl.Name, tmpl.ID} {
		d.search.SetText(query)
		d.populate(false)
		var found bool
		for _, e := range d.entries {
			if e.tmpl.ID == tmpl.ID {
				found = true
			}
		}
		if !found {
			t.Errorf("typing %q does not offer %s", query, tmpl.ID)
		}
	}
}

// A query nothing matches must say so rather than showing a stale grid.
func TestPickerShowsTheEmptyStateForNoMatches(t *testing.T) {
	d := newPicker(t)
	d.search.SetText("xylophone quarry mineral extraction")
	d.populate(false)

	if len(d.entries) != 0 {
		t.Errorf("a nonsense query returned %d cards", len(d.entries))
	}
	if !d.empty.IsVisible() {
		t.Error("no results, but the empty-state label is hidden")
	}
	if d.create.IsVisible() {
		t.Error("Create is offered with no results to select")
	}

	d.search.SetText("")
	d.populate(false)
	if d.empty.IsVisible() {
		t.Error("the empty-state label is still visible after results returned")
	}
}

// Searching must always leave a usable selection, or the user types, sees
// results, hits Create, and is told to pick something first.
func TestPickerAlwaysHasASelectionWhenThereAreResults(t *testing.T) {
	d := newPicker(t)
	for _, q := range []string{"table", "form", "chart", "tabs", "settings", ""} {
		d.search.SetText(q)
		d.populate(false)
		if len(d.entries) == 0 {
			continue
		}
		if d.selected < 0 {
			t.Errorf("query %q returned %d results but nothing is selected", q, len(d.entries))
		}
		if !d.create.IsVisible() {
			t.Errorf("query %q returned results but Create is hidden", q)
		}
	}
}

// Confirming without a name must explain itself in the dialog rather than
// silently doing nothing when the button is clicked.
func TestPickerRefusesToConfirmWithoutAName(t *testing.T) {
	d := newPicker(t)
	var fired int
	d.OnCreate = func(NewPageChoice) { fired++ }

	d.name.SetText("   ")
	d.selectIndex(0)
	d.confirm(false)
	if fired != 0 {
		t.Error("confirmed with a blank name")
	}
	if !d.status.IsVisible() {
		t.Error("no explanation shown for a blank name")
	}

	d.name.SetText("orders")
	d.confirm(false)
	if fired != 1 {
		t.Errorf("a valid confirm fired %d times", fired)
	}
}

// The choice handed back has to describe what was actually picked.
func TestPickerReportsTheChosenTemplate(t *testing.T) {
	d := newPicker(t)
	var got NewPageChoice
	d.OnCreate = func(c NewPageChoice) { got = c }
	d.name.SetText("orders")

	for i, e := range d.entries {
		d.selectIndex(i)
		got = NewPageChoice{}
		d.confirm(e.kind == NewPageTemplate && len(e.tmpl.Slots) > 0)

		if got.Name != "orders" {
			t.Errorf("card %d: name = %q", i, got.Name)
		}
		if got.Kind != e.kind {
			t.Errorf("card %d: kind = %v, want %v", i, got.Kind, e.kind)
		}
		if e.kind == NewPageTemplate {
			if got.TemplateID != e.tmpl.ID {
				t.Errorf("card %d: template = %q, want %q", i, got.TemplateID, e.tmpl.ID)
			}
		} else if got.TemplateID != "" {
			t.Errorf("card %d: a blank choice carries template %q", i, got.TemplateID)
		}
	}
}

// Every card must say what it is and what data it needs — the binding line is
// derived from the slots, so it cannot disagree with the wizard.
func TestPickerCardsCarryTheirText(t *testing.T) {
	d := newPicker(t)
	for _, e := range d.entries {
		if e.card == nil {
			t.Fatal("an entry has no card")
		}
		if strings.TrimSpace(e.card.Headline()) == "" {
			t.Errorf("card %q has no headline", e.card.ID())
		}
		if strings.TrimSpace(e.card.Supporting()) == "" {
			t.Errorf("card %q has no description", e.card.ID())
		}
		if e.kind == NewPageTemplate {
			if e.card.Headline() != e.tmpl.Name {
				t.Errorf("card headline %q does not match template name %q",
					e.card.Headline(), e.tmpl.Name)
			}
			// The meta line is derived; check it is actually present as a child.
			var hasMeta bool
			for _, w := range e.card.Body().Children() {
				if lbl, ok := w.(*inputs.Label); ok && lbl.Text == e.tmpl.BindingSummary() {
					hasMeta = true
				}
			}
			if !hasMeta {
				t.Errorf("card %q does not show its binding summary %q",
					e.card.ID(), e.tmpl.BindingSummary())
			}
		}
	}
}

// Repopulating must not leave detached cards wired to the dialog: a click on a
// stale card would select an index into a list that no longer describes it.
func TestPickerRepopulateReplacesEveryCard(t *testing.T) {
	d := newPicker(t)
	before := map[core.Widget]bool{}
	for _, c := range dialogCards(d) {
		before[c] = true
	}

	d.search.SetText("table")
	d.populate(false)
	for _, c := range dialogCards(d) {
		if before[c] {
			t.Errorf("card %q survived a repopulate", c.ID())
		}
	}
	// And the grid's children must be exactly the current cards.
	if d.grid != nil {
		if got, want := len(d.grid.Children()), len(d.entries); got != want {
			t.Errorf("grid holds %d children for %d entries", got, want)
		}
	}
}

// The picker is a grid of fixed-width cards, and Dialog sizes itself to what
// its content asks for. Those two facts collided: under Dialog's default SM
// width cap the wrap layout could only fit one 280px column, so the content
// measured 280 wide and the modal shrank to 328px — a full-screen-tall column
// of one card per row. Neither widget is wrong on its own, so only a test that
// frames the real content in the real modal catches it.
func TestPickerModalIsWideEnoughForThreeCards(t *testing.T) {
	content := newPicker(t)
	modal := newPageModal(content)
	modal.Show(1600, 1000)

	if got := modal.Bounds().W; got < newPageCardW*3 {
		t.Errorf("picker is %dpx wide, too narrow for three %dpx cards", got, newPageCardW)
	}

	// Width alone could still be spent on padding; what matters is that cards
	// actually share a row.
	perRow := 0
	for _, e := range content.entries {
		if e.card == nil {
			continue
		}
		if e.card.Bounds().Y != content.entries[0].card.Bounds().Y {
			break
		}
		perRow++
	}
	if perRow < 3 {
		t.Errorf("%d card(s) per row, want at least 3", perRow)
	}
}

// The frame must not resize under the user as they type: searching down to a
// single result should leave the modal the same width it opened at.
func TestPickerModalWidthSurvivesANarrowSearch(t *testing.T) {
	content := newPicker(t)
	modal := newPageModal(content)
	modal.Show(1600, 1000)
	opened := modal.Bounds().W

	content.search.SetText("zzz no template matches this")
	content.populate(false)
	modal.Show(1600, 1000)

	if got := modal.Bounds().W; got != opened {
		t.Errorf("picker was %dpx wide, %dpx after a search that matched nothing", opened, got)
	}
}

// Generating with an empty description must explain itself, not file.
func TestGenerateRefusesAnEmptyBrief(t *testing.T) {
	d := newPicker(t)
	var filed int
	d.fileTask = func(context.Context, taskintake.Spec) (string, error) {
		filed++
		return "task-1", nil
	}
	var got GenerateRequest
	d.OnGenerate = func(r GenerateRequest) { got = r }

	d.search.SetText("   ")
	d.submitGenerate()
	d.Update()
	if filed != 0 {
		t.Error("filed a task with an empty brief")
	}
	if got.TaskID != "" {
		t.Error("reported a task that was never filed")
	}
	if !d.status.IsVisible() {
		t.Error("no explanation shown for an empty brief")
	}
}

// The description is the brief; the routing defaults mirror the assistant
// toolbar (page/build). A search that matches nothing leaves no pick, so
// the brief files template-free and layer 1 free-composes.
func TestGenerateFilesBriefWithoutTemplate(t *testing.T) {
	d := newPicker(t)
	var spec taskintake.Spec
	d.fileTask = func(_ context.Context, s taskintake.Spec) (string, error) {
		spec = s
		return "task-7", nil
	}
	var got GenerateRequest
	d.OnGenerate = func(r GenerateRequest) { got = r }

	d.search.SetText("zzz no template matches this")
	d.populate(false)
	if len(d.entries) != 0 {
		t.Fatalf("expected no matches, got %d cards", len(d.entries))
	}
	d.submitGenerate()
	waitGenerate(t, d, &got)

	if spec.Description != "zzz no template matches this" {
		t.Errorf("brief = %q", spec.Description)
	}
	if spec.Scope != "page" || spec.Skill != "build" {
		t.Errorf("routing = %s/%s, want page/build", spec.Scope, spec.Skill)
	}
	if got.TemplateID != "" {
		t.Errorf(" unmatched search carries template %q", got.TemplateID)
	}
	if got.TaskID != "task-7" {
		t.Errorf("task id = %q, want task-7", got.TaskID)
	}
}

// A picked layout card rides the brief as layer 1's preferred input.
func TestGenerateCarriesThePickedTemplate(t *testing.T) {
	d := newPicker(t)
	d.search.SetText("table")
	d.populate(false)
	tmplIdx := -1
	for i, e := range d.entries {
		if e.kind == NewPageTemplate {
			tmplIdx = i
			break
		}
	}
	if tmplIdx < 0 {
		t.Fatal("no template card to pick")
	}
	var spec taskintake.Spec
	d.fileTask = func(_ context.Context, s taskintake.Spec) (string, error) {
		spec = s
		return "task-8", nil
	}
	var got GenerateRequest
	d.OnGenerate = func(r GenerateRequest) { got = r }

	d.selectIndex(tmplIdx)
	d.submitGenerate()
	waitGenerate(t, d, &got)

	want := d.entries[tmplIdx].tmpl.ID
	if got.TemplateID != want {
		t.Errorf("template = %q, want %q", got.TemplateID, want)
	}
	if !strings.Contains(spec.Description, want) {
		t.Errorf("brief does not name template %q: %q", want, spec.Description)
	}
}

// A filing failure must surface in the dialog, not vanish into a goroutine.
func TestGenerateFailureShowsInDialog(t *testing.T) {
	d := newPicker(t)
	d.fileTask = func(context.Context, taskintake.Spec) (string, error) {
		return "", errGenerateTest("filing failed")
	}
	var got GenerateRequest
	d.OnGenerate = func(r GenerateRequest) { got = r }

	d.search.SetText("invoices")
	d.submitGenerate()
	waitGenerateDone(t, d)

	if got.TaskID != "" {
		t.Error("reported a task from a failed filing")
	}
	if !d.status.IsVisible() {
		t.Error("no explanation shown for a failed filing")
	}
}

type errGenerateTest string

func (e errGenerateTest) Error() string { return string(e) }

// waitGenerate drains posted filing results until OnGenerate fires.
func waitGenerate(t *testing.T, d *NewPageDialog, got *GenerateRequest) {
	t.Helper()
	waitGenerateDone(t, d)
	if got.TaskID == "" {
		t.Fatal("OnGenerate never fired")
	}
}

// waitGenerateDone drains until the in-flight filing settles.
func waitGenerateDone(t *testing.T, d *NewPageDialog) {
	t.Helper()
	for i := 0; i < 200; i++ {
		d.Update()
		if !d.generating {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("filing never settled")
}

// noNomination stubs the expert path off: these tests exercise the
// clarify-turn plumbing, not the nomination behind it, so they must not
// depend on (or reach) a configured expert endpoint.
func noNomination(context.Context, appsettings.Settings, string) (expert.Nomination, bool) {
	return expert.Nomination{}, false
}

// testSettings stubs the settings store: turns must never depend on the
// developer's real settings file.
func testSettings() appsettings.Settings { return appsettings.Settings{} }

// A chat send runs a model turn and appends the reply to the thread.
func TestClarifyAppendsTheReply(t *testing.T) {
	d := newPicker(t)
	d.nominate = noNomination
	d.loadSettings = testSettings
	var gotTask, gotSystem string
	d.chatRun = func(_ context.Context, _ []clarifyMessage, task, system string) (string, error) {
		gotTask, gotSystem = task, system
		return "How many invoices per day?", nil
	}

	d.submitClarify("invoices")
	waitClarify(t, d)

	if gotTask != "invoices" {
		t.Errorf("turn task = %q", gotTask)
	}
	if gotSystem == "" {
		t.Error("clarify turn ran with no system prompt")
	}
	msgs := d.chat.Messages()
	if len(msgs) != 2 || msgs[1].Role != inputs.ChatRoleAssistant ||
		msgs[1].Text != "How many invoices per day?" {
		t.Errorf("thread = %+v, want the user turn plus the reply", msgs)
	}
}

// "Use thread as brief" distills the thread into the search box and
// re-ranks the layout cards on it.
func TestDistillThreadSetsTheBrief(t *testing.T) {
	d := newPicker(t)
	d.nominate = noNomination
	d.loadSettings = testSettings
	d.chatRun = func(_ context.Context, _ []clarifyMessage, task, system string) (string, error) {
		if system == "" {
			t.Error("distill turn ran with no system prompt")
		}
		return "A table of invoices", nil
	}

	d.submitClarify("invoices")
	waitClarify(t, d)
	d.distillThread()
	waitClarify(t, d)

	if got := strings.TrimSpace(d.search.Text()); got != "A table of invoices" {
		t.Errorf("brief = %q", got)
	}
}

// A failed turn surfaces in the dialog, never as a chat bubble.
func TestClarifyFailureShowsInDialog(t *testing.T) {
	d := newPicker(t)
	d.nominate = noNomination
	d.loadSettings = testSettings
	d.chatRun = func(context.Context, []clarifyMessage, string, string) (string, error) {
		return "", errClarifyTest("no server")
	}
	d.submitClarify("invoices")
	waitClarify(t, d)

	for _, m := range d.chat.Messages() {
		if m.Role == inputs.ChatRoleAssistant {
			t.Error("a failed turn appended an assistant message")
		}
	}
	if !d.status.IsVisible() {
		t.Error("no explanation shown for a failed turn")
	}
}

type errClarifyTest string

func (e errClarifyTest) Error() string { return string(e) }

// TestNewPageDialog_FooterEmphasis pins the footer emphasis: Create is the
// single Filled primary, Create + connect data is the Outlined alternative,
// and Generate with AI and Use thread as brief are Text so the two AI-flow
// actions read as one tertiary cluster.
func TestNewPageDialog_FooterEmphasis(t *testing.T) {
	if theme.Active() == nil || theme.Active().Tokens.SpacingBase == 0 {
		theme.SetTheme(themes.Light())
	}
	d := unmountAtEnd(t, NewNewPageDialog())
	for _, tc := range []struct {
		id   string
		want theme.ButtonVariant
	}{
		{"new-page-create", theme.ButtonFilled},
		{"new-page-connect", theme.ButtonOutlined},
		{"new-page-generate", theme.ButtonText},
		{"new-page-use-thread", theme.ButtonText},
	} {
		b, ok := core.FindByID(d, tc.id).(*inputs.Button)
		if !ok || b == nil {
			t.Fatalf("%s button not found", tc.id)
		}
		if b.Variant != tc.want {
			t.Errorf("%s Variant = %v, want %v", tc.id, b.Variant, tc.want)
		}
	}
}

// waitClarify drains posted chat results until the turn settles.
func waitClarify(t *testing.T, d *NewPageDialog) {
	t.Helper()
	for i := 0; i < 200; i++ {
		d.Update()
		if !d.clarifying {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("chat turn never settled")
}

// TestNewPageDialog_NoIconButtonTooltipFindings pins the dialog clean of
// icon-button-tooltip: the hosted Chat's composer icon buttons (+, Compact,
// Stop, Send) each carry their verb as Tooltip from glimmer's wireComposer,
// so pagecheck must report no such finding for this file.
func TestNewPageDialog_NoIconButtonTooltipFindings(t *testing.T) {
	findings, err := pagecheck.CheckGlimmerFile("new_page_dialog.glimmer.go", pagecheck.DefaultPageW, pagecheck.DefaultPageH)
	if err != nil {
		t.Fatalf("CheckGlimmerFile new_page_dialog.glimmer.go: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleIconButtonTooltip {
			t.Errorf("icon-button-tooltip finding: [%s] %s", f.Rule, f.Message)
		}
	}
}
