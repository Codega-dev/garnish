//go:build wikireal

package pages

import (
	"image"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/wikipage/wikireal"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// wikiApp is an application whose one page is the Wiki.
type wikiApp struct {
	page   core.Widget
	change core.Publisher[int]
}

func (a *wikiApp) PageCount() int                           { return 1 }
func (a *wikiApp) PageAt(int) core.Widget                   { return a.page }
func (a *wikiApp) Active() int                              { return 0 }
func (a *wikiApp) Select(int)                               {}
func (a *wikiApp) SubscribePageChanged(fn func(int)) func() { return a.change.Subscribe(fn) }

// TestRealWikiEntry runs garnish's Wiki page against a real omni server: who is
// signed in, addresses, the wiki plugin's own screens, editing and saving, and
// signing out and in. What the wiki client inside does is TestRealWiki's, in
// package wikipage. `go run ./cmd/wiki-e2e` brings the server.
func TestRealWikiEntry(t *testing.T) {
	srv := wikireal.Open(t)
	theme.SetTheme(themes.Light())
	client := func(key string) *gql.Client { return gql.New(srv.Endpoint, key) }
	app := &wikiApp{}
	router := nav.New(app)
	w := unmountAtEnd(t, NewWiki())
	app.page = w
	t.Cleanup(w.page.Docs().CloseAllEditors)
	mw := newTestWindow(t, w)
	var notes []notify.Note
	w.Wire(client(srv.People["eli"].Key), router, nil, func(n notify.Note) { notes = append(notes, n) })
	in := dispatch.NewScriptInput()
	was := dispatch.SetInputSource(in)
	t.Cleanup(func() { dispatch.SetInputSource(was) })
	frame := func() { pump(mw, wikiViewport, 1); in.NextFrame() }
	until := func(what string, cond func() bool) {
		t.Helper()
		testwait.UntilDo(t, 30*time.Second, what, frame, cond)
	}
	clickAt := func(x, y int) {
		in.MoveTo(x, y)
		frame()
		in.SetButton(core.MouseButtonLeft, true)
		frame()
		in.SetButton(core.MouseButtonLeft, false)
		frame()
		frame()
	}
	ed := func(path string) *editors.Editor { return w.page.Docs().EditorAt(path) }
	visible := func(id string) core.Widget {
		x := core.FindByID(w, id)
		for p := x; p != nil; p = p.Parent() {
			if !p.Base().IsVisible() && p.ID() != "wiki-dialogs" {
				return nil
			}
		}
		return x
	}
	press := func(id string) {
		t.Helper()
		var b *inputs.Button
		until("the button "+id, func() bool { b, _ = visible(id).(*inputs.Button); return b != nil && b.Enabled && b.Bounds().W > 0 })
		clickAt(b.Bounds().X+b.Bounds().W/2, b.Bounds().Y+b.Bounds().H/2)
	}
	// pick clicks an entry of the menu beside the buttons.
	pick := func(label string) {
		t.Helper()
		press("wiki-more")
		more := core.FindByID(w, "wiki-more").Bounds()
		var rows *inputs.Tree
		until("the menu", func() bool {
			hit := mw.Dispatcher().PopupLayer().HitTest(render.ScreenPoint{X: more.X, Y: more.Y + more.H + 40})
			for ; hit != nil && rows == nil; hit = hit.Parent() {
				rows, _ = hit.(*inputs.Tree)
			}
			return rows != nil
		})
		for i, n := range rows.VisibleNodes() {
			if n.Label == label {
				b := rows.Bounds()
				clickAt(b.X+b.W/2, b.Y+rows.RowOffset-rows.ScrollY+i*rows.RowHeightPx()+rows.RowHeightPx()/2)
				return
			}
		}
		t.Fatalf("the menu has no %q", label)
	}

	until("the person", func() bool { return w.host.Bound().Viewer.ID == srv.People["eli"].ID })
	if err := router.Go("#/wiki/guides/setup"); err != nil {
		t.Fatal(err)
	}
	until("the page of the address, with its image", func() bool {
		e := ed("/guides/setup.md")
		return e != nil && e.Flavor.(editors.MarkdownFlavor).OnLoadImage("images/pier.png") != nil
	})

	press("wiki-edit")
	core.FindByID(w, "wiki-edit-name").(*inputs.TextInput).SetText("From garnish")
	press("wiki-edit-ok")
	until("the draft", func() bool { e := ed("/guides/setup.md"); return w.page.Draft() != "" && e != nil && e.Editable() })
	draft := string(w.page.Draft())
	e := ed("/guides/setup.md")
	leaves := editors.LeavesInOrder(e.Doc)
	e.InsertText(editors.Position{NodeID: leaves[0].NodeID()}, "From garnish: ")
	w.page.SaveAll()
	until("the save", func() bool { return !w.page.HasUnsavedChanges() })
	if src, _ := srv.Source(draft, "guides/setup.md"); !strings.Contains(src, "From garnish: ") {
		t.Errorf("the draft has %q", src)
	}

	// The plugin serves its screens, and garnish draws two of them; the others show in
	// the wiki itself.
	views, err := servedByPlugin(t, srv)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"drafts", "signatures"} {
		at := slices.IndexFunc(views, func(v [2]string) bool { return v[0] == kind })
		if at < 0 {
			t.Fatalf("no %s among the %d screens of the plugin", kind, len(views))
		}
		if _, err := w.servedView(views[at][0], views[at][1], map[string]func(){}); err != nil {
			t.Errorf("the plugin's %s screen: %v", kind, err)
		}
	}
	pick("Drafts…")
	until("the list of drafts", func() bool { return visible("wiki-draft-more") != nil })
	press("wiki-draft-more")
	until("the plugin's drafts screen", func() bool { return visible("wiki-drafts-served") != nil })
	until("the draft in it", func() bool {
		l, _ := core.FindByID(w, "wiki-drafts-name").(*inputs.Label)
		return l != nil && l.Text == "From garnish"
	})
	var shown []string
	var read func(core.Widget)
	read = func(at core.Widget) {
		if l, ok := at.(*inputs.Label); ok {
			shown = append(shown, l.Text)
		}
		for _, c := range at.Children() {
			read(c)
		}
	}
	read(visible("wiki-drafts-served"))
	if all := strings.Join(shown, " "); !strings.Contains(all, srv.People["eli"].Name) || strings.Contains(all, "@") {
		t.Errorf("the drafts screen calls Eli something else: %q", all)
	}
	settled := func() {
		for range 30 {
			frame()
		}
	}
	settled()
	if file := wikireal.ShotFile("8-garnish-drafts-screen"); file != "" {
		surf := canvas.NewCPUSurface(wikiViewport.W, wikiViewport.H)
		surf.FillRect(image.Rect(0, 0, wikiViewport.W, wikiViewport.H), theme.Active().Tokens.SurfaceDim)
		mw.DrawSurface(surf)
		f, err := os.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, surf.Image()); err != nil {
			t.Fatal(err)
		}
	}

	// The row's buttons reach the wiki's commands.
	press("wiki-draft-discard")
	until("the question", func() bool {
		l, _ := core.FindByID(w, "wiki-ask-body").(*inputs.Label)
		return l != nil && strings.Contains(l.Text, "cannot be undone")
	})
	settled()
	press("wiki-ask-cancel")
	settled()
	press("wiki-drafts-back")

	// Signing out keeps the text, and so does the same person signing in again.
	e = ed("/guides/setup.md")
	e.InsertText(editors.Position{NodeID: editors.LeavesInOrder(e.Doc)[0].NodeID()}, "Not saved. ")
	w.Retarget(client(""))
	pump(mw, wikiViewport, 5)
	w.Retarget(client(srv.SignIn("eli")))
	until("the sign-in", func() bool { return w.host.Bound().Token == w.host.Bound().Token && w.host.Bound().Token != "" })
	if ed("/guides/setup.md") != e || !strings.Contains(e.Source(), "Not saved. ") {
		t.Fatal("the text was lost by signing in again")
	}
	w.page.SaveAll()
	until("the save with the new key", func() bool { return !w.page.HasUnsavedChanges() })

	// Somebody else starts afresh, among the published pages.
	w.Retarget(client(srv.SignIn("rita")))
	until("Rita", func() bool { return w.host.Bound().Viewer.ID == srv.People["rita"].ID && w.page.Draft() == "" })
	until("her front page", func() bool { return ed("/_index.md") != nil })
	pump(mw, wikiViewport, 5)
	if visible("wiki-edit") != nil || ed("/_index.md").Editable() {
		t.Error("a reader is offered to edit")
	}
	srv.Must("eli", "draft.discard", map[string]any{"draft": draft}, nil)
	for _, n := range notes {
		if n.Kind == notify.Error {
			t.Errorf("an error on the way: %+v", n)
		}
	}
}

// servedByPlugin answers the kinds and sources of wiki.views.describe.
func servedByPlugin(t *testing.T, srv *wikireal.Server) (out [][2]string, err error) {
	t.Helper()
	var a struct {
		Views []struct{ Kind, Source string }
	}
	srv.Must("eli", "views.describe", map[string]any{}, &a)
	for _, v := range a.Views {
		out = append(out, [2]string{v.Kind, v.Source})
	}
	return out, nil
}
