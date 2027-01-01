package wikipage

import (
	"errors"
	"io/fs"
	"net/url"
	"strings"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/nav"
)

// An address is "#/<prefix>/<clean URL of the page>", then "?draft=<id>" for a
// page of a draft, then "#<heading>". Pages are found the way links are, so an
// address keeps working in its older forms: "#/wiki/<slug>" too. The list of drafts
// is "#/<prefix>/?view=drafts", which no page can have: the "?" of a name is escaped. How
// the translations stand is "?view=languages", with "&draft=<id>" for a draft's. A
// search is "?view=search&q=<words>" with how and where (searchAsk), and the answer
// sheet "?view=answers". In a wiki of several repositories the name of any but the first
// follows the prefix.

// navigator is the part of nav.Router the page uses. soloRouter is one for an
// application that is only this wiki.
type navigator interface {
	Go(url string) error
	Current() string
	Back() bool
	Forward() bool
}

// place is what an address names.
type place struct {
	repo   string // set in a wiki of several repositories, see Page.repoOf
	ref    files.Ref
	href   string // the page as a link from the root
	anchor string
	drafts bool   // the list of drafts, and no page
	langs  bool   // how the translations stand, and no page
	search string // a search or the list of questions, and no page: "?" and its searchAsk, encoded
	view   string // what "view" asks for, of the repository href may name, and its query
	query  string
	led    bool // one of the wiki's redirects led here
}

// escapeSegment escapes s so that it holds none of "/?#%" and spaces.
func escapeSegment(s string) string { return url.PathEscape(s) }

// address formats the address of a page of ref.
func address(prefix string, ref files.Ref, pagePath, anchor string) string {
	if wikifs.IsDataFile(pagePath) {
		return addressOf(prefix, ref, pagePath, anchor)
	}
	return addressOf(prefix, ref, wikifs.CleanURL(wikifs.Slug(pagePath)), anchor)
}

// addressOf is address for a page by its clean URL.
func addressOf(prefix string, ref files.Ref, link, anchor string) string {
	var b strings.Builder
	b.WriteString("#")
	if prefix != "" {
		b.WriteString("/" + escapeSegment(prefix))
	}
	for i, seg := range strings.Split(link, "/") {
		if i > 0 {
			b.WriteString("/")
		}
		b.WriteString(escapeSegment(seg))
	}
	if ref != "" {
		b.WriteString("?draft=" + url.QueryEscape(string(ref)))
	}
	if anchor != "" {
		b.WriteString("#" + url.PathEscape(anchor))
	}
	return b.String()
}

// parsePlace reads what follows the prefix of an address, percent-decoded once
// already when decoded is true (nav.Router does that).
func parsePlace(rest string, decoded bool) place {
	un := func(s string) string {
		if decoded {
			return s
		}
		if d, err := url.PathUnescape(s); err == nil {
			return d
		}
		return s
	}
	var pl place
	body, anchor, _ := strings.Cut(rest, "#")
	body, query, _ := strings.Cut(body, "?")
	if q, err := url.ParseQuery(query); err == nil {
		pl.ref = files.Ref(q.Get("draft"))
		pl.view, pl.query = q.Get("view"), query
		if pl.view == "" {
			pl.query = ""
		}
		pl.settle(strings.Trim(body, "/") == "")
	}
	if a, err := url.PathUnescape(anchor); err == nil {
		anchor = a
	}
	pl.href, pl.anchor = "/"+strings.TrimLeft(un(body), "/"), anchor
	return pl
}

// settle makes of what "view" asks for the list or the search it means, at the root of a
// repository; a page has no such view.
func (pl *place) settle(root bool) {
	pl.drafts, pl.langs, pl.search = root && pl.view == draftsQuery, root && pl.view == languagesQuery, ""
	if root && (pl.view == searchQuery || pl.view == answersQuery) {
		pl.search = "?" + pl.query
	}
}

// Address is the address of a page of the draft shown, "" when the host gave
// the wiki no addresses.
func (p *Page) Address(pagePath, anchor string) string {
	if p.opts.Routes == nil {
		return ""
	}
	link := pagePath
	if !wikifs.IsDataFile(link) {
		link = p.wiki.PageURL(p.ref, pagePath)
	}
	return p.inRepo(addressOf(p.opts.Routes.Prefix, p.ref, link, anchor))
}

// draftsQuery is what the address of the list of drafts asks for.
const draftsQuery = "drafts"

// draftsAddress is the address of the list of drafts, "" without addresses.
func (p *Page) draftsAddress() string {
	if p.opts.Routes == nil {
		return ""
	}
	return p.inRepo(address(p.opts.Routes.Prefix, "", "/_index.md", "")) + "?view=" + draftsQuery
}

// languagesQuery is what the address of the languages asks for.
const languagesQuery = "languages"

// languagesAddress is the address of how the translations of ref stand, "" without
// addresses.
func (p *Page) languagesAddress(ref files.Ref) string {
	if p.opts.Routes == nil {
		return ""
	}
	at := p.inRepo(address(p.opts.Routes.Prefix, "", "/_index.md", "")) + "?view=" + languagesQuery
	if ref != "" {
		at += "&draft=" + url.QueryEscape(string(ref))
	}
	return at
}

// paneAddress is the address of what is in the place of the pages.
func (p *Page) paneAddress() string {
	switch p.pane {
	case languagesID:
		return p.languagesAddress(p.tongues.ref)
	case searchID:
		return p.searchAddress(p.search.ask)
	}
	return p.draftsAddress()
}

// Back and Forward move through the pages visited. False means there is nowhere
// to go.
func (p *Page) Back() bool { return p.nav != nil && p.nav.Back() }

// Forward is Back the other way.
func (p *Page) Forward() bool { return p.nav != nil && p.nav.Forward() }

func (p *Page) wireRoutes() {
	r := p.opts.Routes
	switch {
	case r == nil:
	case r.Prefix == "":
		solo := newSoloRouter(func(rest string) { p.follow(parsePlace(rest, false)) })
		p.nav = solo
		p.unroute = append(p.unroute, solo.close)
	case r.Router != nil:
		p.nav = hostRouter{r.Router, p}
		p.unroute = append(p.unroute, r.Router.HandleRoute(r.Prefix, func(rest []string) error {
			if r.Raise != nil {
				r.Raise()
			}
			// The page remembers the address as it was written: a changed form
			// would be a second entry in the history.
			at := "#/" + escapeSegment(r.Prefix)
			for _, seg := range rest {
				at += "/" + escapeSegment(seg)
			}
			r.Router.Showing(p, at)
			pl := parsePlace(strings.Join(rest, "/"), true)
			if !p.started || p.bind.Token == "" {
				p.early = &pl
				p.start()
				return nil
			}
			p.follow(pl)
			return nil
		}))
	}
}

// hostRouter is an application's router as the wiki uses it: the page tells what
// it shows (nav.Router.Showing), so while another page of the application is in
// front the address stays that page's, and going back to the wiki finds the page
// that was open.
type hostRouter struct {
	*nav.Router
	page *Page
}

// Go implements navigator.
func (h hostRouter) Go(url string) error {
	h.Showing(h.page, url)
	return nil
}

// routeAtStart opens the page the browser's address names when the wiki owns
// every address. With a Prefix the host's router restores the address.
func (p *Page) routeAtStart() bool {
	if solo, ok := p.nav.(*soloRouter); ok {
		return solo.restore()
	}
	return false
}

// addressChanged gives the page in front its address, unless the address
// already stands for it.
func (p *Page) addressChanged(pagePath, anchor string) {
	if p.nav == nil || pagePath == "" || p.following || p.pane != "" || p.atPath == pagePath && p.atAnchor == anchor && !p.newRef {
		return
	}
	p.newRef = false
	p.atPath, p.atAnchor = pagePath, anchor
	p.give(p.Address(pagePath, anchor))
}

// give makes address the current one. What it names shows already, or is about to.
func (p *Page) give(address string) {
	if p.nav == nil {
		return
	}
	p.following = true
	_ = p.nav.Go(address)
	p.following = false
}

// follow opens what an address names. The draft changes first, after the
// question about unsaved text.
func (p *Page) follow(pl place) {
	if !p.repos.in {
		p.repos.asked = func() { p.follow(pl) } // whether it names a repository is not known yet
		return
	}
	p.followIn(p.repoOf(pl))
}

// followIn is follow once the repository is known.
func (p *Page) followIn(pl place) {
	if pl.repo != p.repos.name {
		p.guard(func() {
			p.leavePage()
			p.changeRepo(pl.repo)
			p.followIn(pl)
		}, p.stayed)
		return
	}
	if pl.drafts {
		p.leavePage()
		p.aside.wanted = pl.ref // "&draft=<id>": that draft's details are open
		p.showDrafts(true)
		p.loadDrafts()
		p.countDrafts()
		return
	}
	if pl.search != "" {
		p.showSearchFor(parseAsk(pl.search[1:]))
		return
	}
	if pl.langs {
		p.leavePage()
		p.showPane(languagesID)
		p.tongues.look(pl.ref)
		return
	}
	if pl.ref != p.ref {
		p.guard(func() {
			p.showDrafts(false)
			p.leavePage()
			if pl.ref != "" && p.draftsIn && p.draftRow(pl.ref) == nil {
				p.created[pl.ref] = p.draftsAsked
				p.loadDrafts()
			}
			p.useRef(pl.ref)
			p.newRef = false
			p.followHere(pl)
		}, p.stayed)
		return
	}
	p.showDrafts(false)
	p.newRef = false
	p.followHere(pl)
}

// stayed gives the address back to where somebody is who was led elsewhere and stayed.
func (p *Page) stayed() {
	if p.pane != "" {
		p.give(p.paneAddress())
		return
	}
	p.newRef = true
	p.addressChanged(p.active, "")
}

// here is the page and heading that the current address stands for.
func (p *Page) here() place {
	return place{repo: p.repos.name, ref: p.ref, href: p.atPath, anchor: p.atAnchor}
}

// leavePage remembers how far down the page in front is, for the way back to it.
func (p *Page) leavePage() {
	if p.docs.EditorAt(p.active) != nil && p.atPath == p.active {
		p.left[p.here()] = p.docs.ScrollOffset(p.active)
	}
}

// scrollTo shows the page in front from a heading, or, when the browser's Back or
// Forward led to it, from where it was left.
func (p *Page) scrollTo(anchor string) {
	if y, was := p.left[p.here()]; was && p.returning && p.atPath == p.active {
		p.docs.ScrollBack(p.active, y)
		return
	}
	p.docs.ScrollTo(p.active, anchor)
}

// followHere opens the page of an address in the draft that is shown. The address of an
// attachment downloads it, over the page that is open or else the front page.
func (p *Page) followHere(pl place) {
	if !wikifs.IsAttachmentLink(pl.href) {
		p.followPage(pl)
		return
	}
	p.fetch("", pl.href, func() { p.followPage(pl) }, func() {
		// The address stays the file's until the next page has its own: one in front of it
		// in the history would have Back lead to the file again and again.
		p.newRef = true
		if p.active == "" {
			p.openHome()
		}
	})
}

func (p *Page) followPage(pl place) {
	ref := p.ref
	show := func(pagePath string, missing bool) {
		p.leavePage()
		p.returning = true
		p.atPath, p.atAnchor = pagePath, pl.anchor
		if missing {
			p.showMissing(pagePath)
			return
		}
		p.show(pagePath, pl.anchor)
	}
	p.wiki.LoadPages(ref, func(pages []wikifs.Page, err error) {
		if p.ref != ref {
			return
		}
		guess := guessPath(p.frontPage(), pl.href)
		if err != nil {
			show(guess, false)
			return
		}
		// An address from before the pages owned them all.
		old, was := strings.CutPrefix(pl.href, "/wiki/")
		if _, ok := resolveHref(p.frontPage(), pl.href, pages); !ok && was {
			if pagePath, ok := resolveHref(p.frontPage(), "/"+old, pages); ok {
				show(pagePath, false)
				return
			}
		}
		p.resolve(p.frontPage(), pl.href, pages, func(pagePath string, err error) {
			var moved *wikifs.ElsewhereError
			if errors.As(err, &moved) {
				if to, ok := p.placeAt(moved.Address); ok && !pl.led {
					to.led = true
					if to.anchor == "" {
						to.anchor = pl.anchor
					}
					p.follow(to) // under the address that was asked for, as an older form of it
					return
				}
				show(guess, true)
				return
			}
			if err != nil {
				show(guess, errors.Is(err, fs.ErrNotExist))
				return
			}
			show(pagePath, false)
		})
	})
}

// placeAt reads a whole address, "#/...". ok is false for one of another page of the
// application.
func (p *Page) placeAt(address string) (pl place, ok bool) {
	rest := strings.TrimPrefix(address, "#")
	if r := p.opts.Routes; r != nil && r.Prefix != "" {
		if rest, ok = strings.CutPrefix(rest, "/"+escapeSegment(r.Prefix)); !ok || rest != "" && !strings.HasPrefix(rest, "/") {
			return place{}, false
		}
	}
	return parsePlace(rest, false), true
}

// visit goes to an address of the application, as for a link.
func (p *Page) visit(address string) {
	switch r := p.nav.(type) {
	case *soloRouter:
		r.visit(address)
	case hostRouter:
		_ = r.Router.Go(address)
	default:
		if pl, ok := p.placeAt(address); ok {
			pl.led = true
			p.follow(pl)
		}
	}
}

// soloRouter moves between a wiki's own addresses, for an application with no
// other pages: a stack of its own, mirrored in the browser's history.
//
// **invariant:** open runs only for an address other than the current one.
type soloRouter struct {
	open          func(rest string)
	current       string
	back, forward []string
	unsubscribe   func()
}

func newSoloRouter(open func(rest string)) *soloRouter {
	r := &soloRouter{open: open}
	r.unsubscribe = browser.SubscribeHistoryChanged(r.arrived)
	return r
}

func (r *soloRouter) close() { r.unsubscribe() }

// Current implements navigator.
func (r *soloRouter) Current() string { return r.current }

// Go implements navigator: it records url. The page is already open, or the
// caller opens it.
func (r *soloRouter) Go(url string) error {
	if url == r.current {
		return nil
	}
	if r.current != "" {
		r.back = append(r.back, r.current)
	}
	r.forward, r.current = nil, url
	browser.PushHistory(url)
	return nil
}

func (r *soloRouter) travel(from, to *[]string) bool {
	if len(*from) == 0 {
		return false
	}
	url := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, r.current)
	r.current = url
	browser.ReplaceHistory(url)
	r.open(strings.TrimPrefix(url, "#"))
	return true
}

// Back implements navigator.
func (r *soloRouter) Back() bool { return r.travel(&r.back, &r.forward) }

// Forward implements navigator.
func (r *soloRouter) Forward() bool { return r.travel(&r.forward, &r.back) }

// arrived follows the browser: its Back and Forward, and a typed address.
func (r *soloRouter) arrived(url string) {
	if url == "" || url == r.current {
		return
	}
	switch {
	case len(r.back) > 0 && r.back[len(r.back)-1] == url:
		r.back = r.back[:len(r.back)-1]
		r.forward = append(r.forward, r.current)
	case len(r.forward) > 0 && r.forward[len(r.forward)-1] == url:
		r.forward = r.forward[:len(r.forward)-1]
		r.back = append(r.back, r.current)
	default:
		if r.current != "" {
			r.back = append(r.back, r.current)
		}
		r.forward = nil
	}
	r.current = url
	r.open(strings.TrimPrefix(url, "#"))
}

// visit goes to url and opens it, as for a link.
func (r *soloRouter) visit(url string) {
	if url != r.current {
		_ = r.Go(url)
		r.open(strings.TrimPrefix(url, "#"))
	}
}

// restore opens the browser's address, if it has one.
func (r *soloRouter) restore() bool {
	url := browser.Current()
	if url == "" {
		return false
	}
	r.current = url
	r.open(strings.TrimPrefix(url, "#"))
	return true
}
