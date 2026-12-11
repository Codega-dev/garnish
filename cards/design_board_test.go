package cards

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"
	"testing"

	"example.com/garnish/app/designs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

type fakeDesignClient struct {
	mu       sync.Mutex
	bundle   designs.Bundle
	revised  []string
	picked   []string
	approved []string
	// calls logs SaveBrief and Revise in call order; saved holds each
	// SaveBrief as id|text and saveErr fails them.
	calls   []string
	saved   []string
	saveErr error
	// onRevise runs at the start of each Revise, outside the lock: tests
	// observe what had landed by the time the revise was sent.
	onRevise func()
}

func (f *fakeDesignClient) SaveBrief(_ context.Context, id, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "save")
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saved = append(f.saved, id+"|"+text)
	f.bundle.Description = text
	// mci reports the brief differs from the last round's.
	f.bundle.BriefChanged = true
	return nil
}

func (f *fakeDesignClient) Bundle(context.Context, string) (designs.Bundle, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bundle, nil
}

func (f *fakeDesignClient) Revise(_ context.Context, id, text, picked string) (string, error) {
	f.mu.Lock()
	hook := f.onRevise
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "revise")
	f.revised = append(f.revised, id+"|"+text)
	f.picked = append(f.picked, picked)
	f.bundle.State = "designing"
	f.bundle.Running = &designs.Running{State: "designing", Step: "round"}
	return "designing", nil
}

func (f *fakeDesignClient) Approve(_ context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.approved = append(f.approved, id)
	f.bundle.State = "building"
	return "building", nil
}

// boardPNGs memoises boardPNG per colour: painting and PNG-encoding a
// 320x200 board dominated the design-board tests, and the bytes are a pure
// function of the colour. Callers get their own copy.
var (
	boardPNGMu    sync.Mutex
	boardPNGCache = map[color.RGBA][]byte{}
)

func boardPNG(c color.Color) []byte {
	key := color.RGBAModel.Convert(c).(color.RGBA)
	boardPNGMu.Lock()
	defer boardPNGMu.Unlock()
	raw, ok := boardPNGCache[key]
	if !ok {
		img := image.NewRGBA(image.Rect(0, 0, 320, 200))
		draw.Draw(img, img.Bounds(), &image.Uniform{C: key}, image.Point{}, draw.Src)
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		raw = buf.Bytes()
		boardPNGCache[key] = raw
	}
	return append([]byte(nil), raw...)
}

func widgetBundle() designs.Bundle {
	return designs.Bundle{
		TicketID: "w-1", Name: "stat-tile", Kind: "widget", Repo: "glimmer", State: "review",
		CanvasURL:   "https://canvas.example/stat-tile",
		Description: "A stat tile with a delta.",
		Boards: []designs.Board{
			{ID: "tile-light", Title: "Light", W: 320, H: 200, PNG: boardPNG(color.RGBA{200, 220, 255, 255})},
			{ID: "tile-dark", Title: "Dark", W: 320, H: 200, PNG: boardPNG(color.RGBA{20, 30, 60, 255})},
		},
		Questions: []string{"Should the delta be colored?"},
		Decisions: []string{"Delta uses Success/Error tone"},
		Gaps:      []string{"No sparkline widget in the catalog"},
	}
}

func testBoardView(t *testing.T, b designs.Bundle) (*DesignBoardView, *fakeDesignClient, *fakePoster) {
	t.Helper()
	useLightTheme()
	fake := &fakeDesignClient{bundle: b}
	poster := &fakePoster{}
	v := NewDesignBoardView()
	// Unmounted at the end, so its theme hooks do not keep it alive.
	t.Cleanup(func() { core.FireUnmount(v) })
	v.SetClient(fake)
	v.SetPoster(poster)
	v.SetBundle(b.TicketID, b)
	return v, fake, poster
}

func TestDesignBoardView_TwoBoardsAndPick(t *testing.T) {
	v, fake, _ := testBoardView(t, widgetBundle())
	if v.BoardCount() != 2 {
		t.Fatalf("tabs = %d, want 2", v.BoardCount())
	}
	// Brief first, then one tab per board, labelled with the board's title.
	for i, want := range []string{"Brief", "Light", "Dark"} {
		btn := v.tabs.HeaderButton(i)
		if btn == nil || btn.Text != want {
			t.Fatalf("tab %d label = %q, want %q", i, btn.Text, want)
		}
	}
	// The bundle names no pick, so the first board is the active tab.
	if v.Picked() != "tile-light" {
		t.Fatalf("picked = %q", v.Picked())
	}
	if v.tabs.Active() != v.tabs.IndexOfTabKey("tile-light") {
		t.Fatalf("active tab = %d, want the tile-light tab", v.tabs.Active())
	}
	first := v.Overlay().Content()
	v.PickBoard("tile-dark")
	if v.Picked() != "tile-dark" {
		t.Fatalf("picked = %q", v.Picked())
	}
	if v.tabs.Active() != v.tabs.IndexOfTabKey("tile-dark") {
		t.Fatalf("active tab = %d, want the tile-dark tab after PickBoard", v.tabs.Active())
	}
	img, ok := v.Overlay().Content().(*inputs.Image)
	if !ok || img == nil || img == first {
		t.Fatalf("overlay content = %T, want the second board's Image", v.Overlay().Content())
	}
	if img.ID() != "db-board-image-tile-dark" {
		t.Fatalf("image id = %q", img.ID())
	}
	// Selecting the other tab through the TabView (the way a click does)
	// picks that board, and Revise then sends its id.
	v.tabs.Select(v.tabs.IndexOfTabKey("tile-light"))
	if v.Picked() != "tile-light" {
		t.Fatalf("picked = %q after tab select, want tile-light", v.Picked())
	}
	v.reviseIn.SetText("bigger number")
	v.Revise()
	waitFor(t, func() bool { fake.mu.Lock(); defer fake.mu.Unlock(); return len(fake.revised) == 1 })
	if fake.picked[0] != "tile-light" {
		t.Fatalf("revise picked = %v, want tile-light", fake.picked)
	}
}

// A drawn mark posts at once with scope board and the board id, no text
// and no box; clicking it opens the box (caption "Note N", empty text).
func TestDesignBoardView_StrokePostsBoardScope(t *testing.T) {
	v, _, poster := testBoardView(t, widgetBundle())
	v.Measure(render.Constraints{MaxW: 1200, MaxH: 4000})
	v.Layout(render.Rect{W: 1200, H: 4000})
	v.PickBoard("tile-dark")
	mark := v.CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.2, Y: 0.2}, {X: 0.4, Y: 0.4}})
	if open, _ := v.NoteOpen(); open {
		t.Fatal("a drawn mark opened the note box")
	}
	waitPump(t, v.update, func() bool { return poster.postCount() == 1 && len(v.Annotations()) == 1 })
	if !v.OpenNote(mark) {
		t.Fatal("the stored mark opened no box")
	}
	if c, txt := v.NoteCard().Caption(), v.NoteCard().Text(); c != "Note 1" || txt != "" {
		t.Fatalf("box = %q %q, want Note 1 with no text", c, txt)
	}
	v.DiscardNote()
	poster.mu.Lock()
	defer poster.mu.Unlock()
	p := poster.posts[0]
	scope, _ := p.data["scope"].(map[string]any)
	if p.ticket != "w-1" || scope["kind"] != "board" || scope["alt"] != "tile-dark" {
		t.Fatalf("post = %+v", p)
	}
	if ids, _ := p.data["widget_ids"].([]string); len(ids) != 0 {
		t.Fatalf("widget_ids = %v, want none", ids)
	}
	if m, _ := p.data["mark"].(int); m != mark || p.body != "" {
		t.Fatalf("post = %+v, want mark %d", p, mark)
	}
	if stroke, _ := p.data["stroke"].(map[string]any); stroke["tool"] != "pen" {
		t.Fatalf("stroke = %v", p.data["stroke"])
	}
}

func TestDesignBoardView_ReviseAndApprove(t *testing.T) {
	v, fake, _ := testBoardView(t, widgetBundle())
	v.PickBoard("tile-dark")
	v.reviseIn.SetText("bigger number")
	v.Revise()
	waitFor(t, func() bool { fake.mu.Lock(); defer fake.mu.Unlock(); return len(fake.revised) == 1 })
	if fake.revised[0] != "w-1|bigger number" || fake.picked[0] != "tile-dark" {
		t.Fatalf("revise = %v %v", fake.revised, fake.picked)
	}
	// The ticket is back in designing: progress shows, actions are gone.
	waitFor(t, func() bool { return v.Running() })
	if !v.progress.Base().IsVisible() || v.reviseBtn.Base().IsVisible() || v.approveBtn.Base().IsVisible() {
		t.Fatal("running view must show progress and no revise/approve")
	}

	v2, fake2, _ := testBoardView(t, widgetBundle())
	v2.Approve()
	waitFor(t, func() bool { fake2.mu.Lock(); defer fake2.mu.Unlock(); return len(fake2.approved) == 1 })
	if fake2.approved[0] != "w-1" {
		t.Fatalf("approved = %v", fake2.approved)
	}
}

func TestDesignBoardView_NonReviewHasNoActions(t *testing.T) {
	b := widgetBundle()
	b.State = "handoff"
	v, _, _ := testBoardView(t, b)
	for name, w := range map[string]interface{ IsVisible() bool }{
		"tools":   v.toolRow.Base(),
		"revise":  v.reviseBtn.Base(),
		"approve": v.approveBtn.Base(),
		"input":   v.reviseIn.Base(),
	} {
		if w.IsVisible() {
			t.Errorf("%s must be absent outside review", name)
		}
	}
	if !v.openBtn.Base().IsVisible() {
		t.Error("Open canvas applies in every state with a canvas URL")
	}
	if v.Overlay().Variant != inputs.DrawOverlayReadOnly {
		t.Error("overlay must be read-only outside review")
	}
	var url string
	v.OnOpenURL = func(u string) { url = u }
	v.OpenCanvas()
	if url != "https://canvas.example/stat-tile" {
		t.Fatalf("open url = %q", url)
	}
}

// The notes host under the brief shows Change request, Questions,
// Decisions and Gaps, in that order and each only when it has content.
// There is no Description card: the brief editor shows the description.
func TestDesignBoardView_ShowsNotes(t *testing.T) {
	b := widgetBundle()
	b.ChangeRequest = "Make the delta bigger."
	v, _, _ := testBoardView(t, b)
	notes := findWidgetByID(v, "db-notes")
	if notes == nil {
		t.Fatal("missing db-notes host")
	}
	var got []string
	for _, c := range notes.Children() {
		got = append(got, c.ID())
	}
	if want := []string{"db-change-card", "db-questions", "db-decisions", "db-gaps"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("notes cards = %v, want %v", got, want)
	}
	if findWidgetByID(v, "db-description-card") != nil {
		t.Error("the description is the brief editor, never a card")
	}
	if findWidgetByID(v.briefBox, "db-notes") == nil {
		t.Error("the notes host belongs to the brief area")
	}

	b.ChangeRequest, b.Questions, b.Gaps = "", nil, nil
	v.SetBundle(b.TicketID, b)
	got = got[:0]
	for _, c := range notes.Children() {
		got = append(got, c.ID())
	}
	if strings.Join(got, ",") != "db-decisions" {
		t.Fatalf("notes cards = %v, want only db-decisions", got)
	}
}

// The subhead reads kind, repository and state; the round number is gone.
func TestDesignBoardView_SubheadHasNoRound(t *testing.T) {
	v, _, _ := testBoardView(t, widgetBundle())
	if got := v.subhead.Text; got != "widget · glimmer · review" {
		t.Fatalf("subhead = %q, want kind · repo · state", got)
	}
	if strings.Contains(strings.ToLower(v.subhead.Text), "round") {
		t.Fatalf("subhead %q names the round", v.subhead.Text)
	}
	head := findWidgetByID(v, "db-head")
	for _, id := range []string{"db-title", "db-subhead", "db-open-canvas"} {
		if head == nil || findWidgetByID(head, id) == nil {
			t.Errorf("%s must sit on the header line", id)
		}
	}
}

func boardRow(kind string) map[string]any {
	return map[string]any{"id": "w-1", "kind": "designs", "state": map[string]any{"name": "review"}, "designKind": kind, "data": "{}"}
}

func TestDesignTicketPanel_WidgetBundleShowsBoardView(t *testing.T) {
	useLightTheme()
	p := NewDesignTicketPanel()
	b := widgetBundle()
	p.DesignBundleFor = func(context.Context, string) (designs.Bundle, bool) { return b, true }
	p.SetRow(boardRow("widget"))
	waitPump(t, p.update, func() bool { return p.Board().Base().IsVisible() })
	if p.Page().Base().IsVisible() || p.Board().BoardCount() != 2 {
		t.Fatal("widget design with boards shows the board view only")
	}
}

func TestDesignTicketPanel_PageDesignStillShowsPageView(t *testing.T) {
	useLightTheme()
	p := NewDesignTicketPanel()
	called := false
	p.DesignBundleFor = func(context.Context, string) (designs.Bundle, bool) { called = true; return designs.Bundle{}, false }
	raw, _ := json.Marshal(map[string]any{"rounds": []any{fixtureBundle()}})
	row := map[string]any{"id": "d-1", "kind": "designs", "designKind": "page", "data": string(raw)}
	p.SetRow(row)
	if !p.Page().Base().IsVisible() || p.Board().Base().IsVisible() || called {
		t.Fatal("page designs keep the page view")
	}
}
