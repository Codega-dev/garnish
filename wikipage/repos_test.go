package wikipage

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// yard is the second repository of the tests: it has a page the first has too, and one
// it has not.
func yard(more ...func(*wikifake.Server)) func(*wikifake.Server) {
	return func(s *wikifake.Server) {
		y := s.AddRepo("yard", "The yard", "g-yard", map[string]string{
			"_index.md":       doc("Yard", "The cranes are here. The [first page](#/guides/setup/)."),
			"guides/setup.md": doc("Yard setup", "Rails first."),
			"cranes.md":       doc("Cranes", "Three of them."),
		})
		y.Drafts["d1"].Name = "Yard draft"
		for _, fn := range more {
			fn(y)
		}
	}
}

func (r *rig) pickRepo(value string) {
	r.Helper()
	pick := r.p.repos.picker.pick
	pick.SetValue(value)
	r.p.repos.picker.picked()
	r.frame()
}

func (r *rig) tabs() []string {
	tabs := r.widget("wiki-drafts-repos").(*inputs.TabView)
	var out []string
	for i := range tabs.RailLen() {
		label := tabs.HeaderButton(i).Label.Text
		if n := tabs.TabBadgeCount(i); n > 0 {
			label += " " + string(rune('0'+n))
		}
		if i == tabs.Active() {
			label = "[" + label + "]"
		}
		out = append(out, label)
	}
	return out
}

// repoOfCalls are the repositories the calls to op named, one after the other.
func (r *rig) repoOfCalls(op string) []string {
	var out []string
	for _, q := range r.srv.Requests(op) {
		name, _ := q.Body["repo"].(string)
		out = append(out, name)
	}
	return out
}

// A wiki of one repository shows nothing of repositories, and its calls name none.
func TestOneRepositoryShowsNoChoice(t *testing.T) {
	r := open(t, setup{})
	r.showing("/_index.md")
	if r.visible("wiki-repo-pick") {
		t.Error("there is a choice of one")
	}
	r.p.OpenDrafts()
	r.until("the drafts", func() bool { return r.p.draftRow("d1") != nil })
	if r.visible("wiki-drafts-repos") {
		t.Error("there are tabs for one repository")
	}
	for _, q := range r.srv.Requests("page") {
		if _, named := q.Body["repo"]; named {
			t.Errorf("a call names a repository: %v", q.Body)
		}
	}
}

// The picker shows another repository, with its own pages, drafts and rights.
func TestPickARepository(t *testing.T) {
	srv := yard(func(y *wikifake.Server) { y.Access = map[string]any{"read": true, "edit": false, "publish": false} })
	h := history(t, "")
	r := open(t, setup{srv: srv, opts: Options{Routes: &Routes{}}})
	r.showing("/_index.md")
	if !r.visible("wiki-repo-pick") || r.p.repos.picker.pick.Value() != firstRepoPick {
		t.Fatalf("the picker shows %q", r.p.repos.picker.pick.Value())
	}
	if r.p.repos.picker.pick.SortOptions {
		t.Error("the repositories are not in the order the server has them in")
	}
	r.until("the rights", func() bool { return r.p.accessIn && r.p.access.Edit })
	r.page("/about.md")
	r.pickRepo("yard")
	r.until("the yard's front page", func() bool { return r.p.active == "/_index.md" && strings.Contains(r.ed().Source(), "cranes") })
	if h.url != "#/yard/" {
		t.Errorf("the address is %q", h.url)
	}
	r.until("the yard's rights and drafts", func() bool { return r.p.accessIn && !r.p.access.Edit && r.p.draftsIn })
	if r.p.draftName("d1") != "Yard draft" || !r.p.MayEdit() {
		t.Errorf("draft %q, may edit somewhere: %v", r.p.draftName("d1"), r.p.MayEdit())
	}
	r.page("/cranes.md")
	if h.url != "#/yard/cranes/" {
		t.Errorf("the address is %q", h.url)
	}
	// Back to the page of the first repository, and forward again.
	r.p.Back()
	r.p.Back()
	r.until("the first repository", func() bool { return r.p.Repo() == "" && r.p.active == "/about.md" })
	if r.p.repos.picker.pick.Value() != firstRepoPick {
		t.Errorf("the picker shows %q", r.p.repos.picker.pick.Value())
	}
	r.p.Forward()
	r.p.Forward()
	r.until("the cranes", func() bool { return r.p.Repo() == "yard" && r.p.active == "/cranes.md" })
}

// searchOfRepos serves a search page that has the slot for the choice of a repository, in s
// and in the yard, which it answers. It finds the page that href gives for a repository's
// name, by its address in there.
func searchOfRepos(s *wikifake.Server, href map[string]string) (y *wikifake.Server) {
	page := strings.NewReplacer(
		`	by_word :=`, `	where := inputs.NewContainer("where")
	where.SetVisible(false)
	search.AddChild(where)
	by_word :=`,
		`"Records": [{"Fields": [`, `"Slots": [{"Target": "where", "Name": "repositories"}],
  "Records": [{"Fields": [{"Target": "where", "Column": "repositories", "Property": "Visible"}, `).Replace(searchPage)
	view := func(s *wikifake.Server) { s.Views = []map[string]string{{"kind": "search", "source": page}} }
	view(s)
	yard(view, func(s *wikifake.Server) { y = s })(s)
	s.Answer = func(op string, req map[string]any) (int, any, bool) {
		repo, _ := req["repo"].(string)
		rows := []any{map[string]any{"key": "a", "label": "Found", "record": map[string]any{"href": href[repo]}}}
		return http.StatusOK, map[string]any{"rows": rows}, op == "search.query"
	}
	return y
}

// searchChoice is the choice of a repository in the search, nil where none shows.
func (r *rig) searchChoice() *inputs.ComboBox {
	pick, _ := core.FindByID(r.p.search, "wiki-search-repo").(*inputs.ComboBox)
	if pick == nil {
		return nil
	}
	for w := core.Widget(pick); w != nil; w = w.Parent() {
		if !w.Base().IsVisible() {
			return nil
		}
	}
	return pick
}

// chooseToSearch picks the repository called title in the search, with the pointer and keys.
func (r *rig) chooseToSearch(title string) {
	r.Helper()
	r.pickOption(r.searchChoice(), title)
}

// The search is in the repository that is shown, and another one is chosen in it: the same
// words are looked for there, under an address of their own, and what is found opens there.
func TestSearchInAnotherRepository(t *testing.T) {
	h := history(t, "")
	srv := func(s *wikifake.Server) { searchOfRepos(s, map[string]string{"": "/about/", "yard": "/cranes/"}) }
	r := open(t, setup{srv: srv, opts: Options{Routes: &Routes{}}})
	r.showing("/_index.md")
	r.p.OpenSearch("rope")
	r.until("the choice", func() bool { return r.searchChoice() != nil })
	first := r.searchChoice()
	if first.Value() != firstRepoPick {
		t.Errorf("it starts with %q", first.Value())
	}
	core.FindByID(r.p.search, "find").(*inputs.TextInput).SetText("winch") // and not sent
	r.chooseToSearch("The yard")
	r.until("the search in the yard", func() bool { return r.p.Repo() == "yard" && r.searchChoice() != nil && r.searchChoice() != first })
	r.until("the words there", func() bool {
		calls := r.srv.Requests("search.query")
		return len(calls) > 0 && calls[len(calls)-1].Body["repo"] == "yard" && calls[len(calls)-1].Body["query"] == "winch"
	})
	if r.searchChoice().Value() != "yard" || !strings.HasPrefix(h.url, "#/yard/?view=search&") || !strings.HasSuffix(h.url, "q=winch") {
		t.Errorf("shows %q at %q", r.searchChoice().Value(), h.url)
	}
	found := core.FindByID(r.p.search, "found").(*inputs.Tree)
	r.until("what is found", func() bool { return len(found.VisibleNodes()) == 1 })
	r.row(found, "Found")
	r.until("the page in the yard", func() bool { return r.p.Repo() == "yard" && r.p.active == "/cranes.md" })

	r.p.OpenSearch("")
	r.p.search.back()
	r.until("the yard again", func() bool { return !r.p.SearchShown() && r.p.Repo() == "yard" })
}

// Who may read one repository is offered no choice in the search until there is another.
func TestSearchInTheOnlyRepository(t *testing.T) {
	var y *wikifake.Server
	r := open(t, setup{srv: func(s *wikifake.Server) {
		y = searchOfRepos(s, map[string]string{"": "/about/"})
		y.Access = map[string]any{"read": false}
	}})
	r.showing("/_index.md")
	r.p.OpenSearch("rope")
	found := func() *inputs.Tree { in, _ := core.FindByID(r.p.search, "found").(*inputs.Tree); return in }
	r.until("what is found", func() bool { return found() != nil && len(found().VisibleNodes()) == 1 })
	if r.searchChoice() != nil || core.FindByID(r.p.search, "where").Base().IsVisible() {
		t.Error("it offers a choice of one")
	}
	r.srv.With(func() { y.Access = map[string]any{"read": true} })
	r.p.refresh()
	r.until("the choice", func() bool { return r.searchChoice() != nil })
	r.srv.With(func() { y.Access = map[string]any{"read": false} })
	r.p.refresh()
	r.until("no choice again", func() bool { return r.searchChoice() == nil })
}

// An address names the repository, for a page, a draft and the list of drafts, and a
// link in a page can lead to another.
func TestAddressesOfRepositories(t *testing.T) {
	srv := yard()
	h := history(t, "#/yard/guides/setup/?draft=d1")
	r := open(t, setup{srv: srv, opts: Options{Routes: &Routes{}}})
	r.until("the yard's draft", func() bool { return r.p.Repo() == "yard" && r.p.ref == "d1" && r.p.active == "/guides/setup.md" })
	contains(t, "the page", r.ed().Source(), "Rails first")

	h.arrive("#/guides/setup/")
	r.until("the first's page", func() bool { return r.p.Repo() == "" && r.p.active == "/guides/setup.md" })
	contains(t, "the page", r.ed().Source(), "Do this first")

	h.arrive("#/yard/?view=drafts")
	r.until("the yard's drafts", func() bool {
		return r.p.DraftsShown() && r.p.Repo() == "yard" && r.p.draftRow("d1") != nil && r.p.draftName("d1") == "Yard draft"
	})
	h.arrive("#/yard/")
	r.until("the front page", func() bool { return !r.p.DraftsShown() && r.p.active == "/_index.md" })
	r.p.followLink("/_index.md", core.ClassifyLink("#/guides/setup/"))
	r.until("the page the link leads to", func() bool { return r.p.Repo() == "" && r.p.active == "/guides/setup.md" })
	if h.url != "#/guides/setup/" {
		t.Errorf("the address is %q", h.url)
	}

	r.p.OpenHref("/yard/cranes/#top")
	r.until("a hit of the search", func() bool { return r.p.Repo() == "yard" && r.p.active == "/cranes.md" })
	r.p.OpenHref("/about/")
	r.until("a hit in the first", func() bool { return r.p.Repo() == "" && r.p.active == "/about.md" })

	h.arrive("#/shed/cranes/")
	r.until("that there is no such page", func() bool { return r.p.missing != nil && r.p.Repo() == "" })
}

// A redirect of the wiki's leads to a page of another repository, for an address and for
// a link in a page. Two that lead to each other lead nowhere.
func TestARedirectIntoAnotherRepository(t *testing.T) {
	srv := yard(func(y *wikifake.Server) { y.Moved = map[string]string{"loop": "#/old/loop"} })
	h := history(t, "#/old/cranes/#top")
	r := open(t, setup{srv: func(s *wikifake.Server) {
		srv(s)
		s.Moved = map[string]string{"old/cranes": "#/yard/cranes", "old/loop": "#/yard/loop"}
	}, opts: Options{Routes: &Routes{}}})
	r.until("the page of the yard", func() bool { return r.p.Repo() == "yard" && r.p.active == "/cranes.md" })
	if h.url != "#/old/cranes/#top" || len(h.pushed) != 0 {
		t.Errorf("the address is %q, pushed %q", h.url, h.pushed)
	}

	h.arrive("#/")
	r.until("the front page", func() bool { return r.p.Repo() == "" && r.p.active == "/_index.md" })
	r.p.followLink("/_index.md", core.ClassifyLink("/old/cranes"))
	r.until("the page the link leads to", func() bool { return r.p.Repo() == "yard" && r.p.active == "/cranes.md" })
	if h.url != "#/yard/cranes" {
		t.Errorf("the link's address is %q", h.url)
	}

	h.arrive("#/old/loop")
	r.until("that there is no such page", func() bool { return r.p.missing != nil })
}

// Somebody who may read only the second repository starts there, and sees nothing of the
// first: no choice, and no page at its addresses.
func TestOnlyTheSecondRepository(t *testing.T) {
	srv := yard()
	r := open(t, setup{srv: func(s *wikifake.Server) {
		srv(s)
		s.Access = map[string]any{"read": false, "edit": false, "publish": false}
	}})
	r.showing("/_index.md")
	contains(t, "the page", r.ed().Source(), "cranes")
	if r.p.Repo() != "yard" || r.visible("wiki-repo-pick") {
		t.Errorf("shows %q, with a choice: %v", r.p.Repo(), r.visible("wiki-repo-pick"))
	}
	if n := r.notice(); n != "" {
		t.Errorf("it says %q", n)
	}
	r.p.OpenHref("/about/")
	r.until("that there is no such page", func() bool { return r.p.missing != nil })
}

// Somebody loses the right to the repository that is open. Nobody picked another one: the
// page stays, with what is typed, and says so, and each that is left can be picked.
func TestARepositoryThatMayNoLongerBeRead(t *testing.T) {
	var y *wikifake.Server
	srv := yard(func(s *wikifake.Server) { y = s })
	r := open(t, setup{srv: func(s *wikifake.Server) {
		srv(s)
		s.AddRepo("dock", "The dock", "g-dock", map[string]string{"_index.md": doc("Dock", "Ships.")})
	}})
	pick := r.p.repos.picker.pick
	r.until("the choice", func() bool { return r.visible("wiki-repo-pick") })
	r.pickOption(pick, "The yard")
	r.until("the yard", func() bool { return r.p.Repo() == "yard" && r.p.active != "" })
	r.draft("d1")
	r.typeText("mine ")
	r.srv.With(func() { y.Access = map[string]any{"read": false, "edit": false, "publish": false} })
	r.p.refresh()
	r.until("the repositories that are left", func() bool { return len(r.p.Repos()) == 2 })
	if got := pick.Options()[pick.Selected]; r.p.Repo() != "yard" || got != "The yard" || r.isOpen("wiki-ask-dialog") {
		t.Errorf("in %q, picked %q, asks: %v", r.p.Repo(), got, r.isOpen("wiki-ask-dialog"))
	}
	contains(t, "notice", r.notice(), "You may no longer read “The yard”", "unsaved text is still in its tabs")
	if got := r.p.repoGroup(); got != "g-yard" {
		t.Errorf("its channels are those of %q", got)
	}
	contains(t, "text", r.ed().Source(), "mine ")
	r.pickOption(pick, "Wiki")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-other")
	r.until("the first repository", func() bool { return r.p.Repo() == "" && r.p.active != "" })
	if pick.Value() != firstRepoPick || slices.Contains(pick.Options(), "The yard") || r.notice() != "" {
		t.Errorf("picked %q of %q, notice %q", pick.Value(), pick.Options(), r.notice())
	}
}

// With one left there is still a way to it, from the page and from the list of drafts, and
// who gets the right back is told no more.
func TestTheOnlyRepositoryThatIsLeft(t *testing.T) {
	var y *wikifake.Server
	r := open(t, setup{srv: yard(func(s *wikifake.Server) { y = s })})
	r.until("the choice", func() bool { return r.visible("wiki-repo-pick") })
	may := func(read bool) {
		r.srv.With(func() { y.Access = map[string]any{"read": read, "edit": read, "publish": read} })
		r.p.refresh()
		r.until("the answer", func() bool { return (r.p.repos.lost == nil) == read })
	}
	lose := func() {
		r.pickOption(r.p.repos.picker.pick, "The yard")
		r.until("the yard", func() bool { return r.p.Repo() == "yard" && r.p.active != "" })
		may(false)
		contains(t, "notice", r.notice(), "You may no longer read “The yard”")
	}
	lose()
	may(true)
	if n := r.notice(); strings.Contains(n, "no longer") {
		t.Errorf("still says %q", n)
	}
	may(false)
	r.action("Go to “Wiki”")
	r.until("the first repository", func() bool { return r.p.Repo() == "" && r.p.active != "" })
	if r.visible("wiki-repo-pick") {
		t.Error("there is a choice of one")
	}

	may(true)
	r.until("the choice", func() bool { return r.visible("wiki-repo-pick") })
	lose()
	r.p.OpenDrafts()
	tabs := r.widget("wiki-drafts-repos").(*inputs.TabView)
	r.still(tabs)
	if got := r.tabs(); tabs.Active() != 1 || !strings.Contains(got[1], "The yard") {
		t.Errorf("the tabs say %q", got)
	}
	b := tabs.HeaderButton(0).Bounds()
	r.clickAt(b.X+b.W/2, b.Y+b.H/2)
	r.until("the first repository's drafts", func() bool { return r.p.Repo() == "" && r.p.DraftsShown() })
}

// Unsaved text is asked about before another repository shows, and staying changes
// nothing.
func TestChangingTheRepositoryAsks(t *testing.T) {
	srv := yard()
	r := open(t, setup{srv: srv})
	r.draft("d1")
	r.typeText("mine ")
	r.pickRepo("yard")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-cancel")
	if r.p.Repo() != "" || r.p.repos.picker.pick.Value() != firstRepoPick {
		t.Fatalf("shows %q, picked %q", r.p.Repo(), r.p.repos.picker.pick.Value())
	}
	contains(t, "text", r.ed().Source(), "mine ")
	r.pickRepo("yard")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-ok") // saves it
	r.until("the yard", func() bool { return r.p.Repo() == "yard" && r.p.active != "" })
	r.srv.With(func() { contains(t, "saved", r.srv.Pages["d1"]["_index.md"], "mine ") })
	if got := r.repoOfCalls("save_many"); !slices.Equal(got, []string{""}) {
		t.Errorf("saved in %q", got)
	}
}

// When the save before the change fails the repository stays, and the picker names it.
func TestTheRepositoryStaysWhenTheSaveFails(t *testing.T) {
	r := open(t, setup{srv: yard()})
	r.draft("d1")
	r.typeText("mine ")
	r.refuse("save_many", http.StatusBadGateway, "", "the server is busy")
	r.pickOption(r.p.repos.picker.pick, "The yard")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-ok")
	r.until("the failure", func() bool { return strings.Contains(r.notice(), "Not saved") })
	if got := r.p.repos.picker.pick.Value(); r.p.Repo() != "" || got != firstRepoPick {
		t.Errorf("in %q, picked %q", r.p.Repo(), got)
	}
}

// So do the tabs above the drafts, where the other one can be asked for again.
func TestTheTabStaysWhenTheSaveFails(t *testing.T) {
	r := open(t, setup{srv: yard()})
	r.draft("d1")
	r.typeText("mine ")
	r.refuse("save_many", http.StatusBadGateway, "", "the server is busy")
	r.p.OpenDrafts()
	r.until("the tabs", func() bool { return len(r.tabs()) == 2 })
	tabs := r.widget("wiki-drafts-repos").(*inputs.TabView)
	for range 2 {
		r.still(tabs)
		b := tabs.HeaderButton(1).Bounds()
		r.clickAt(b.X+b.W/2, b.Y+b.H/2)
		r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
		saves := len(r.srv.Requests("save_many"))
		r.press("wiki-ask-ok")
		r.until("the failure", func() bool { return len(r.srv.Requests("save_many")) > saves && len(r.p.saving) == 0 })
		if r.p.Repo() != "" || tabs.Active() != 0 {
			t.Errorf("in %q, the tabs say %q", r.p.Repo(), r.tabs())
		}
	}
}

// A question about a draft goes away with its repository, also when the other one has a
// draft of the same name.
func TestAQuestionGoesWithItsRepository(t *testing.T) {
	r := open(t, setup{srv: yard()})
	r.draft("d1")
	r.p.discard("d1")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.pickRepo("yard")
	r.until("the yard", func() bool { return r.p.Repo() == "yard" })
	if r.isOpen("wiki-ask-dialog") {
		t.Error("the question is still open")
	}
}

// The list of drafts has a tab for each repository with how many drafts it has, which
// follow the server's events; what is done in one is done there.
func TestDraftsOfSeveralRepositories(t *testing.T) {
	var y *wikifake.Server
	srv := yard(func(o *wikifake.Server) { y = o })
	r := open(t, setup{srv: func(s *wikifake.Server) { srv(s); twoDrafts(s) }})
	r.showing("/_index.md")
	r.p.OpenDrafts()
	r.until("the tabs", func() bool { return slices.Equal(r.tabs(), []string{"[Wiki 2]", "The yard 1"}) })
	y.With(func() {
		y.Pages["d9"] = map[string]string{"_index.md": doc("Yard", "New.")}
		y.Drafts["d9"] = &wikifake.Draft{Name: "Ninth", Creator: "ada@example.com"}
	})
	r.until("the subscription", func() bool { return r.srv.Subs.Open() > 0 })
	y.Put("d9", "_index.md", doc("Yard", "Newer."))
	r.until("the new count", func() bool { return slices.Equal(r.tabs(), []string{"[Wiki 2]", "The yard 2"}) })

	b := r.widget("wiki-drafts-repos").(*inputs.TabView).HeaderButton(1).Bounds()
	r.clickAt(b.X+b.W/2, b.Y+b.H/2)
	r.until("the yard's drafts", func() bool {
		return r.p.Repo() == "yard" && r.p.draftRow("d9") != nil && r.p.draftRow("d2") == nil && r.p.accessIn
	})
	if got := r.tabs(); !slices.Equal(got, []string{"Wiki 2", "[The yard 2]"}) {
		t.Errorf("tabs %q", got)
	}
	r.onDraft("d1", "publish")
	r.sends("d1")
	r.until("one to go", func() bool { return r.p.draftRow("d1") == nil })
	r.until("its count", func() bool { return slices.Equal(r.tabs(), []string{"Wiki 2", "[The yard 1]"}) })
	if got := r.repoOfCalls("draft.publish"); !slices.Equal(got, []string{"yard"}) {
		t.Errorf("published in %q", got)
	}
	if !r.has("d1", "about.md") {
		t.Error("the first repository's draft of the same name is gone")
	}
	r.press("wiki-drafts-back")
	r.until("the yard's front page", func() bool { return !r.p.DraftsShown() && r.p.active == "/_index.md" })
	contains(t, "the page", r.ed().Source(), "cranes")
}

// People edit a page together within its repository and group only.
func TestCoEditingInARepository(t *testing.T) {
	r := open(t, setup{})
	r.p.repos.list = nil
	if got, want := repoChannelFor("g-yard", "yard", files.Ref("d/1"), "/guides/setup.md"), "doc.wiki_repo.g-yard/yard/d%2F1/guides/setup.md"; got != want {
		t.Errorf("channel %q, want %q", got, want)
	}
	srv := yard()
	relay := groupRelay{memRelay: newMemRelay("u1")}
	r = open(t, setup{srv: srv, bind: func(b *Binding) { b.Relay = relay }})
	r.showing("/_index.md")
	r.pickRepo("yard")
	r.draft("d1")
	r.until("the channel", func() bool { return len(relay.channels()) > 0 })
	if got := relay.channels(); len(got) != 1 || !strings.HasPrefix(got[0], "for g-yard: doc.wiki_repo.g-yard/yard/d1/_index.md") {
		t.Errorf("channels %q", got)
	}
	// A relay that knows no groups would be heard outside: nothing is sent on it.
	plain := newMemRelay("u1")
	r = open(t, setup{srv: srv, bind: func(b *Binding) { b.Relay = plain }})
	r.draft("d1")
	r.quiet(100 * time.Millisecond)
	if got := plain.channels(); len(got) != 0 {
		t.Errorf("channels without a group: %q", got)
	}
}
