package cards

import (
	"fmt"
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
		// One stamped box for the brief region with its chips.
		"page-design-region-main-0", "page-design-region-name-main-0",
		"page-design-chips-main-0", "page-design-item-main-0-heading-0",
		"page-design-itemrow-main-0", "page-design-itementry-main-0", "page-design-itemadd-main-0",
		// The keep pin stamped as a chip.
		"page-design-pin-title",
		// The flat question label plus single-select.
		"page-design-q-nav", "page-design-qa-nav",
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
	if n := len(v.questBox.Children()); n != 2 {
		t.Errorf("question rows = %d, want label plus radio", n)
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
	if findWidgetByID(v, "pd-alt-1").Base().IsVisible() || ids["page-design-pin-title"] || ids["page-design-q-nav"] {
		t.Error("stamped rows survive a clear — SetTicket with no bundle must clear")
	}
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
