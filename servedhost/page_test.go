package servedhost

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

const stock = `package views

type Stock struct{}

func (stock *Stock) Build() {
	stock_note := inputs.NewLabel("stock-note", "")
	stock.AddChild(stock_note)
	stock_all := inputs.NewContainer("stock-all")
	stock.AddChild(stock_all)
	stock_remove := inputs.NewButton("stock-remove", "Remove")
	stock.AddChild(stock_remove)
	stock_count := inputs.NewTextInput("stock-count")
	stock.AddChild(stock_count)
	stock_list := inputs.NewButton("stock-list", "As a file")
	stock.AddChild(stock_list)
	stock_back := inputs.NewButton("stock-back", "Back")
	stock.AddChild(stock_back)
}

const StockBindings = ` + "`" + `{
  "Lists": [{"Target": "stock-all", "Handler": "stock.list", "On": ["stock.changed"]}],
  "Records": [{"Target": "stock-root", "List": "stock-all", "Fields": [{"Target": "stock-note", "Column": "note"}]}],
  "Wires": [
    {"SenderID": "stock-remove", "Signal": "Clicked", "Command": "stock.remove", "Confirm": {"Title": "Remove it?", "Body": {"Value": "It is gone then."}, "OK": "Remove"}},
    {"SenderID": "stock-count", "Signal": "Changed", "Wait": 60000, "Command": "stock.count", "Args": [{"Name": "count", "Widget": "stock-count"}]},
    {"SenderID": "stock-list", "Signal": "Clicked", "Command": "stock.file", "Then": [{"Command": "save", "Args": [{"Name": "name", "Answer": "file"}, {"Name": "text", "Answer": "csv"}, {"Name": "data", "Answer": "data"}]}]},
    {"SenderID": "stock-back", "Signal": "Clicked", "Command": "close"}
  ]
}` + "`"

var words = servedpage.NewVocabulary("Label", "Container", "Button", "TextInput")

// shop is a server with the page, unless it is without.
type shop struct {
	mu      sync.Mutex
	without bool
	refuse  bool
	asked   []string
	counts  []string // what stock.count got
	begun   atomic.Bool
	hold    chan struct{} // the first stock.count is carried out once this is closed
	file    string
}

func (s *shop) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	if name == "stock.count" && s.hold != nil && !s.begun.Swap(true) {
		<-s.hold
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, name)
	switch {
	case name == "stock.views.describe" && s.without:
		http.Error(w, "no plugin registered", http.StatusServiceUnavailable)
	case name == "stock.views.describe":
		_ = json.NewEncoder(w).Encode(map[string]any{"views": []map[string]string{{"kind": "stock", "source": stock}}})
	case name == "stock.list":
		_, _ = w.Write([]byte(`{"rows":[],"total":0,"note":"Three left"}`))
	case name == "stock.count":
		var args struct{ Count string }
		_ = json.NewDecoder(r.Body).Decode(&args)
		s.counts = append(s.counts, args.Count)
		_, _ = w.Write([]byte(`{}`))
	case name == "stock.file":
		_, _ = w.Write([]byte(s.file))
	case name == "stock.remove" && s.refuse:
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"code":"kept","message":"It is reserved."}`))
	default:
		_, _ = w.Write([]byte(`{"message":"Removed."}`))
	}
}

func (s *shop) times(name string) (n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.asked {
		if a == name {
			n++
		}
	}
	return n
}

type rig struct {
	*testing.T
	*shop
	page   *Page
	key    string
	posts  chan func()
	notes  []notify.Note
	closed bool
	heard  map[string]func() // what runs after a message, by its channel
}

func open(t *testing.T, s *shop) *rig {
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	r := &rig{T: t, shop: s, key: "a-key", posts: make(chan func(), 100), heard: map[string]func(){}}
	r.page = New("stock-screen", Options{Owner: "stock", Kind: "stock", Words: words,
		Client: func() *gql.Client {
			if r.key == "" {
				return nil
			}
			return gql.New(srv.URL+"/query", r.key)
		},
		Post: func(f func()) { r.posts <- f }, Notify: func(n notify.Note) { r.notes = append(r.notes, n) },
		Subscribe: func(channel string, heard func()) func() {
			r.heard[channel] = heard
			return func() { delete(r.heard, channel) }
		},
		Commands: servedpage.Commands{"close": func(servedpage.Args) { r.closed = true }}})
	return r
}

func (r *rig) step() {
	for {
		select {
		case f := <-r.posts:
			f()
		default:
			r.page.Measure(render.Constraints{MaxW: 800, MaxH: 600})
			r.page.Layout(render.Rect{W: 800, H: 600})
			return
		}
	}
}

func (r *rig) until(what string, cond func() bool) {
	r.Helper()
	testwait.UntilDo(r, 10*time.Second, what, r.step, cond)
}

func (r *rig) press(id string) { core.FindByID(r.page, id).(*inputs.Button).TriggerClick() }

func (r *rig) says(text string) func() bool {
	return func() bool {
		l, _ := core.FindByID(r.page, "stock-note").(*inputs.Label)
		return l != nil && l.Text == text
	}
}

// A page is shown with its rows, asks before what it asks for, and says what came of it.
func TestPage(t *testing.T) {
	s := &shop{}
	r := open(t, s)
	r.until("the page and its rows", r.says("Three left"))
	r.press("stock-remove")
	d := core.FindByID(r.page, "served-ask").(*dialogs.Dialog)
	if d.Title != "Remove it?" || core.FindByID(d, "served-ask-text").(*inputs.Label).Text != "It is gone then." {
		t.Errorf("the question: %q", d.Title)
	}
	r.press("served-ask-cancel")
	r.press("served-ask-ok") // nothing is open to agree to
	r.step()
	if s.times("stock.remove") != 0 {
		t.Error("it was removed though the person said no")
	}
	r.press("stock-remove")
	r.press("served-ask-ok")
	r.until("the message", func() bool {
		return slices.ContainsFunc(r.notes, func(n notify.Note) bool { return n.Text == "Removed." && n.Kind == notify.Success })
	})
	s.mu.Lock()
	s.refuse = true
	s.mu.Unlock()
	r.press("stock-remove")
	r.press("served-ask-ok")
	r.until("the refusal in the owner's words", func() bool {
		return slices.ContainsFunc(r.notes, func(n notify.Note) bool { return n.Text == "It is reserved." && n.Kind == notify.Error })
	})
	r.press("stock-back")
	if !r.closed {
		t.Error("the page's way back does nothing")
	}
}

// A list is asked again after a message on its channel, for as long as the screen is there.
func TestPage_HearsOfAChange(t *testing.T) {
	s := &shop{}
	r := open(t, s)
	r.until("the page and its rows", r.says("Three left"))
	if gaps := r.page.View().Gaps(); len(gaps) > 0 {
		t.Errorf("gaps %q", gaps)
	}
	heard := r.heard["stock.changed"]
	if heard == nil {
		t.Fatal("the page listens to nothing")
	}
	heard()
	r.until("the rows again", func() bool { return s.times("stock.list") == 2 })
	core.FireUnmount(r.page)
	if len(r.heard) > 0 {
		t.Error("it still listens once it is gone")
	}
}

// What was typed just before the screen goes away is with the server all the same.
func TestPage_ClosedWhileSomebodyTypes(t *testing.T) {
	s := &shop{}
	r := open(t, s)
	r.until("the page and its rows", r.says("Three left"))
	core.FindByID(r.page, "stock-count").(*inputs.TextInput).SetText("4")
	core.FireUnmount(r.page)
	r.until("what was typed", func() bool { return s.times("stock.count") == 1 })
}

// What was typed last is what the server has in the end, and what was pressed goes after that,
// also when the screen goes away while something is on its way.
func TestPage_ClosedWhileTheServerIsSlow(t *testing.T) {
	s := &shop{hold: make(chan struct{})}
	r := open(t, s)
	goOn := sync.OnceFunc(func() { close(s.hold) })
	t.Cleanup(goOn) // before the server is closed, which waits for it
	r.until("the page and its rows", r.says("Three left"))
	count := core.FindByID(r.page, "stock-count").(*inputs.TextInput)
	count.SetText("4")
	r.press("stock-list")
	r.until("the first change", s.begun.Load)
	count.SetText("5")
	core.FireUnmount(r.page)
	testwait.StaysDo(t, 100*time.Millisecond, "nothing overtakes it", r.step, func() bool { return s.times("stock.file")+s.times("stock.count") == 0 })
	goOn()
	r.until("what was pressed", func() bool { return s.times("stock.file") == 1 && s.times("stock.count") == 2 })
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Equal(s.counts, []string{"4", "5"}) || s.asked[len(s.asked)-1] != "stock.file" {
		t.Errorf("counts %q, asked %q", s.counts, s.asked)
	}
}

// Where the owner has no page the screen says so, leads back, and shows the page once the
// owner has it.
func TestPage_NotThere(t *testing.T) {
	s := &shop{without: true}
	r := open(t, s)
	r.until("what is wrong", r.page.Missing)
	says := core.FindByID(r.page, "served-missing").(*inputs.EmptyState)
	if says.Title != "This page could not be loaded" || !says.IsVisible() || says.Bounds().H < 20 {
		t.Errorf("it says %q in %+v", says.Title, says.Bounds())
	}
	r.press("served-missing-close")
	if !r.closed {
		t.Error("nothing leads back")
	}
	s.mu.Lock()
	s.without = false
	s.mu.Unlock()
	r.press("served-missing-action")
	r.until("the page and its rows", r.says("Three left"))
	if r.page.Missing() || core.FindByID(r.page, "served-missing") != nil {
		t.Error("it still says that there is none")
	}
}

// What was asked for one person is not shown to the next.
func TestPage_SignedOut(t *testing.T) {
	s := &shop{}
	r := open(t, s)
	r.key = ""
	testwait.Until(t, 10*time.Second, "the answer", func() bool { return len(r.posts) > 0 })
	r.step()
	if r.page.View() != nil {
		t.Error("a page came for who has signed out")
	}
}

// Who is signed out for a moment, and then is again as before, goes on. Nothing comes to the
// screen meanwhile, and what is pressed then is not held up by what was on its way.
func TestPage_SignedInAgain(t *testing.T) {
	for what, sent := range map[string]bool{"signed out before the answer": true, "signed out before it is sent": false} {
		t.Run(what, func(t *testing.T) {
			s := &shop{hold: make(chan struct{})}
			r := open(t, s)
			goOn := sync.OnceFunc(func() { close(s.hold) })
			t.Cleanup(goOn)
			r.until("the page and its rows", r.says("Three left"))
			core.FindByID(r.page, "stock-count").(*inputs.TextInput).SetText("4")
			if !sent {
				r.key = ""
			}
			r.press("stock-list")
			if sent {
				r.until("the change", s.begun.Load)
				r.key = ""
				goOn()
				testwait.Until(t, 10*time.Second, "the answer", func() bool { return len(r.posts) > 0 })
			}
			r.step()
			r.page.OnUpdate()
			if len(r.notes) > 0 || s.times("stock.file") > 0 {
				t.Errorf("signed out: said %v, asked %q", r.notes, s.asked)
			}
			r.key = "a-key"
			r.page.OnUpdate()
			if !sent {
				if len(r.notes) != 1 {
					t.Errorf("said %v of what was not sent", r.notes)
				}
				r.press("stock-list")
			}
			r.until("what is pressed", func() bool { return s.times("stock.file") == 1 })
		})
	}
}

func TestGaps(t *testing.T) {
	gaps, err := Gaps("stock", "stock", stock, words)
	if err != nil || len(gaps) > 0 {
		t.Errorf("%v %q", err, gaps)
	}
	if gaps, _ = Gaps("stock", "stock", stock, servedpage.NewVocabulary("Label", "Container")); len(gaps) == 0 {
		t.Error("nothing is missed without buttons")
	}
}

// A screen of several pages shows those that are there, each as high as what is in it.
func TestSections(t *testing.T) {
	srv := httptest.NewServer(&shop{})
	t.Cleanup(srv.Close)
	posts := make(chan func(), 100)
	left := 0
	one := Options{Owner: "stock", Kind: "stock", Words: words, Client: func() *gql.Client { return gql.New(srv.URL+"/query", "a-key") },
		Post: func(f func()) { posts <- f }, Notify: func(notify.Note) {}}
	other := one
	other.Kind = "another"
	s := NewSections("shop", "The shop", func() { left++ }, []Options{one, other, one})
	testwait.UntilDo(t, 10*time.Second, "the pages", func() {
		select {
		case f := <-posts:
			f()
		default:
			s.Measure(render.Constraints{MaxW: 800, MaxH: 600})
			s.Layout(render.Rect{W: 800, H: 600})
		}
	}, func() bool { return s.pages[0].View() != nil && s.pages[2].View() != nil && s.pages[1].Missing() })
	s.Measure(render.Constraints{MaxW: 800, MaxH: 600})
	s.Layout(render.Rect{W: 800, H: 600})
	if s.pages[1].IsVisible() {
		t.Error("a page that is not there takes a place")
	}
	if a, b := s.pages[0].Bounds(), s.pages[2].Bounds(); a.H < 20 || a.H > 300 || b.Y < a.Y+a.H {
		t.Errorf("the pages lie at %+v and %+v", a, b)
	}
	core.FindByID(s, "sections-back").(*inputs.Button).TriggerClick()
	if left != 1 {
		t.Error("the arrow does not lead back")
	}
}

// Where none of the pages is there, the screen says so once and not nothing, and asks for all
// of them again.
func TestSections_NoneThere(t *testing.T) {
	at := &shop{without: true}
	srv := httptest.NewServer(at)
	t.Cleanup(srv.Close)
	posts := make(chan func(), 100)
	one := Options{Owner: "stock", Kind: "stock", Words: words, Client: func() *gql.Client { return gql.New(srv.URL+"/query", "a-key") },
		Post: func(f func()) { posts <- f }, Notify: func(notify.Note) {}}
	s := NewSections("shop", "The shop", nil, []Options{one, one, one})
	until := func(what string, cond func() bool) {
		t.Helper()
		testwait.UntilDo(t, 10*time.Second, what, func() {
			select {
			case f := <-posts:
				f()
			default:
			}
		}, cond)
	}
	shown := func() (n int) {
		for _, p := range s.pages {
			if p.IsVisible() {
				n++
			}
		}
		return n
	}
	until("the one that says so", func() bool { return s.none })
	if shown() != 1 || !s.pages[0].IsVisible() {
		t.Errorf("%d say so", shown())
	}
	at.mu.Lock()
	at.without = false
	at.mu.Unlock()
	core.FindByID(s.pages[0], "served-missing-action").(*inputs.Button).TriggerClick()
	until("all of them", func() bool {
		return shown() == 3 && !slices.ContainsFunc(s.pages, func(p *Page) bool { return p.Missing() })
	})
}
