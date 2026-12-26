package wikihost

import (
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/wikipage"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// rig is a hosted page in a window, against the fake plugin.
type rig struct {
	*testing.T
	*Host
	page    *wikipage.Page
	srv     *wikifake.Server
	mw      *mainwindow.MainWindow
	notes   []notify.Note
	refused int
}

func newRig(t *testing.T, token string) *rig {
	t.Helper()
	theme.SetTheme(themes.Light())
	was := AskAgain
	AskAgain = 10 * time.Millisecond
	r := &rig{T: t, page: wikipage.New(wikipage.Options{}), srv: wikifake.New(map[string]string{"_index.md": "---\ntitle: Welcome\n---\n\nHello.\n"})}
	r.srv.With(func() { r.srv.Users["again"], r.srv.Users["other"] = "u1", "u2" })
	r.mw = mainwindow.NewMainWindow(r.page)
	r.Host = Wire(r.page, r.client(token), Options{Notify: func(n notify.Note) { r.notes = append(r.notes, n) }, Refused: func() { r.refused++ }})
	t.Cleanup(func() {
		r.Close()
		r.page.Docs().CloseAllEditors()
		core.FireUnmount(r.page)
		r.mw.Close()
		r.srv.Close()
		AskAgain = was
	})
	return r
}

func (r *rig) client(token string) *gql.Client { return gql.New(r.srv.Endpoint(), token) }

func (r *rig) frame() {
	r.Update()
	r.mw.MeasureAndLayout(1200, 800)
	r.mw.UpdateRoot()
}

func (r *rig) until(what string, cond func() bool) {
	r.Helper()
	testwait.UntilDo(r.T, 10*time.Second, what, r.frame, cond)
}

// typed opens a draft and types into its front page.
func (r *rig) typed() *editors.Editor {
	r.Helper()
	front := func() *editors.Editor { return r.page.Docs().EditorAt("/_index.md") }
	r.until("the person", func() bool { return r.Bound().Viewer.ID != "" && front() != nil })
	r.page.OpenDraft("d1")
	r.until("the draft", func() bool { return r.page.Draft() == "d1" && front() != nil && front().Editable() })
	ed := front()
	ed.InsertText(editors.Position{NodeID: editors.LeavesInOrder(ed.Doc)[0].NodeID()}, "mine ")
	return ed
}

// A token that the server takes no more, in the middle of the work: the application
// hears it once, and the text is there when the person has signed in again.
func TestARefusedTokenKeepsTheText(t *testing.T) {
	r := newRig(t, wikifake.Token)
	ed := r.typed()
	r.srv.With(func() { delete(r.srv.Users, wikifake.Token) })
	r.page.SaveAll()
	r.until("the news", func() bool { return r.refused > 0 })
	r.Retarget(r.client(""))
	for range 20 {
		r.frame()
		time.Sleep(time.Millisecond)
	}
	if r.refused != 1 {
		t.Errorf("the application heard it %d times", r.refused)
	}
	r.Retarget(r.client("again"))
	r.until("the sign-in", func() bool { return r.Bound().Token == "again" })
	if r.page.Docs().EditorAt("/_index.md") != ed || !strings.Contains(ed.Source(), "mine ") {
		t.Fatal("the text is gone")
	}
	r.page.SaveAll()
	r.until("the save", func() bool { return !r.page.HasUnsavedChanges() })
}

// A stored token that is over when the application starts is refused at once.
func TestARefusedTokenAtTheStart(t *testing.T) {
	r := newRig(t, "over")
	r.until("the news", func() bool { return r.refused > 0 })
	if r.Bound().Viewer.ID != "" {
		t.Errorf("bound to %q", r.Bound().Viewer.ID)
	}
}

// One refused call while the token is good says nothing about the person.
func TestATokenTheServerStillKnowsIsKept(t *testing.T) {
	r := newRig(t, wikifake.Token)
	r.typed()
	n := len(r.srv.Requests("query"))
	r.identify()
	r.until("the question", func() bool { return len(r.srv.Requests("query")) > n && r.asked == server{} })
	if r.refused != 0 || !r.page.HasUnsavedChanges() {
		t.Error("it was taken for a sign-out")
	}
}

// Somebody else starts afresh, and is told what that cost.
func TestSomebodyElseStartsAfresh(t *testing.T) {
	r := newRig(t, wikifake.Token)
	r.typed()
	r.Retarget(r.client(""))
	r.Retarget(r.client("other"))
	r.until("the other person", func() bool { return r.Bound().Viewer.ID == "u2" })
	if r.page.HasUnsavedChanges() || r.page.Draft() != "" {
		t.Error("the text of the person before is there")
	}
	if len(r.notes) == 0 || !strings.Contains(r.notes[len(r.notes)-1].Text, "somebody else") {
		t.Errorf("notes: %v", r.notes)
	}
}
