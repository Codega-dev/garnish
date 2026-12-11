package cards

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// realBundle loads the committed generation of the dashboard brief
// (cards/testdata/pagedesign_real: three alternatives of the Go page model
// plus the brief v3) into a Bundle the way mci.page.bundle delivers it:
// alts[].source, summary, placeholders, anatomy, provenance, check, brief.
func realBundle(t testing.TB) pagedesign.Bundle {
	t.Helper()
	dir := filepath.Join("testdata", "pagedesign_real")
	read := func(parts ...string) []byte {
		raw, err := os.ReadFile(filepath.Join(append([]string{dir}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	var b pagedesign.Bundle
	b.Ticket, b.Round, b.Rounds = "d-1", 1, 1
	if err := json.Unmarshal(read("brief.json"), &b.Brief); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"alt1", "alt2", "alt3"} {
		alt := pagedesign.Alternative{
			ID:         id,
			Source:     string(read(id, "page.glimmer.go")),
			Anatomy:    read(id, "anatomy.json"),
			Check:      read(id, "check.json"),
			Provenance: read(id, "provenance.json"),
		}
		if err := json.Unmarshal(read(id, "summary.json"), &alt.Summary); err != nil {
			t.Fatal(err)
		}
		var meta struct {
			BasePage string `json:"base_page"`
			BaseKind string `json:"base_kind"`
		}
		_ = json.Unmarshal(read(id, "summary.json"), &meta)
		alt.Base, alt.BaseKind = meta.BasePage, meta.BaseKind
		var holds []struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(read(id, "placeholders.json"), &holds); err != nil {
			t.Fatal(err)
		}
		for _, h := range holds {
			alt.Placeholders = append(alt.Placeholders, h.Text)
		}
		alt.KindLabel = pagedesign.KindLabel{Declared: b.Brief.Kind, Classified: meta.BaseKind, Confidence: 0.81}
		b.Alts = append(b.Alts, alt)
	}
	return b
}

func realView(t *testing.T) (*PageDesignView, *fakePageClient) {
	t.Helper()
	v, fake := testPageView(t, realBundle(t))
	return v, fake
}

func layoutReal(v *PageDesignView) {
	const w = 1200
	sz := v.Measure(render.Constraints{MaxW: w, MaxH: 100000})
	v.Layout(render.Rect{X: 0, Y: 0, W: w, H: sz.H})
}

func walkWidgets(w core.Widget, fn func(core.Widget)) {
	if w == nil {
		return
	}
	fn(w)
	for _, c := range w.Children() {
		walkWidgets(c, fn)
	}
}

// The picked live tree is laid out at the overlay's width and its own
// natural height: no Label is squeezed below its text height, and the
// chart carries preview frames like the thumbnail path's.
func TestReal_LiveTreeNaturalHeightAndPreviewData(t *testing.T) {
	v, _ := realView(t)
	layoutReal(v)
	content := v.Overlay().Content()
	if content == nil {
		t.Fatal("no live tree")
	}
	labels, nCharts := 0, 0
	walkWidgets(content, func(w core.Widget) {
		switch x := w.(type) {
		case *inputs.Label:
			if !x.Base().IsVisible() || strings.TrimSpace(x.Text) == "" {
				return
			}
			labels++
			b := x.Bounds()
			want := x.Measure(render.Constraints{MaxW: b.W}).H
			if b.H < want || b.H < 10 {
				t.Errorf("label %q (%s) is %d tall, want at least its text height %d", x.Text, x.ID(), b.H, want)
			}
		case *charts.Chart:
			nCharts++
			if len(x.Frames()) == 0 {
				t.Errorf("chart %s has no preview frames", x.ID())
			}
		}
	})
	if labels < 4 || nCharts != 1 {
		t.Fatalf("labels = %d, charts = %d, want the page's labels and its chart", labels, nCharts)
	}
	cr := v.Overlay().ContentRect()
	if cr.W != 1200-2*0 && cr.W < 1000 {
		t.Errorf("content rect %+v is not the column width", cr)
	}
	// The same source materialised for a thumbnail previews the same way.
	reg := catalog.New()
	doc, err := goread.ParseSource("alt1.glimmer.go", []byte(v.bundle.Alts[0].Source), reg)
	if err != nil {
		t.Fatal(err)
	}
	ref := Materialize(reg, doc)
	core.PreviewTree(ref)
	var want int
	walkWidgets(ref, func(w core.Widget) {
		if c, ok := w.(*charts.Chart); ok {
			want = len(c.Frames())
		}
	})
	walkWidgets(content, func(w core.Widget) {
		if c, ok := w.(*charts.Chart); ok && len(c.Frames()) != want {
			t.Errorf("chart frames = %d, thumbnail path has %d", len(c.Frames()), want)
		}
	})
}

// Thumbnails are scaled renders of the whole page, not crops.
func TestReal_ThumbnailsAreWholePages(t *testing.T) {
	b := realBundle(t)
	for _, alt := range b.Alts {
		img, rects, err := renderThumbnail(alt.Source, pagedesign.ThumbW, pagedesign.ThumbH, false)
		if err != nil {
			t.Fatalf("%s: %v", alt.ID, err)
		}
		if bd := img.Bounds(); bd.Dx() != pagedesign.ThumbW || bd.Dy() != pagedesign.ThumbH {
			t.Fatalf("%s thumbnail %v, want %dx%d", alt.ID, bd, pagedesign.ThumbW, pagedesign.ThumbH)
		}
		maxR, maxB := 0.0, 0.0
		for _, r := range rects {
			maxR, maxB = math.Max(maxR, r.X+r.W), math.Max(maxB, r.Y+r.H)
		}
		if maxR <= pagedesign.ThumbW || maxB <= pagedesign.ThumbH {
			t.Errorf("%s layout rects span %.0fx%.0f, want more than the top-left %dx%d of the page", alt.ID, maxR, maxB, pagedesign.ThumbW, pagedesign.ThumbH)
		}
	}
}

// chipsOf returns the chip labels of every region box (sections apart).
func regionChips(v *PageDesignView) map[string][]*inputs.Chip {
	out := map[string][]*inputs.Chip{}
	for _, box := range v.regions.Children() {
		for _, c := range box.Children() {
			if cc, ok := c.(*inputs.Container); ok && strings.Contains(cc.ID(), "-chips-") {
				for _, k := range cc.Children() {
					out[box.ID()] = append(out[box.ID()], k.(*inputs.Chip))
				}
			}
		}
	}
	return out
}

func TestReal_BriefCardChipsPerItem(t *testing.T) {
	v, _ := realView(t)
	boxes := v.regions.Children()
	if len(boxes) != 2 {
		t.Fatalf("regions = %d, want 2", len(boxes))
	}
	chips := regionChips(v)
	if n := len(chips[boxes[0].ID()]); n != 3 {
		t.Errorf("header region chips = %d, want 1+1+1", n)
	}
	if n := len(chips[boxes[1].ID()]); n != 6 {
		t.Errorf("main region chips = %d, want 3+1+1+1", n)
	}
	var labels []string
	for _, c := range chips[boxes[1].ID()] {
		labels = append(labels, c.Text)
		if !c.Deletable || strings.Contains(c.Text, "✕") {
			t.Errorf("chip %q: Deletable=%v, want a deletable chip without ✕ text", c.Text, c.Deletable)
		}
	}
	for _, want := range []string{"Open tickets", "View all tickets", "table · 5 columns · 10 rows", "1 chart"} {
		found := false
		for _, l := range labels {
			found = found || l == want
		}
		if !found {
			t.Errorf("main chips %v lack %q", labels, want)
		}
	}
	hc := chips[boxes[0].ID()]
	if hc[1].Text != "Search · search" {
		t.Errorf("field chip = %q, want caption · type", hc[1].Text)
	}
}

func asAny(t *testing.T, raw []byte) any {
	t.Helper()
	var x any
	if err := json.Unmarshal(raw, &x); err != nil {
		t.Fatal(err)
	}
	return x
}

func TestReal_RegenerateUneditedSendsReceivedBrief(t *testing.T) {
	v, fake := realView(t)
	v.Regenerate()
	waitFor(t, func() bool { return len(fake.briefs()) == 1 })
	got, _ := json.Marshal(fake.briefs()[0])
	want, err := os.ReadFile(filepath.Join("testdata", "pagedesign_real", "brief.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(asAny(t, got), asAny(t, want)) {
		t.Fatalf("regenerate sent a different brief:\n%s\nwant\n%s", got, want)
	}
}

// Removing the list chip removes exactly that list.
func TestReal_RemovingListChipSendsBriefMinusList(t *testing.T) {
	v, fake := realView(t)
	boxes := v.regions.Children()
	var list *inputs.Chip
	for _, c := range regionChips(v)[boxes[1].ID()] {
		if strings.HasPrefix(c.Text, "table") {
			list = c
		}
	}
	if list == nil {
		t.Fatal("no list chip")
	}
	layoutReal(v)
	clickChipDelete(list)
	v.Regenerate()
	waitFor(t, func() bool { return len(fake.briefs()) == 1 })
	got, _ := json.Marshal(fake.briefs()[0])
	want, _ := os.ReadFile(filepath.Join("testdata", "pagedesign_real", "brief.json"))
	wantAny := asAny(t, want).(map[string]any)
	main := wantAny["regions"].([]any)[1].(map[string]any)["items"].(map[string]any)
	main["lists"] = []any{}
	if !reflect.DeepEqual(asAny(t, got), wantAny) {
		t.Fatalf("brief after removing the list:\n%s", got)
	}
}

func clickChipDelete(c *inputs.Chip) {
	b := c.Bounds()
	c.Base().OnClick(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: render.Point{X: b.X + b.W - 10, Y: b.Y + b.H/2}})
}

func TestReal_PinChipDeleteRemovesPin(t *testing.T) {
	v, _ := realView(t)
	v.SelectPin("page-9")
	v.AddPin("keep", "")
	if len(v.Pins()) != 1 {
		t.Fatal("pin not added")
	}
	layoutReal(v)
	var chip *inputs.Chip
	for _, c := range v.pinBox.Children() {
		chip, _ = c.(*inputs.Chip)
	}
	if chip == nil || !chip.Deletable || strings.Contains(chip.Text, "✕") {
		t.Fatalf("pin chip = %+v, want a deletable chip without ✕", chip)
	}
	clickChipDelete(chip)
	if len(v.Pins()) != 0 {
		t.Fatalf("pins = %v, want the pin removed", v.Pins())
	}
	if v.pinsTitle.Base().IsVisible() {
		t.Error("Pins title still shown with no pins")
	}
}

func TestReal_AddItemRule(t *testing.T) {
	r := &pagedesign.BriefRegion{Items: pagedesign.BriefItems{Actions: []string{"View all tickets"}}}
	addToRegion(r, "Email: text")
	addToRegion(r, "View reports")
	addToRegion(r, "Recent activity")
	addToRegion(r, "Size: huge")
	if len(r.Items.Fields) != 1 || r.Items.Fields[0].Caption != "Email" {
		t.Errorf("fields = %+v", r.Items.Fields)
	}
	if len(r.Items.Actions) != 2 || r.Items.Actions[1] != "View reports" {
		t.Errorf("actions = %v", r.Items.Actions)
	}
	if len(r.Items.Headings) != 2 || r.Items.Headings[1] != "Size: huge" {
		t.Errorf("headings = %v", r.Items.Headings)
	}
}

func TestReal_EmptyPinsAndQuestionsTitlesAbsent(t *testing.T) {
	v, _ := realView(t)
	if v.pinsTitle.Base().IsVisible() || v.questTitle.Base().IsVisible() {
		t.Error("Pins / Questions titles shown over empty lists")
	}
}

// A picked alternative that does not parse shows its message in the view.
func TestReal_ParseFailureIsVisible(t *testing.T) {
	b := realBundle(t)
	b.Alts[0].Source = "package x\n\nfunc (root *Alt1) Build() {\n\troot.AddChild(\n"
	v, _ := testPageView(t, b)
	if !strings.Contains(v.Status(), "did not parse") {
		t.Fatalf("status = %q, want the parse failure", v.Status())
	}
	if !v.status.Base().IsVisible() || !v.status.Open {
		t.Error("status list hidden while it has a message")
	}
	if !v.liveNote.Base().IsVisible() || !strings.Contains(v.liveNote.Text, "did not parse") {
		t.Error("live host shows no notice in place of the tree")
	}
	v.PickAlternative("alt2")
	if v.liveNote.Base().IsVisible() || !v.overlay.Base().IsVisible() {
		t.Error("notice not replaced by the tree after picking a good alternative")
	}
}

func TestReal_SendFailureIsVisible(t *testing.T) {
	v, fake := realView(t)
	fake.reviseErr = errors.New("boom")
	_, _ = v.Revise()
	waitPump(t, v.update, func() bool { return v.Status() != "" })
	if !strings.Contains(v.Status(), "boom") || !v.status.Base().IsVisible() {
		t.Fatalf("status = %q visible=%v", v.Status(), v.status.Base().IsVisible())
	}
}
