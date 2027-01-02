package wikipage

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/internal/testconfig"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/popup"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func doc(title, body string) string { return "---\ntitle: " + title + "\n---\n\n" + body + "\n" }

// site is the published wiki most tests start from.
func site() map[string]string {
	return map[string]string{
		"_index.md":        doc("Welcome", "Start with the [setup](/guides/setup/)."),
		"about.md":         doc("About us", "Who we are."),
		"guides/_index.md": doc("Guides", "All guides."),
		"guides/setup.md":  doc("Setup guide", "Do this first.\n\n## Next steps\n\nRead [about us](/about/)."),
		"guides/tools.md":  doc("Tools", "See the [setup guide](/guides/setup/#next-steps) and again [here](/guides/setup/)."),
	}
}

// rig is a Page in a window of its own, over the fake plugin, driven a frame at
// a time with a pointer that is hit-tested as the real one is.
type rig struct {
	*testing.T
	srv   *wikifake.Server
	p     *Page
	mw    *mainwindow.MainWindow
	in    *dispatch.ScriptInput
	notes []notify.Note
	w, h  int
	// with are the windows of other people, which run on while this one waits.
	with []*rig
	// patience is how long until waits; 0 is ten seconds.
	patience time.Duration
}

type setup struct {
	pages map[string]string
	srv   func(*wikifake.Server)
	opts  Options
	bind  func(*Binding)
	hash  string // the browser's address at the start
	early func(*Page)
}

// fakeHistory is a browser's history.
type fakeHistory struct {
	url    string
	pushed []string
	fn     func(string)
}

func (h *fakeHistory) Current() string  { return h.url }
func (h *fakeHistory) Push(u string)    { h.url = u; h.pushed = append(h.pushed, u) }
func (h *fakeHistory) Replace(u string) { h.url = u }
func (h *fakeHistory) arrive(u string)  { h.url = u; h.fn(u) }
func (h *fakeHistory) OnChange(fn func(string)) func() {
	h.fn = fn
	return func() { h.fn = func(string) {} }
}

func open(t *testing.T, s setup) *rig {
	t.Helper()
	testconfig.Redirect(t) // what a person chooses is kept there
	if s.pages == nil {
		s.pages = site()
	}
	r := &rig{T: t, srv: wikifake.New(s.pages), w: 1280, h: 820}
	t.Cleanup(r.srv.Close)
	if s.srv != nil {
		s.srv(r.srv)
	}
	r.start(s)
	return r
}

func init() { systemLanguages = func() string { return "" } } // whatever this computer's are

// start opens the wiki of r.srv in a window.
func (r *rig) start(s setup) {
	r.Helper()
	s.opts.Notify = func(n notify.Note) { r.notes = append(r.notes, n) }
	r.p = New(s.opts)
	b := Binding{Endpoint: r.srv.Endpoint(), Token: wikifake.Token, Viewer: Viewer{ID: "u1", Name: "Ada"}}
	if s.bind != nil {
		s.bind(&b)
	}
	r.p.Wire(b)
	if s.early != nil {
		s.early(r.p)
	}
	zone = time.UTC // whatever this computer's is
	theme.SetTheme(themes.Light())
	r.mw = mainwindow.NewMainWindow(r.p)
	r.in = dispatch.NewScriptInput()
	prev := dispatch.SetInputSource(r.in)
	r.Cleanup(func() {
		r.p.docs.CloseAllEditors()
		core.FireUnmount(r.p)
		r.mw.Close()
		dispatch.SetInputSource(prev)
	})
	r.frame()
}

// history installs a fake browser history for the test.
func history(t *testing.T, url string) *fakeHistory {
	h := &fakeHistory{url: url, fn: func(string) {}}
	browser.SetHistory(h)
	t.Cleanup(func() { browser.SetHistory(nil) })
	return h
}

func (r *rig) frame() {
	// Each window has a pointer, keys, focus and popups of its own.
	dispatch.SetInputSource(r.in)
	dispatch.SetActiveDispatcher(r.mw.Dispatcher())
	r.mw.MeasureAndLayout(r.w, r.h)
	r.mw.UpdateRoot()
	r.in.NextFrame()
}

// step is a frame here and in the windows of the others.
func (r *rig) step() {
	for _, o := range r.with {
		o.frame()
	}
	r.frame()
}

func (r *rig) until(what string, cond func() bool) {
	r.Helper()
	limit := cmp.Or(r.patience, 10*time.Second)
	last := time.Now().Add(limit - 100*time.Millisecond)
	testwait.UntilDo(r, limit, what, r.step, func() bool {
		if cond() {
			return true
		}
		if time.Now().After(last) {
			last = last.Add(time.Hour)
			r.Log("about to give up; " + r.state())
		}
		return false
	})
}

// state is what everybody's windows show, for a test that fails.
func (r *rig) state() string {
	all := "the windows show"
	for _, o := range append([]*rig{r}, r.with...) {
		all += fmt.Sprintf("\n%q of draft %q, notice %q, status %q", o.p.active, o.p.ref, o.notice(), o.text("wiki-status"))
		if ed := o.p.docs.EditorAt(o.p.active); ed != nil {
			all += fmt.Sprintf(", text %q", ed.Source())
		}
	}
	return all
}

// quiet runs frames for a while, for something that must not happen.
func (r *rig) quiet(d time.Duration) {
	testwait.StaysDo(r, d, "", r.step, func() bool { return true })
}

func (r *rig) showing(path string) {
	r.Helper()
	r.until("the page "+path, func() bool { return r.p.active == path })
}

func (r *rig) ed() *editors.Editor {
	r.Helper()
	ed := r.p.docs.EditorAt(r.p.active)
	if ed == nil {
		r.Fatalf("no editor on %q", r.p.active)
	}
	return ed
}

func (r *rig) typeText(s string) {
	r.Helper()
	ed := r.ed()
	leaves := editors.LeavesInOrder(ed.Doc)
	ed.InsertText(editors.Position{NodeID: leaves[0].NodeID()}, s)
	if !ed.IsDirty() {
		r.Fatalf("typing %q left the page clean", s)
	}
}

func (r *rig) widget(id string) core.Widget {
	r.Helper()
	w := r.p.lookup(id)
	if w == nil {
		r.Fatalf("no widget %q", id)
	}
	return w
}

func (r *rig) visible(id string) bool {
	for w := r.widget(id); w != nil; w = w.Parent() {
		if !w.Base().IsVisible() {
			return false
		}
	}
	return true
}

func (r *rig) text(id string) string {
	r.Helper()
	switch w := r.widget(id).(type) {
	case *inputs.Label:
		return w.Text
	case *inputs.Notice:
		return w.BodyText()
	}
	r.Fatalf("%s has no text", id)
	return ""
}

// notice is what the bar says, "" when it says nothing.
func (r *rig) notice() string {
	if !r.visible("wiki-notice") {
		return ""
	}
	return r.text("wiki-notice-text")
}

func (r *rig) rows(id string) []string {
	var out []string
	for _, n := range r.widget(id).(*inputs.Tree).VisibleNodes() {
		out = append(out, n.Label)
	}
	return out
}

// press clicks a button as a person would: once it is on, and where it is by then.
func (r *rig) press(id string) {
	r.Helper()
	r.frame()
	if b, ok := r.widget(id).(*inputs.Button); ok {
		// Not IsEnabled: a button that SetEnabled turned off still answers yes to it.
		r.until(id+" to be on", func() bool { return b.Enabled })
	}
	r.tap(id)
}

// tap clicks a widget where it is on the screen, whether it is on or off.
func (r *rig) tap(id string) {
	r.Helper()
	r.frame() // what changed last has its place now
	w := r.widget(id)
	if !r.visible(id) {
		r.Fatalf("%s is hidden", id)
	}
	for in := w; in != nil; in = in.Parent() {
		if d, ok := in.(*dialogs.Dialog); ok && !d.IsOpen() {
			r.Fatalf("%s is in the dialog %s, which is closed", id, d.ID())
		}
	}
	b := w.Bounds()
	if b.W == 0 || b.H == 0 {
		r.Fatalf("%s has no size", id)
	}
	r.clickAt(b.X+b.W/2, b.Y+b.H/2)
}

func (r *rig) clickAt(x, y int) {
	r.in.X, r.in.Y = x, y
	r.frame()
	r.in.SetButton(core.MouseButtonLeft, true)
	r.frame()
	r.in.SetButton(core.MouseButtonLeft, false)
	r.frame()
	r.frame()
}

// still waits until w has its place and keeps it for a few frames.
func (r *rig) still(w core.Widget) {
	r.Helper()
	was, same := w.Bounds(), 0
	r.until(w.ID()+" to stay where it is", func() bool {
		b := w.Bounds()
		if same++; b != was || b.W == 0 || b.H == 0 {
			was, same = b, 0
		}
		return same >= 5
	})
}

// row clicks the row of a tree that says label.
func (r *rig) row(tree *inputs.Tree, label string) {
	r.Helper()
	r.frame()
	for i, n := range tree.VisibleNodes() {
		if n.Label == label {
			b := tree.CellRect(i, 0)
			r.clickAt(b.X+b.W/2, b.Y+b.H/2)
			return
		}
	}
	r.Fatalf("no row %q", label)
}

func (r *rig) action(label string) {
	r.Helper()
	for _, id := range []string{"wiki-notice-first", "wiki-notice-second", "wiki-notice-third"} {
		if b := r.widget(id).(*inputs.Button); r.visible(id) && b.Label.Text == label {
			r.press(id)
			return
		}
	}
	r.Fatalf("no action %q beside %q", label, r.notice())
}

func (r *rig) menu(label string) {
	r.Helper()
	for _, it := range r.p.menuItems() {
		if it.Label == label {
			if it.Disabled {
				r.Fatalf("%q is off", label)
			}
			it.OnClick()
			r.frame()
			return
		}
	}
	r.Fatalf("no menu item %q", label)
}

func (r *rig) note(topic string) notify.Note {
	for i := len(r.notes) - 1; i >= 0; i-- {
		if r.notes[i].Topic == topic {
			return r.notes[i]
		}
	}
	return notify.Note{}
}

func (r *rig) key(k core.Key, mods ...core.Key) {
	for _, m := range mods {
		r.in.SetKey(m, true)
	}
	r.in.SetKey(k, true)
	r.frame()
	r.in.SetKey(k, false)
	for _, m := range mods {
		r.in.SetKey(m, false)
	}
	r.frame()
}

// keys types text as a keyboard does, into whatever has the focus.
func (r *rig) keys(text string) {
	for _, c := range text {
		r.in.Type(string(c))
		r.frame()
	}
}

// dropped are the rows of the list that is open over the page, as it is drawn.
func (r *rig) dropped() []string {
	var out []string
	var in func(core.Widget)
	in = func(w core.Widget) {
		if tree, ok := w.(*inputs.Tree); ok {
			for _, n := range tree.VisibleNodes() {
				out = append(out, n.Label)
			}
		}
		for _, c := range w.Base().Children() {
			in(c)
		}
	}
	for _, w := range popup.Widgets() {
		in(w)
	}
	return out
}

// pickOption picks the option called label of a box, with the pointer and keys.
func (r *rig) pickOption(pick *inputs.ComboBox, label string) {
	r.Helper()
	r.still(pick)
	b := pick.Bounds()
	r.clickAt(b.X+b.W/2, b.Y+b.H/2)
	at := slices.Index(r.dropped(), label)
	if at < 0 {
		r.Fatalf("%q is not among %q", label, r.dropped())
	}
	r.key(core.KeyHome)
	for range at {
		r.key(core.KeyArrowDown)
	}
	r.key(core.KeyEnter)
}

func (r *rig) isOpen(dialog string) bool { return r.p.dialog(dialog).IsOpen() }

// draft opens a draft and waits for its front page.
func (r *rig) draft(ref files.Ref) {
	r.Helper()
	r.until("the rights and drafts", func() bool { return r.p.accessIn && r.p.draftsIn })
	r.p.OpenDraft(ref)
	r.until("the draft", func() bool { return r.p.ref == ref && r.p.active != "" })
}

// rowsOf are the rows of the page list that say label.
func (r *rig) rowsOf(label string) []files.FileEntry {
	r.Helper()
	fe := r.p.docs.Explorer()
	var out []files.FileEntry
	r.until("the row "+label, func() bool {
		for _, n := range fe.VisibleNodes() {
			e, ok := fe.EntryForNode(n)
			if ok && n.Label == label {
				out = []files.FileEntry{e}
			} else if ok && e.IsDir && !n.Expanded {
				fe.Tree.ToggleExpand(n)
			}
		}
		return out != nil
	})
	return out
}

// has reports whether a draft on the server has the page.
func (r *rig) has(draft, file string) (ok bool) {
	r.srv.With(func() { _, ok = r.srv.Pages[draft][file] })
	return ok
}

func (r *rig) page(path string) {
	r.Helper()
	r.p.openPath(path, "")
	r.showing(path)
}

func contains(t *testing.T, what, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%s = %q, want %q in it", what, got, w)
		}
	}
}
