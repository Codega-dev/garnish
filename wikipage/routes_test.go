package wikipage

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/nav"
)

func TestAddresses(t *testing.T) {
	for _, c := range []struct{ prefix, ref, path, anchor, want, href string }{
		{"", "", "/_index.md", "", "#/", "/"},
		{"", "", "/guides/_index.md", "", "#/guides/", "/guides/"},
		{"", "", "/guides/setup.md", "next-steps", "#/guides/setup/#next-steps", "/guides/setup/"},
		{"wiki", "", "/_index.md", "", "#/wiki/", ""},
		{"wiki", "d1", "/a b/ü.md", "x", "#/wiki/a%20b/%C3%BC/?draft=d1#x", ""},
		{"", "a/b c", "/a.md", "", "#/a/?draft=a%2Fb+c", "/a/"},
	} {
		got := address(c.prefix, files.Ref(c.ref), c.path, c.anchor)
		if got != c.want {
			t.Errorf("address(%q, %q, %q, %q) = %q, want %q", c.prefix, c.ref, c.path, c.anchor, got, c.want)
		}
		if c.prefix != "" {
			continue // the router takes the prefix off
		}
		if pl := parsePlace(strings.TrimPrefix(got, "#"), false); pl != (place{ref: files.Ref(c.ref), href: c.href, anchor: c.anchor}) {
			t.Errorf("parsePlace(%q) = %+v", got, pl)
		}
	}
}

func solo() Options { return Options{Routes: &Routes{}} }

// A wiki that is the whole application: every address is its own.
func TestSoloAddresses(t *testing.T) {
	h := history(t, "")
	r := open(t, setup{opts: solo()})
	r.showing("/_index.md")
	r.page("/guides/setup.md")
	r.page("/guides/_index.md")
	if want := []string{"#/guides/setup/", "#/guides/"}; !slices.Equal(h.pushed, want) {
		t.Errorf("pushed %q, want %q", h.pushed, want)
	}
	// The browser's Back, and the page's own.
	h.arrive("#/guides/setup/")
	r.showing("/guides/setup.md")
	if !r.p.Forward() {
		t.Fatal("no Forward after Back")
	}
	r.showing("/guides/_index.md")
	if !r.p.Back() {
		t.Fatal("no Back")
	}
	r.showing("/guides/setup.md")
	if len(h.pushed) != 2 {
		t.Errorf("travelling pushed %q", h.pushed[2:])
	}
	// A typed address, with a heading.
	h.arrive("#/guides/setup/#next-steps")
	r.quiet(0)
	r.showing("/guides/setup.md")
	h.arrive("#/")
	r.showing("/_index.md")
	// Older forms from chat answers.
	h.arrive("#/wiki/guides/tools")
	r.showing("/guides/tools.md")
}

func TestStartsAtTheBrowsersAddress(t *testing.T) {
	h := history(t, "#/guides/setup/?draft=d1#next-steps")
	r := open(t, setup{opts: solo(), srv: func(s *wikifake.Server) {
		s.Pages["d1"]["guides/setup.md"] = doc("Setup guide", strings.Repeat("Draft text.\n\n", 80)+"## Next steps\n\nEnd.\n\n"+strings.Repeat("More.\n\n", 80))
	}})
	r.showing("/guides/setup.md")
	if r.p.ref != "d1" {
		t.Errorf("draft = %q", r.p.ref)
	}
	r.until("the heading", func() bool { return r.ed().ScrollOffset() > 200 })
	if len(h.pushed) != 0 {
		t.Errorf("starting pushed %q", h.pushed)
	}
	r.until("the rights", func() bool { return r.p.access.Edit })
	r.until("the page in edit mode", func() bool { ed := r.p.docs.EditorAt("/guides/setup.md"); return ed != nil && ed.Editable() })
}

// An address that leads nowhere says so, and offers what to do.
func TestAnUnknownAddress(t *testing.T) {
	h := history(t, "#/guides/instal/")
	r := open(t, setup{opts: solo()})
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "There is no page at /guides/instal/") })
	r.until("the rights", func() bool { return r.p.accessIn })
	r.action("Find a page")
	if !r.isOpen("wiki-find-dialog") {
		t.Fatal("no search")
	}
	r.p.findPages("tool")
	r.row(r.p.findList(), "Tools  ·  /guides/tools/")
	r.showing("/guides/tools.md")
	if r.notice() != "" {
		t.Errorf("notice = %q", r.notice())
	}
	h.arrive("#/about/?draft=nope")
	r.until("the missing draft", func() bool { return r.notice() != "" })
}

// host is an application with pages of its own around the wiki.
type host struct {
	pages  []core.Widget
	active int
	change core.Publisher[int]
}

func (h *host) PageCount() int                           { return len(h.pages) }
func (h *host) PageAt(i int) core.Widget                 { return h.pages[i] }
func (h *host) Active() int                              { return h.active }
func (h *host) SubscribePageChanged(fn func(int)) func() { return h.change.Subscribe(fn) }
func (h *host) Select(i int) {
	if i != h.active {
		h.active = i
		h.change.Publish(i)
	}
}

// Under a prefix the wiki answers its own addresses and no others.
func TestAddressesUnderAPrefix(t *testing.T) {
	h := history(t, "")
	app := &host{pages: []core.Widget{core.NewBaseWidget("files"), core.NewBaseWidget("guides"), core.NewBaseWidget("wiki-page")}}
	router := nav.New(app)
	raised := 0
	r := open(t, setup{opts: Options{Routes: &Routes{Prefix: "wiki", Router: router, Raise: func() { raised++; app.Select(2) }}}})
	app.pages[2] = r.p
	app.Select(2)
	h.pushed = nil
	r.showing("/_index.md")
	if len(h.pushed) != 0 {
		t.Errorf("opening the wiki pushed %q", h.pushed)
	}
	r.page("/guides/setup.md")
	if router.Current() != "#/wiki/guides/setup" || raised != 0 {
		t.Errorf("current = %q, raised %d", router.Current(), raised)
	}
	// Another page of the application keeps its address, though a wiki folder has
	// the same name.
	if err := router.Go("#/guides"); err != nil || app.Active() != 1 {
		t.Fatalf("Go: %v, active %d", err, app.Active())
	}
	if r.p.active != "/guides/setup.md" {
		t.Error("the wiki took another page's address")
	}
	if err := router.Go("#/wiki/guides/tools?draft=d1"); err != nil {
		t.Fatal(err)
	}
	if err := router.Go("#/wiki/guides/tools/?draft=d1#x"); err != nil {
		t.Fatal(err)
	}
	r.until("the draft's page", func() bool { return r.p.ref == "d1" && r.p.active == "/guides/tools.md" })
	if app.Active() != 2 {
		t.Error("the wiki was not raised")
	}
	for router.Back() && router.Current() != "#/wiki/guides/setup" {
	}
	r.until("back", func() bool { return r.p.ref == "" && r.p.active == "/guides/setup.md" })
	// Unmounted, it leaves the router.
	r.p.close()
	if err := router.Go("#/wiki/about"); err == nil {
		t.Error("the route outlived the page")
	}
}

// Leaving a draft by an address asks about unsaved text, and staying puts the
// address back.
func TestAnAddressDoesNotLoseText(t *testing.T) {
	h := history(t, "#/about/?draft=d1")
	r := open(t, setup{opts: solo()})
	r.until("the draft", func() bool { return r.p.active == "/about.md" && r.p.docs.Editable() && r.ed().Editable() })
	r.typeText("mine ")
	h.arrive("#/guides/setup/")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-cancel")
	contains(t, "text", r.ed().Source(), "mine ")
	if h.url != "#/about/?draft=d1" {
		t.Errorf("address = %q", h.url)
	}
}

// Back and Forward show a page from where it was left, also when its tab was closed. A
// link starts at the top, or at its heading.
func TestBackLeadsToWhereThePageWasLeft(t *testing.T) {
	pages := site()
	pages["guides/setup.md"] = doc("Setup guide", strings.Repeat("Coil the ropes.\n\n", 120)+"## Next steps\n\nRest.\n\n"+strings.Repeat("Sweep.\n\n", 120))
	h := history(t, "#/guides/setup/")
	r := open(t, setup{pages: pages, opts: Options{Routes: &Routes{}}})
	r.showing("/guides/setup.md")
	r.frame()
	at := func(want int) {
		t.Helper()
		r.until("the page to be at "+strconv.Itoa(want), func() bool { return r.ed().ScrollOffset() == want })
		r.quiet(50 * time.Millisecond)
		if got := r.ed().ScrollOffset(); got != want {
			t.Errorf("then it went to %d", got)
		}
	}
	r.ed().SetScrollOffset(700)
	r.p.OpenHref("/about/")
	r.showing("/about.md")
	h.arrive("#/guides/setup/")
	r.showing("/guides/setup.md")
	at(700)

	h.arrive("#/about/")
	r.showing("/about.md")
	r.p.docs.ClosePath("/guides/setup.md")
	h.arrive("#/guides/setup/")
	r.showing("/guides/setup.md")
	at(700)

	// Within one page too.
	r.p.OpenHref("/guides/setup/#next-steps")
	r.until("the heading", func() bool { return r.ed().ScrollOffset() > 1000 })
	heading := r.ed().ScrollOffset()
	h.arrive("#/guides/setup/")
	at(700)
	r.ed().SetScrollOffset(300)
	h.arrive("#/guides/setup/#next-steps")
	at(heading)
	h.arrive("#/guides/setup/")
	at(300)

	r.p.OpenHref("/about/")
	r.showing("/about.md")
	r.p.docs.ClosePath("/guides/setup.md")
	r.p.OpenHref("/guides/setup/")
	r.showing("/guides/setup.md")
	at(0)
}

// A link may be an address of the wiki itself, as it is copied from the browser.
func TestALinkThatIsAnAddress(t *testing.T) {
	history(t, "")
	r := open(t, setup{opts: solo()})
	r.showing("/_index.md")
	r.page("/about.md")
	r.p.followLink("/about.md", core.ClassifyLink("#/guides/setup/"))
	r.showing("/guides/setup.md")
	if !r.p.Back() {
		t.Fatal("no Back")
	}
	r.showing("/about.md")
}
