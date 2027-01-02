package wikipage

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/collab"
	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// A wiki can have several repositories, each with its own pages, drafts, languages and
// roles (the plugin's WIKI_REPOSITORIES). The page shows one of them at a time: a picker
// above the list of pages changes it, and so do the tabs of the list of drafts and an
// address, in which the name of any but the first follows the prefix. A wiki with one
// repository, or for a person who may read only one, shows none of this.

// firstRepoPick stands for the first repository, whose name is "", in the picker, whose
// options need a value.
const firstRepoPick = "\x00first"

// reposState is what the page knows of the wiki's repositories.
//
// **invariant:** list has the repositories the person may read, as the server last said;
// it is empty until then and for a server that knows of one only.
// **invariant:** lost is the repository shown, and not in list.
type reposState struct {
	list   []wikifs.Repo
	lost   *wikifs.Repo // the one shown, when the person may not read it any more
	in     bool         // the server has answered
	name   string       // the repository shown, "" for the first
	asked  func()       // what waits for the answer: the last address or link to open
	heard  string       // the group whose events listen asked for
	picker *RepoPicker

	counts   map[string]int            // drafts of each, as last counted
	counting map[string]*wikifs.WikiFS // counts under way
	soon     map[string]bool           // counts about to be asked for
	tabs     *data.Strings             // the titles of those with a tab above the drafts
	syncing  bool                      // the tabs change to follow the page
}

// Repos are the wiki's repositories that the person may read, once the server has
// answered; none from a server that knows of one only.
func (p *Page) Repos() []wikifs.Repo { return slices.Clone(p.repos.list) }

// Repo is the name of the repository shown, "" for the wiki's first.
func (p *Page) Repo() string { return p.repos.name }

// MayEdit reports whether the person may edit in the repository shown or in another.
func (p *Page) MayEdit() bool {
	return p.access.Edit || slices.ContainsFunc(p.repos.list, func(r wikifs.Repo) bool { return r.Access.Edit })
}

// OpenRepo shows the front page of a repository, after asking about unsaved text.
func (p *Page) OpenRepo(name string) {
	if name == p.repos.name || p.repoRow(name) == nil {
		return
	}
	p.guard(func() {
		p.leavePage()
		p.changeRepo(name)
		p.OpenHome()
	}, p.syncRepos)
}

// shownRepos are the repositories to choose from: those the person may read, and the one
// that is shown also when they may not any more.
func (p *Page) shownRepos() []wikifs.Repo {
	if p.repos.lost == nil {
		return p.repos.list
	}
	return append(slices.Clone(p.repos.list), *p.repos.lost)
}

func (p *Page) repoRow(name string) *wikifs.Repo {
	list := p.shownRepos()
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}

// takeRepos takes the server's answer to which repositories there are. The one that is
// shown stays, with what is typed in it, when it is not among them any more.
func (p *Page) takeRepos(list []wikifs.Repo) {
	shown, was := p.repoRow(p.repos.name), p.repos.lost
	p.repos.list, p.repos.lost = list, nil
	if shown != nil && p.repoRow(p.repos.name) == nil {
		p.repos.lost = shown
	}
	if p.repos.lost != was {
		p.sync() // lostRepo
	}
}

// lostRepo says that the person may not read the repository shown any more, nil when they
// may. Every call to the server fails then, and none of those failures says why.
func (p *Page) lostRepo() *notice {
	if p.repos.lost == nil {
		return nil
	}
	n := &notice{severity: inputs.NoticeWarning, text: "You may no longer read “" + p.repos.lost.Title + "”, or it is gone." + p.keepsText()}
	if home := p.repoRow(p.homeRepo()); home != nil && home.Name != p.repos.name {
		n.actions = []noticeAction{{"Go to “" + home.Title + "”", func() { p.OpenRepo(home.Name) }}}
	}
	return n
}

// repoGroup is the group of the repository shown, "" for a wiki without groups.
func (p *Page) repoGroup() string {
	if r := p.repoRow(p.repos.name); r != nil {
		return r.GroupID
	}
	return ""
}

// relay carries co-editing in the repository shown. In one of a group its channels are
// the group's: a relay that cannot keep to a group carries nothing, and drafts are edited
// alone.
func (p *Page) relay() collab.Relay {
	group := p.repoGroup()
	if group == "" || p.bind.Relay == nil {
		return p.bind.Relay
	}
	if r, ok := p.bind.Relay.(collab.GroupRelay); ok {
		return r.ForGroup(group)
	}
	return nil
}

// repoChannelFor is channelFor in a repository of a group.
func repoChannelFor(group, repo string, ref files.Ref, pagePath string) string {
	return "doc.wiki_repo." + group + "/" + repo + "/" + escapeSegment(string(ref)) + pagePath
}

// forgetRepos is for another server or person.
func (p *Page) forgetRepos() {
	p.repos = reposState{picker: p.repos.picker, counts: map[string]int{}, counting: map[string]*wikifs.WikiFS{}, soon: map[string]bool{}}
}

// loadRepos asks which repositories there are. The first answer decides where the page
// starts, so an address waits for it. A server that does not answer, or knows no such
// question, has one.
func (p *Page) loadRepos() {
	p.wiki.Repos(func(list []wikifs.Repo, err error) {
		if errors.Is(err, wikifs.ErrServerSwitched) {
			return
		}
		first := !p.repos.in
		p.repos.in = true
		if err == nil {
			p.takeRepos(list)
		}
		home := p.homeRepo()
		if first && home != p.repos.name {
			p.changeRepo(home)
			if p.repos.asked == nil {
				p.openHome()
			}
		}
		if group := p.repoGroup(); first || group != p.repos.heard {
			p.repos.heard = group
			p.listen()
			p.applyMode()
		}
		p.syncRepos()
		p.countDrafts()
		if asked := p.repos.asked; asked != nil {
			p.repos.asked = nil
			asked()
		}
	})
}

// homeRepo is the repository of an address that names none: the first, or for a person
// who may not read that one the first they may.
func (p *Page) homeRepo() string {
	if len(p.repos.list) == 0 || slices.ContainsFunc(p.repos.list, func(r wikifs.Repo) bool { return r.Name == "" }) {
		return ""
	}
	return p.repos.list[0].Name
}

// changeRepo shows the published pages of another repository. As useRef it asks nothing.
func (p *Page) changeRepo(name string) {
	if p.draftsIn && p.draftsErr == nil {
		p.repos.counts[p.repos.name] = len(p.drafts)
	}
	clear(p.repos.soon) // their timers go
	p.useRepo(name)
	p.loadAccess()
	p.loadDrafts()
	p.loadSchema()
	p.sync()
}

// splitRepo cuts the name of a repository off a link from the root. ok is false when it
// begins with none.
func (p *Page) splitRepo(href string) (name, rest string, ok bool) {
	name, rest, _ = strings.Cut(strings.TrimPrefix(href, "/"), "/")
	bare := rest == ""
	if at := strings.IndexAny(name, "?#"); at >= 0 && bare { // "/name#heading"
		name, rest = name[:at], name[at:]
	}
	if name == "" || p.repoRow(name) == nil {
		return "", "", false
	}
	return name, "/" + rest, true
}

// repoOf finds the repository a place is in.
func (p *Page) repoOf(pl place) place {
	pl.repo = p.homeRepo()
	if name, rest, ok := p.splitRepo(pl.href); ok {
		pl.repo, pl.href = name, rest
		pl.settle(rest == "/")
	}
	pl.view, pl.query = "", ""
	return pl
}

// inRepo is an address of the first repository's as one of the repository shown.
func (p *Page) inRepo(address string) string {
	if p.repos.name == "" {
		return address
	}
	head := "#"
	if pre := p.opts.Routes.Prefix; pre != "" {
		head += "/" + escapeSegment(pre)
	}
	return head + "/" + escapeSegment(p.repos.name) + strings.TrimPrefix(address, head)
}

// openInRepo opens a link from the root of the site when it leads out of the repository
// shown or names it. false leaves it to the caller.
func (p *Page) openInRepo(href string) bool {
	if !p.started {
		return false
	}
	if !p.repos.in {
		p.repos.asked = func() { p.OpenHref(href) }
		return true
	}
	name, rest, ok := p.splitRepo(href)
	if !ok {
		name, rest = p.homeRepo(), href
	}
	open := func() {
		p.uncover()
		p.openHrefFrom("", rest)
	}
	switch {
	case name != p.repos.name:
		p.guard(func() {
			p.leavePage()
			p.changeRepo(name)
			open()
		}, nil)
	case ok:
		open()
	}
	return ok || name != p.repos.name
}

// syncRepos shows the choice of repositories.
func (p *Page) syncRepos() {
	several := len(p.shownRepos()) > 1
	p.docs.ExplorerHeader().SetVisible(several)
	p.syncRepoTabs()
	p.search.syncRepos()
	if !several {
		return
	}
	p.offerRepos(p.repos.picker.pick)
}

// offerRepos has pick show the repositories, and the one that is shown as the choice.
func (p *Page) offerRepos(pick *inputs.ComboBox) {
	list := p.shownRepos()
	options := make([]inputs.ComboOption, len(list))
	for i, r := range list {
		options[i] = inputs.ComboOption{Value: r.Name, Label: r.Title, Detail: r.Description}
		if r.Name == "" {
			options[i].Value = firstRepoPick
		}
	}
	offer(pick, options, cmp.Or(p.repos.name, firstRepoPick))
}

// pickedRepo is the name of the repository that is chosen in pick.
func pickedRepo(pick *inputs.ComboBox) string {
	if name := pick.Value(); name != firstRepoPick {
		return name
	}
	return ""
}

// searchRepos is the choice of the repository to search, for the plugin's page; nil in a
// wiki with one.
func (p *Page) searchRepos() core.Widget {
	if len(p.shownRepos()) < 2 {
		return nil
	}
	return newSearchRepoPick(p)
}

// searchRepo looks for the same in another repository, also for words that are typed and
// not looked for yet, after asking about unsaved text.
func (p *Page) searchRepo(name string) {
	if name == p.repos.name || p.repoRow(name) == nil {
		return
	}
	ask := p.search.ask
	ask.guides, ask.unlisted = nil, false // those of the one that is left
	if v := p.search.served.view; v != nil {
		if in := firstField(v); in != nil {
			ask.query = strings.TrimSpace(in.Text())
		}
	}
	p.guard(func() {
		p.changeRepo(name)
		p.showSearchFor(ask)
		p.give(p.searchAddress(p.search.ask))
	}, nil)
}

// syncRepoTabs shows a tab for each repository above the list of drafts, with how many
// drafts it has.
func (p *Page) syncRepoTabs() {
	tabs := p.lookup("wiki-drafts-repos").(*inputs.TabView)
	list := p.shownRepos()
	tabs.SetVisible(len(list) > 1)
	p.lookup("wiki-drafts-rule").Base().SetVisible(!tabs.IsVisible()) // the tabs have a line of their own
	if !tabs.IsVisible() {
		return
	}
	p.repos.syncing = true
	defer func() { p.repos.syncing = false }()
	titles := make([]string, len(list))
	for i, r := range list {
		titles[i] = r.Title
	}
	if p.repos.tabs == nil {
		p.repos.tabs = data.NewStrings()
		tabs.SetSource(data.NewStringsRows(p.repos.tabs))
	}
	if !slices.Equal(titles, p.repos.tabs.All()) {
		p.repos.tabs.SetAll(titles)
	}
	for i, r := range list {
		n := p.repos.counts[r.Name]
		shown := r.Name == p.repos.name
		if shown && p.draftsIn {
			n = len(p.drafts)
		}
		tabs.SetTabBadgeCount(i, n)
		if b := tabs.TabBadge(i); b != nil { // a number of drafts is no alarm
			b.Fill, b.TextColor = theme.TokenColor(theme.ColorPrimary), theme.TokenColor(theme.ColorOnPrimary)
		}
		if shown {
			tabs.Select(i)
		}
	}
}

// draftsRepoPicked shows the drafts of another repository, in the place of these. Until it
// does, if it does, the tabs say which one is open still.
func (p *Page) draftsRepoPicked(i int) {
	list := p.shownRepos()
	if p.repos.syncing || i < 0 || i >= len(list) || list[i].Name == p.repos.name {
		return
	}
	name := list[i].Name
	p.syncRepoTabs()
	p.guard(func() {
		p.changeRepo(name)
		p.give(p.draftsAddress())
		p.countDrafts()
	}, nil)
}

// countDrafts counts the drafts of the repositories that are not shown, for the tabs.
func (p *Page) countDrafts() {
	if !p.DraftsShown() || len(p.repos.list) < 2 {
		return
	}
	for _, r := range p.repos.list {
		if r.Name != p.repos.name {
			p.count(r.Name)
		}
	}
}

func (p *Page) count(name string) {
	w := wikifs.New(p.bind.Endpoint, p.bind.Token)
	w.SetRepo(name)
	p.repos.counting[name] = w
	w.Drafts(func(list []wikifs.Draft, err error) {
		if p.repos.counting[name] != w {
			return
		}
		delete(p.repos.counting, name)
		if err == nil { // else the last count stays
			p.repos.counts[name] = len(list)
			p.syncRepoTabs()
		}
	})
}

// countSoon counts again after a change in a repository that is not shown.
func (p *Page) countSoon(name string) {
	if !p.DraftsShown() || p.repos.soon[name] || p.repoRow(name) == nil {
		return
	}
	p.repos.soon[name] = true
	p.after(400*time.Millisecond, func() {
		delete(p.repos.soon, name)
		if name != p.repos.name {
			p.count(name)
		}
	})
}

// pollRepos takes the counts that are in.
func (p *Page) pollRepos() {
	for _, w := range p.repos.counting {
		w.Poll()
	}
}
