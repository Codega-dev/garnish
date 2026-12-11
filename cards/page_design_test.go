package cards

import (
	"context"
	"image"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/core"
)

func altSource(recv, title, action string) string {
	return `package pagedesigntest

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (root *` + recv + `) Build() {
	title := inputs.NewLabel("title", "` + title + `")
	root.AddChild(title)
	ok := inputs.NewButton("ok", "` + action + `")
	root.AddChild(ok)
}
`
}

func fixtureBundle() pagedesign.Bundle {
	mk := func(id, base, baseKind, title, action string, kept, deleted, inserted int, coverage float64) pagedesign.Alternative {
		return pagedesign.Alternative{
			ID:       id,
			Base:     base,
			BaseKind: baseKind,
			Source:   altSource("Alt"+strings.TrimPrefix(id, "alt"), title, action),
			Summary: pagedesign.Summary{
				Kept: kept, Deleted: deleted, Replaced: 1, Inserted: inserted,
				Reused: 2, Coverage: coverage, Precision: 0.58,
			},
			KindLabel:    pagedesign.KindLabel{Declared: "settings", Classified: "settings", Confidence: 0.81},
			Placeholders: []string{"Search settings"},
		}
	}
	return pagedesign.Bundle{
		Ticket: "d-1",
		Round:  1,
		Brief: pagedesign.Brief{
			Kind: "settings",
			Regions: []pagedesign.BriefRegion{
				{Name: "main", Role: "main", Items: pagedesign.BriefItems{Headings: []string{"Search"}, Actions: []string{"Save"}}},
			},
		},
		Alts: []pagedesign.Alternative{
			mk("alt1", "web/settings/index", "settings", "Settings", "Save", 40, 3, 12, 1.0),
			mk("alt2", "web/prefs/index", "settings", "Preferences", "Apply", 38, 5, 14, 0.9),
			mk("alt3", "web/admin/index", "dashboard", "Admin", "Update", 30, 9, 18, 0.7),
		},
		Questions: []pagedesign.Question{
			{ID: "nav", Text: "Navigation as a drawer or a top bar?", Options: []pagedesign.QOption{
				{Value: "drawer", Label: "drawer"},
				{Value: "topbar", Label: "top bar"},
			}},
		},
		Timing: pagedesign.Timing{BriefS: 76, ModelS: 0.6},
	}
}

// fakePageClient records the calls the view's goroutines make. The record
// slices are written on those goroutines while the test polls them, so
// they sit under mu and tests read them through revises, briefs and
// approves.
type fakePageClient struct {
	mu        sync.Mutex
	reviseGot []pagedesign.Feedback
	briefGot  []pagedesign.Brief
	approveID []string
	next      pagedesign.Bundle
	approve   pagedesign.ApproveResult
	reviseErr error
}

func (f *fakePageClient) Bundle(context.Context, string, int) (pagedesign.Bundle, error) {
	return f.next, nil
}

func (f *fakePageClient) UpdateBrief(_ context.Context, _ string, brief pagedesign.Brief) (pagedesign.Bundle, error) {
	f.mu.Lock()
	f.briefGot = append(f.briefGot, brief)
	f.mu.Unlock()
	return f.nextOr(brief), nil
}

func (f *fakePageClient) Revise(_ context.Context, _ string, fb pagedesign.Feedback) (pagedesign.Bundle, error) {
	f.mu.Lock()
	f.reviseGot = append(f.reviseGot, fb)
	f.mu.Unlock()
	if f.reviseErr != nil {
		return pagedesign.Bundle{}, f.reviseErr
	}
	return f.nextOrKeep(), nil
}

func (f *fakePageClient) Approve(_ context.Context, _ string, alt string) (pagedesign.ApproveResult, error) {
	f.mu.Lock()
	f.approveID = append(f.approveID, alt)
	f.mu.Unlock()
	return f.approve, nil
}

func (f *fakePageClient) revises() []pagedesign.Feedback {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]pagedesign.Feedback(nil), f.reviseGot...)
}

func (f *fakePageClient) briefs() []pagedesign.Brief {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]pagedesign.Brief(nil), f.briefGot...)
}

func (f *fakePageClient) approves() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.approveID...)
}

func (f *fakePageClient) nextOr(brief pagedesign.Brief) pagedesign.Bundle {
	if len(f.next.Alts) == 0 {
		b := fixtureBundle()
		b.Brief = brief
		return b
	}
	return f.next
}

func (f *fakePageClient) nextOrKeep() pagedesign.Bundle {
	if len(f.next.Alts) == 0 {
		return fixtureBundle()
	}
	return f.next
}

// thumbMemoKey and thumbMemo hold one render per distinct alternative
// source for the whole test binary.
type thumbMemoKey struct {
	source string
	w, h   int
	dark   bool
}

type thumbMemo struct {
	img   image.Image
	rects []pagedesign.LayoutRect
	err   error
}

// The cards test binary renders each distinct alternative source once.
// pagedesign.RenderThumbnail leaves the page it materialised subscribed to
// theme changes, so every render of the committed real pages kept another
// 25-50 MB alive and lengthened every later SetTheme walk; dozens of views
// over the same three pages grew the binary past 2 GB, which a
// memory-capped gate throttles until the package times out. A render is a
// pure function of its arguments, so the memo changes no result.
func init() {
	render := renderThumbnail
	var mu sync.Mutex
	memo := map[thumbMemoKey]thumbMemo{}
	renderThumbnail = func(source string, w, h int, dark bool) (image.Image, []pagedesign.LayoutRect, error) {
		key := thumbMemoKey{source: source, w: w, h: h, dark: dark}
		mu.Lock()
		defer mu.Unlock()
		m, ok := memo[key]
		if !ok {
			m.img, m.rects, m.err = render(source, w, h, dark)
			memo[key] = m
		}
		return m.img, append([]pagedesign.LayoutRect(nil), m.rects...), m.err
	}
}

func testPageView(t *testing.T, b pagedesign.Bundle) (*PageDesignView, *fakePageClient) {
	t.Helper()
	useLightTheme()
	fake := &fakePageClient{}
	v := NewPageDesignView()
	// Unmounted at the end: a view keeps its theme hooks, and a hook keeps
	// the view and every thumbnail it rendered alive until the binary exits.
	t.Cleanup(func() { core.FireUnmount(v) })
	v.SetClient(fake)
	v.SetTicket("d-1", "review", b)
	return v, fake
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 200 && !cond(); i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if !cond() {
		t.Fatal("condition never held")
	}
}

// waitPump is waitFor for results a goroutine posts to the UI thread: the
// test goroutine acts as the UI thread and runs pump before each check.
func waitPump(t *testing.T, pump func(), cond func() bool) {
	t.Helper()
	waitFor(t, func() bool { pump(); return cond() })
}

// The three alternatives render as thumbnails with base page, base kind,
// counts and coverage; the picked one renders as a live tree.
func TestPageDesignView_RendersAlternativesAndLive(t *testing.T) {
	v, _ := testPageView(t, fixtureBundle())
	if got := v.Picked(); got != "alt1" {
		t.Fatalf("picked = %q, want alt1", got)
	}
	if v.liveHost == nil || len(v.liveHost.Children()) == 0 {
		t.Fatal("picked live tree not mounted")
	}
	if !strings.Contains(v.summary.Text, "coverage") && !strings.Contains(v.summary.Text, "kept") {
		t.Fatalf("summary = %q, want counts", v.summary.Text)
	}
	if !strings.Contains(v.kindLine.Text, "declared settings") || !strings.Contains(v.kindLine.Text, "0.81") {
		t.Fatalf("kind line = %q, want declared/classified with confidence", v.kindLine.Text)
	}
	if !strings.Contains(v.holds.Text, "[placeholder]") {
		t.Fatalf("placeholders = %q, want marked placeholder texts", v.holds.Text)
	}
}

// Clicking an alternative makes it the picked one.
func TestPageDesignView_PickAlternative(t *testing.T) {
	v, _ := testPageView(t, fixtureBundle())
	v.PickAlternative("alt2")
	if got := v.Picked(); got != "alt2" {
		t.Fatalf("picked = %q, want alt2", got)
	}
	v.PickAlternative("nope")
	if got := v.Picked(); got != "alt2" {
		t.Fatalf("picked = %q after unknown pick, want alt2", got)
	}
}

// Picking alternative 2 then Revise sends picked: alt2 with the pins and
// answers; the composer text rides along.
func TestPageDesignView_ReviseSendsPickedPinsAnswers(t *testing.T) {
	v, fake := testPageView(t, fixtureBundle())
	v.PickAlternative("alt2")
	v.SelectPin("title")
	v.AddPin("keep", "")
	v.SetAnswer("nav", "drawer")
	v.reviseIn.SetText("more contrast")
	fb, err := v.Revise()
	if err != nil {
		t.Fatal(err)
	}
	if fb.Picked != "alt2" {
		t.Fatalf("picked = %q, want alt2", fb.Picked)
	}
	if len(fb.Pins) != 1 || fb.Pins[0].ID != "title" || fb.Pins[0].Action != "keep" {
		t.Fatalf("pins = %+v, want the keep pin", fb.Pins)
	}
	if len(fb.Answers) != 1 || fb.Answers[0].Q != "nav" || fb.Answers[0].Choice != "drawer" {
		t.Fatalf("answers = %+v, want the nav answer", fb.Answers)
	}
	if fb.Revise != "more contrast" {
		t.Fatalf("revise = %q", fb.Revise)
	}
	waitFor(t, func() bool { return len(fake.revises()) == 1 })
	if got := fake.revises()[0].Picked; got != "alt2" {
		t.Fatalf("sent picked = %q, want alt2", got)
	}
}

// Change sends the chosen widget.
func TestPageDesignView_ChangePinSendsWidget(t *testing.T) {
	v, fake := testPageView(t, fixtureBundle())
	v.SelectPin("ok")
	opts := v.changeTo.Options()
	if len(opts) == 0 {
		t.Fatal("no widget pick options")
	}
	v.changeTo.Selected = 0
	v.AddPin("change", "")
	waitFor(t, func() bool { return len(v.Pins()) == 1 })
	pin := v.Pins()[0]
	if pin.Action != "change" || pin.Widget != opts[0] {
		t.Fatalf("pin = %+v, want change to %q", pin, opts[0])
	}
	fb, err := v.Revise()
	if err != nil {
		t.Fatal(err)
	}
	_ = fb
	waitFor(t, func() bool { return len(fake.revises()) == 1 })
	got := fake.revises()[0].Pins
	if len(got) != 1 || got[0].Widget == "" {
		t.Fatalf("sent pins = %+v, want the chosen widget", got)
	}
}

// Regenerate sends the edited brief: the kind pick plus the region items.
func TestPageDesignView_RegenerateSendsEditedBrief(t *testing.T) {
	v, fake := testPageView(t, fixtureBundle())
	v.kindPick.Selected = 0
	kind := v.kindPick.Options()[0]
	v.Regenerate()
	waitFor(t, func() bool { return len(fake.briefs()) == 1 })
	sent := fake.briefs()[0]
	if sent.Kind != kind {
		t.Fatalf("brief kind = %q, want %q", sent.Kind, kind)
	}
	if len(sent.Regions) == 0 || sent.Regions[0].Items.ItemCount() == 0 {
		t.Fatalf("brief regions = %+v, want the item chips", sent.Regions)
	}
}

// Approve then Open in canvas opens the written path.
func TestPageDesignView_ApproveThenOpen(t *testing.T) {
	v, fake := testPageView(t, fixtureBundle())
	fake.approve = pagedesign.ApproveResult{Build: "build/d1", Path: "pages/settings.glimmer.go"}
	var opened []string
	v.OnOpenCanvas = func(path string) { opened = append(opened, path) }
	if err := v.Approve(); err != nil {
		t.Fatal(err)
	}
	waitPump(t, v.update, func() bool { return v.WrittenPath() == "pages/settings.glimmer.go" })
	if got := fake.approves(); len(got) != 1 || got[0] != "alt1" {
		t.Fatalf("approve alts = %q, want the picked alt1 once", got)
	}
	v.OpenInCanvas()
	if len(opened) != 1 || opened[0] != "pages/settings.glimmer.go" {
		t.Fatalf("opened = %v", opened)
	}
}

// While a round runs the view shows progress and the actions disappear —
// absent, never greyed.
func TestPageDesignView_BusyHidesActions(t *testing.T) {
	v, _ := testPageView(t, fixtureBundle())
	v.SetBusy(true)
	if !v.progress.Base().IsVisible() {
		t.Error("progress not shown while busy")
	}
	if v.reviseBtn.Base().IsVisible() || v.approveBtn.Base().IsVisible() || v.regenBtn.Base().IsVisible() {
		t.Error("actions visible while busy — they must be absent")
	}
	v.SetBusy(false)
	if !v.reviseBtn.Base().IsVisible() || !v.approveBtn.Base().IsVisible() {
		t.Error("actions not restored after the round")
	}
}
