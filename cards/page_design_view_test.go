package cards

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// collectChildIDs walks the widget tree under root and returns every
// descendant id.
func collectChildIDs(root core.Widget) map[string]bool {
	out := map[string]bool{}
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil {
			return
		}
		out[w.ID()] = true
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(root)
	return out
}

func countChildrenByPrefix(ids map[string]bool, prefix string) int {
	n := 0
	for id := range ids {
		if len(id) >= len(prefix) && id[:len(prefix)] == prefix {
			n++
		}
	}
	return n
}

// The converted view declares the same child ids for a representative
// bundle: the static skeleton from Build plus one stamped row per
// alternative, region, pin, question and annotation.
func TestPageDesignView_ChildIDs(t *testing.T) {
	useLightTheme()
	b := fixtureBundle()
	b.Annotations = []pagedesign.Annotation{
		annComment("c-1", "amy", "fix this", PreviewScope("alt1"), 1,
			inputs.ToolPen, []inputs.Point{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}}, nil, false),
	}
	v := NewPageDesignView()
	v.SetClient(&fakePageClient{})
	v.SetTicket("d-1", "review", b)
	v.SelectPin("title")
	v.AddPin("keep", "")
	v.SetAnswer("nav", "drawer")

	ids := collectChildIDs(v)
	for _, want := range []string{
		// Static skeleton from Build.
		"pd-title", "pd-subhead", "pd-progress", "pd-alts-title", "pd-alts",
		"pd-live-title", "pd-tools", "pd-live", "pd-overlay", "pd-live-note",
		"pd-summary", "pd-kind", "pd-placeholders",
		"pd-brief-title", "pd-brief", "pd-kind-pick", "pd-kind-seen", "pd-regions",
		"pd-add-item-row", "pd-add-item", "pd-add-item-btn", "pd-regen",
		"pd-pins-title", "pd-pins", "pd-selected", "pd-pin-row",
		"pd-pin-keep", "pd-pin-remove", "pd-pin-widget", "pd-pin-change",
		"pd-questions-title", "pd-questions",
		"pd-revise-text", "pd-actions", "pd-revise", "pd-approve", "pd-open-canvas", "pd-status",
		// Three declared alternative cards.
		"pd-alt-1", "pd-alt-1-thumb", "pd-alt-1-info",
		"pd-alt-1-pick", "pd-alt-1-pickrow",
		"pd-alt-2", "pd-alt-3",
		// One stamped row for the brief region: its name and chip input.
		"pd-region", "pd-region-indent", "pd-region-body", "pd-region-name",
		"pd-region-items", "pd-region-items-chip-0", "pd-region-items-chip-1",
		// The keep pin stamped as a chip.
		"page-design-pin-title",
		// One stamped row for the question: its label and single-select.
		"pd-question", "pd-question-text", "pd-question-answer",
	} {
		if !ids[want] {
			t.Errorf("child id %q missing after SetTicket", want)
		}
	}
	altsHost := findWidgetByID(v, "pd-alts")
	nVis := 0
	for _, c := range altsHost.Children() {
		if c.Base().IsVisible() {
			nVis++
		}
	}
	if nVis != 3 {
		t.Errorf("visible alternative cards = %d, want 3", nVis)
	}
	if n := len(v.pinBox.Children()); n != 1 {
		t.Errorf("pin chips = %d, want 1", n)
	}
	if n := len(v.questBox.Children()); n != 1 {
		t.Errorf("question rows = %d, want 1 stamped row", n)
	}
	// There is no Annotations section: a note is written on its mark.
	for id := range ids {
		if strings.HasPrefix(id, "pd-annotate") || strings.HasPrefix(id, "page-design-ann-") {
			t.Errorf("annotations panel id %q survives — a note lives on its mark", id)
		}
	}
	if got := len(v.Overlay().Strokes()); got != 1 {
		t.Errorf("overlay strokes = %d, want the open note's mark", got)
	}

	// Clearing the ticket drops the stamped rows but keeps the skeleton.
	v.SetTicket("", "review", b)
	ids = collectChildIDs(v)
	if !ids["pd-alts"] || !ids["pd-regions"] || !ids["pd-questions"] {
		t.Error("stamped hosts missing after clear — the skeleton must stay")
	}
	if findWidgetByID(v, "pd-alt-1").Base().IsVisible() || ids["page-design-pin-title"] || ids["pd-question"] {
		t.Error("stamped rows survive a clear — SetTicket with no bundle must clear")
	}
}

// The regions host stamps one row per region and section in brief order:
// the region's row first, then each of its sections. A section row indents;
// a region row does not. Chips carry the region's items as labels, and a
// repeated label carries a count suffix so chip values never repeat.
func TestPageDesignView_BriefRowsFollowBundle(t *testing.T) {
	useLightTheme()
	b := fixtureBundle()
	b.Brief.Regions = []pagedesign.BriefRegion{
		{Name: "header", Role: "header", Items: pagedesign.BriefItems{Headings: []string{"Top"}}},
		{Name: "main", Role: "main", Items: pagedesign.BriefItems{Actions: []string{"Save", "Save"}},
			Sections: []pagedesign.BriefRegion{
				{Name: "aside", Role: "aside", Items: pagedesign.BriefItems{Headings: []string{"Aside"}}},
			}},
	}
	v := NewPageDesignView()
	v.SetClient(&fakePageClient{})
	v.SetTicket("d-1", "review", b)

	rows := v.regions.Children()
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3: the plain region, the region with a section, the section", len(rows))
	}
	names := []string{"header", "main", "aside"}
	chips := [][]string{{"Top"}, {"Save", "Save (2)"}, {"Aside"}}
	indented := []bool{false, false, true}
	for i, row := range rows {
		name, _ := core.FindByID(row, "pd-region-name").(*inputs.Label)
		if name == nil {
			t.Fatalf("row %d has no name label", i)
		}
		if name.Text != names[i] {
			t.Errorf("row %d name = %q, want %q", i, name.Text, names[i])
		}
		in, _ := core.FindByID(row, "pd-region-items").(*inputs.ChipInput)
		if in == nil {
			t.Fatalf("row %d has no chip input", i)
		}
		if got := in.Values(); !reflect.DeepEqual(got, chips[i]) {
			t.Errorf("row %d chips = %v, want %v", i, got, chips[i])
		}
		indent, _ := core.FindByID(row, "pd-region-indent").(*inputs.Label)
		if indent == nil {
			t.Fatalf("row %d has no indent label", i)
		}
		if indent.Base().IsVisible() != indented[i] {
			t.Errorf("row %d indent visible = %v, want %v", i, indent.Base().IsVisible(), indented[i])
		}
	}
}

// The questions host stamps one row per question with options: the text,
// the option labels, and the stored answer's label selected. A question
// without options builds no row; with none left the host hides.
func TestPageDesignView_QuestionRowsFollowBundle(t *testing.T) {
	useLightTheme()
	b := fixtureBundle()
	b.Questions = []pagedesign.Question{
		{ID: "nav", Text: "Drawer or bar?", Options: []pagedesign.QOption{
			{Value: "drawer", Label: "drawer"},
			{Value: "topbar", Label: "top bar"},
		}},
		{ID: "plain", Text: "No options here"},
	}
	v := NewPageDesignView()
	v.SetClient(&fakePageClient{})
	v.SetTicket("d-1", "review", b)

	radio := questionRadio(t, v)
	text, _ := core.FindByID(v.questBox.Children()[0], "pd-question-text").(*inputs.Label)
	if text == nil {
		t.Fatal("question row has no text label")
	}
	if text.Text != "Drawer or bar?" {
		t.Errorf("question text = %q, want the question's text", text.Text)
	}
	if got := radio.Options; !reflect.DeepEqual(got, []string{"drawer", "top bar"}) {
		t.Errorf("radio options = %v, want the option labels", got)
	}
	if radio.Value() != "" {
		t.Errorf("radio value = %q, want nothing selected before an answer", radio.Value())
	}
	v.SetAnswer("nav", "topbar")
	// The reseed restamps the row, so the radio is a fresh instance.
	radio = questionRadio(t, v)
	if radio.Value() != "top bar" {
		t.Errorf("radio value = %q, want the answered option's label", radio.Value())
	}
	b.Questions = nil
	v.SetTicket("d-1", "review", b)
	if n := len(v.questBox.Children()); n != 0 {
		t.Errorf("question rows = %d, want none without questions", n)
	}
	if v.questBox.Base().IsVisible() || v.questTitle.Base().IsVisible() {
		t.Error("questions host or title visible with no questions")
	}
}

// questionRadio returns the single stamped question row's radio.
func questionRadio(t *testing.T, v *PageDesignView) *inputs.RadioButton {
	t.Helper()
	rows := v.questBox.Children()
	if len(rows) != 1 {
		t.Fatalf("question rows = %d, want 1", len(rows))
	}
	radio, _ := core.FindByID(rows[0], "pd-question-answer").(*inputs.RadioButton)
	if radio == nil {
		t.Fatal("question row has no radio")
	}
	return radio
}

func TestPageDesignView_AlternativeSlots(t *testing.T) {
	useLightTheme()
	b := fixtureBundle()
	v := NewPageDesignView()
	v.SetClient(&fakePageClient{})
	v.SetTicket("d-1", "review", b)
	if !findWidgetByID(v, "pd-alts").Base().IsVisible() {
		t.Error("pd-alts hidden with three alternatives")
	}
	for i, alt := range b.Alts {
		card := fmt.Sprintf("pd-alt-%d", i+1)
		if !findWidgetByID(v, card).Base().IsVisible() {
			t.Errorf("%s hidden, want visible", card)
		}
		info, _ := findWidgetByID(v, card+"-info").(*inputs.Label)
		if info == nil {
			t.Fatalf("%s-info missing", card)
		}
		if want := altCaption(alt); info.Text != want {
			t.Errorf("%s-info = %q, want %q", card, info.Text, want)
		}
		pick, _ := findWidgetByID(v, card+"-pick").(*inputs.Button)
		if pick == nil {
			t.Fatalf("%s-pick missing", card)
		}
		if want := "Pick " + alt.ID; pick.Text != want {
			t.Errorf("%s-pick = %q, want %q", card, pick.Text, want)
		}
		thumb, _ := findWidgetByID(v, card+"-thumb").(*inputs.Image)
		if thumb == nil {
			t.Fatalf("%s-thumb missing", card)
		}
		if thumb.Source == nil {
			t.Errorf("%s-thumb has no Source", card)
		}
		if !thumb.Base().IsVisible() {
			t.Errorf("%s-thumb hidden, want visible", card)
		}
	}
	pick2, _ := findWidgetByID(v, "pd-alt-2-pick").(*inputs.Button)
	if pick2 == nil {
		t.Fatal("pd-alt-2-pick missing")
	}
	pick2.TriggerClick()
	if got := v.Picked(); got != "alt2" {
		t.Fatalf("picked = %q, want alt2", got)
	}
	one := b
	one.Alts = b.Alts[:1]
	v.SetTicket("d-1", "review", one)
	if !findWidgetByID(v, "pd-alt-1").Base().IsVisible() {
		t.Error("pd-alt-1 hidden with one alternative")
	}
	if findWidgetByID(v, "pd-alt-2").Base().IsVisible() || findWidgetByID(v, "pd-alt-3").Base().IsVisible() {
		t.Error("pd-alt-2/3 visible with one alternative")
	}
	v.SetTicket("", "review", b)
	if findWidgetByID(v, "pd-alts").Base().IsVisible() {
		t.Error("pd-alts visible after clear")
	}
	for _, card := range []string{"pd-alt-1", "pd-alt-2", "pd-alt-3"} {
		if findWidgetByID(v, card).Base().IsVisible() {
			t.Errorf("%s visible after clear", card)
		}
	}
}
