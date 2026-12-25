package pages

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
)

// Wiki is the root widget defined by wiki.glimmer.go. Build() (in that
// file) lays out the initial child tree; Wire() connects it to the wiki plugin.
//
// **invariant:** nodeSlug maps every visible TreeNode to its page slug;
// rebuilt by loadTree on each show (wikiTree.OnAppear), alongside the tree itself.
type Wiki struct {
	*core.BaseWidget
	client   *wikiClient
	nodeSlug map[*inputs.TreeNode]string

	// worktree is the draft the viewer saves into ("": default branch,
	// which forks on first save). The server answers it on every save and
	// the drafts dialog clears it when its draft publishes or discards.
	// drafts owns the drafts dialog, built on first open; historyDlg the
	// history dialog likewise.
	worktree   string
	drafts     *wikiDrafts
	historyDlg *wikiHistory

	// saveFile is the scripted-save test seam: when it is non-empty,
	// persistWikiPage writes the page body to that path instead of calling
	// the wiki plugin. Production leaves it empty.
	saveFile string

	// Image assets. A page's markdown references images by a path relative to
	// the page (e.g. "outlined.assets/base.png" on page ".../alert/outlined"),
	// which resolves to a Files-store name-path. fs fetches those bytes; imgCache
	// holds decoded images keyed by resolved name-path. OnLoadImage (a UI-thread
	// call) only reads the cache; prefetchImages fills it off-thread then reloads.
	fs      *omnifs.FilesFS
	curSlug string
	// curAnchor is the heading curSlug was opened at, "" for the top.
	curAnchor string
	// linkAnchor is the heading fragment a cross-page link asked for ("page#
	// heading"): the next loadPage consumes it, so a page opened by hand in
	// the sidebar never inherits a fragment from an earlier link.
	linkAnchor string
	imgMu      sync.Mutex
	imgCache   map[string]image.Image
}

// NewWiki constructs a Wiki: seeds the base widget, runs Build() to install
// the designer-defined layout, then performs any further wiring.
func NewWiki() *Wiki {
	wiki := &Wiki{BaseWidget: core.NewBaseWidget("wiki")}
	wiki.Build()
	return wiki
}

// Retarget repoints the wiki page at client's server without rewiring
// subscriptions: it swaps the plugin client, file backend, and caches, so
// a project switch retargets the page while the tree reloads on its next
// OnAppear. An unparseable endpoint keeps the previous binding.
func (w *Wiki) Retarget(client *gql.Client) {
	baseURL, err := extractBaseURL(client.Endpoint)
	if err != nil {
		return
	}
	w.client = &wikiClient{
		baseURL: baseURL,
		apiKey:  client.APIKey,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
	w.nodeSlug = map[*inputs.TreeNode]string{}
	w.fs = omnifs.NewFilesFS(client)
	w.imgCache = map[string]image.Image{}
}

// Update polls any pending plugin callbacks. Overrides core.BaseWidget.Update
// so that async responses are delivered on the UI goroutine each frame.
func (w *Wiki) Update() {
	if w.client != nil {
		w.client.poll()
	}
}

// Wire connects the wiki page to the wiki plugin running behind client's server.
// It sets the editor flavor, wires the page tree to (re)load whenever the wiki
// page is shown, and wires tree selection to page content loads.
func (w *Wiki) Wire(client *gql.Client) {
	w.Retarget(client)

	editor := core.FindByID(w, "wiki-viewer").(*editors.Editor)
	// OnLoadImage resolves a page's relative image (e.g. "outlined.assets/base.png")
	// to a decoded image from the cache. It runs on the UI/paint thread, so it must
	// not block on the network: it only reads imgCache (prefetchImages fills it off
	// the UI thread, then reloads). A cache miss returns nil — the placeholder box —
	// until the prefetch completes.
	editor.SetFlavor(editors.MarkdownFlavor{OnLoadImage: w.loadImage, Links: w})
	// Cap the wiki prose at a readable line length; on a wide window the text
	// wraps at 750px instead of stretching edge to edge.
	editor.MaxContentWidth = 750

	// The tree's id is directory-unique on purpose: several pages keep a
	// default-named "Tree1", and sharing the id across pages in one
	// directory reads as one widget to directory-scoped checks. (The note
	// lives here, not in Build(): the writer does not keep comments inside a
	// Build body, so a no-op save would drop it.)
	tree := core.FindByID(w, "wikiTree").(*inputs.Tree)

	// (Re)load the page tree every time the wiki page is shown. OnAppear fires
	// on first navigation to the page and on each revisit (StackedWidget fires
	// it on switch), so a page added elsewhere appears without an app restart.
	tree.OnAppear = func() { w.loadTree(tree, editor) }

	// On selection change, load the selected page's content. The signal
	// delivers the newly-selected node (nil when the selection is cleared).
	tree.SubscribeSelectionChanged(func(node *inputs.TreeNode) {
		if node == nil {
			return
		}
		if slug := w.nodeSlug[node]; slug != "" {
			w.loadPage(editor, slug)
		}
	})

	editor.SubscribeLinkActivated(func(target core.LinkTarget) {
		w.followLink(tree, editor, target)
	})

	// Paper toolbar lives above the viewer; programmatic (no .glimmer.go)
	// so designer round-trips of wiki.glimmer.go never touch it. Save
	// shares the same bar and wires the viewer's dirty tracking.
	w.ensureWikiPDFToolbar()
	w.wireWikiSave(editor)
	w.ensureDraftsButton()
	w.ensureHistoryButton()
}

// followLink follows an inline link in the page. External URLs
// (http(s)/mailto) open in the system browser; internal hrefs resolve to
// another wiki page, selecting its sidebar node when present so the nav
// follows. An app URL ("#/tickets/…", core.LinkApp) is opened by the editor
// itself through the installed router, so it is neither a wiki page nor a
// browser link here. A bare in-document anchor ("#heading", core.LinkAnchor)
// is resolved inside the editor itself; an internal href carrying a fragment
// ("page#heading") reaches here, and openWikiHref lands the opened page on
// the heading the fragment names.
func (w *Wiki) followLink(tree *inputs.Tree, editor *editors.Editor, target core.LinkTarget) {
	switch target.Kind {
	case core.LinkExternal:
		if err := browser.OpenURL(target.Href); err != nil {
			editor.Reload("# Couldn't open link\n\n" + err.Error())
		}
	case core.LinkInternal:
		w.openWikiHref(tree, editor, target.Href)
	case core.LinkApp:
		// The editor already handed it to nav.Open.
	}
}

// loadPage fetches a wiki page by slug and renders it in the viewer. Shared by
// tree selection and internal-link navigation. omni-table blocks in the body
// render as live fence embeds (app/omniblocks) during the editor's parse, so
// no pre-materialization happens here. A fragment queued by a cross-page link
// (w.linkAnchor) is consumed here: the page opens at the top, then scrolls to
// the heading the fragment names — one that names no heading leaves it at the
// top.
func (w *Wiki) loadPage(editor *editors.Editor, slug string) {
	w.curSlug = slug
	anchor := w.linkAnchor
	w.linkAnchor = ""
	w.curAnchor = anchor
	nav.Showing(w, wikiPageAppURL(slug))
	w.client.callAsync("wiki.page", map[string]any{"slug": slug}, func(raw []byte, err error) {
		if err != nil {
			editor.Reload("# Couldn't load page\n\n" + err.Error())
			return
		}
		var resp struct {
			Body string `json:"body"`
		}
		if json.Unmarshal(raw, &resp) != nil {
			return
		}
		editor.Reload(resp.Body) // text + placeholders now; images fill in async
		editor.SetScrollOffset(0)
		if anchor != "" {
			editor.ScrollToAnchor(anchor)
		}
		w.prefetchImages(editor, slug, resp.Body, anchor)
	})
}

// imageRefRe captures the URL of a markdown image, ![alt](url). Wiki image URLs
// are page-relative Files-store paths, not http(s); remote URLs are skipped.
var imageRefRe = regexp.MustCompile(`!\[[^\]]*\]\(([^)\s]+)`)

// assetPath resolves a page-relative image URL against the page slug's directory
// into the Files-store name-path, e.g. slug "widgets/display/alert/outlined" +
// "outlined.assets/base.png" -> "widgets/display/alert/outlined.assets/base.png".
func assetPath(slug, ref string) string {
	return path.Join(path.Dir(slug), ref)
}

// loadImage is the editor's OnLoadImage hook: a UI-thread cache read only. It
// resolves the page-relative ref to a name-path and returns the decoded image if
// prefetchImages has cached it, else nil (placeholder) until the prefetch lands.
func (w *Wiki) loadImage(ref string) image.Image {
	if strings.Contains(ref, "://") {
		return nil // remote images aren't part of the Files-store asset set
	}
	w.imgMu.Lock()
	defer w.imgMu.Unlock()
	return w.imgCache[assetPath(w.curSlug, ref)]
}

// prefetchImages downloads and decodes a page's local image assets off the UI
// thread, then reloads the editor so OnLoadImage (a cache read) now returns them.
// A page already fully cached triggers no fetch and no reload. anchor is the
// fragment the page was opened with, if any: the reload that lands the images
// drops the scroll the load asked for (and shifts the layout under it), so the
// heading is asked for again after it.
func (w *Wiki) prefetchImages(editor *editors.Editor, slug, body, anchor string) {
	var want []string // Files-store name-paths, deduped
	seen := map[string]bool{}
	for _, m := range imageRefRe.FindAllStringSubmatch(body, -1) {
		ref := m[1]
		if strings.Contains(ref, "://") {
			continue
		}
		p := assetPath(slug, ref)
		if !seen[p] {
			seen[p] = true
			want = append(want, p)
		}
	}
	if len(want) == 0 {
		return
	}
	// Skip the round-trip if everything this page needs is already decoded.
	w.imgMu.Lock()
	allCached := true
	for _, p := range want {
		if w.imgCache[p] == nil {
			allCached = false
			break
		}
	}
	w.imgMu.Unlock()
	if allCached {
		return
	}

	go func() {
		blobs := w.fs.FetchByNamePaths(context.Background(), want)
		decoded := make(map[string]image.Image, len(blobs))
		for p, b := range blobs {
			if img, err := canvas.DecodeImage(b); err == nil {
				decoded[p] = img
			}
		}
		if len(decoded) == 0 {
			return
		}
		w.client.enqueue(func() {
			w.imgMu.Lock()
			for p, img := range decoded {
				w.imgCache[p] = img
			}
			w.imgMu.Unlock()
			// Only repaint if the user is still on this page.
			if w.curSlug == slug {
				editor.Reload(body)
				// The reload dropped the anchor scroll and the images
				// moved the layout: land on the heading again.
				if anchor != "" {
					editor.ScrollToAnchor(anchor)
				}
			}
		})
	}()
}

// openWikiHref resolves an internal link's href to a wiki page. When the target
// is a node in the current nav tree it selects it (so the sidebar follows and
// the body loads through the selection handler); otherwise it loads the page
// directly. A href that doesn't reduce to a slug is ignored. A fragment on the
// href ("page#heading") rides along: the opened page scrolls to the heading it
// names, and a link to a section of the page already showing goes straight to
// the heading.
func (w *Wiki) openWikiHref(tree *inputs.Tree, editor *editors.Editor, href string) {
	// Path part is the href without its fragment/query: it decides whether
	// this is the root folder page ("/") or a normal page link.
	pathPart := strings.TrimSpace(href)
	if i := strings.IndexByte(pathPart, '#'); i >= 0 {
		pathPart = pathPart[:i]
	}
	if i := strings.IndexByte(pathPart, '?'); i >= 0 {
		pathPart = pathPart[:i]
	}
	var slug string
	if pathPart == "/" {
		// Root folder page: riki's clean URL for the root _index.md. resolveSlug
		// picks a seeded/real _index node when present; otherwise fall back to
		// loading the _index slug directly, since the plugin's tree omits the
		// root page.
		slug = w.resolveSlug("")
		if slug == "" {
			slug = "_index"
		}
	} else {
		raw := wikiSlugFromHref(href)
		if raw == "" {
			return // not a wiki page link (scheme/whitespace) — ignored
		}
		slug = w.resolveSlug(raw)
	}
	if slug == "" {
		return
	}
	frag := wikiAnchorFromHref(href)
	if n := w.nodeForSlug(slug); n != nil {
		if tree.IsSelected(n) {
			// Selecting the already-selected node is a no-op and the page
			// is showing: scroll to the heading directly.
			if frag != "" {
				editor.ScrollToAnchor(frag)
			}
			return
		}
		w.linkAnchor = frag
		tree.Select(n) // fires SubscribeSelectionChanged → loads body + highlights nav
		return
	}
	w.linkAnchor = frag
	w.loadPage(editor, slug)
}

// wikiAnchorFromHref returns the fragment of an internal link href — the part
// after the first "#" — or "" when the href carries none. The fragment is
// handed to the editor's ScrollToAnchor as-is; the heading slug rule is
// glimmer's, never recomputed here.
func wikiAnchorFromHref(href string) string {
	s := strings.TrimSpace(href)
	i := strings.IndexByte(s, '#')
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(s[i+1:])
}

// wikiCleanURL turns a wiki page slug into its riki clean URL: "/dir/page/" for
// a page, "/dir/" for a folder page (_index/index), and "/" for the root. It is
// the only place garnish builds a riki page link.
func wikiCleanURL(slug string) string {
	slug = strings.TrimSpace(slug)
	switch {
	case slug == "_index" || slug == "index":
		return "/"
	case strings.HasSuffix(slug, "/_index"):
		folder := strings.TrimSuffix(slug, "/_index")
		return "/" + folder + "/"
	case strings.HasSuffix(slug, "/index"):
		folder := strings.TrimSuffix(slug, "/index")
		return "/" + folder + "/"
	default:
		return "/" + slug + "/"
	}
}

// resolveSlug maps a slug to the node slug that actually exists in the tree:
// a page first, then its folder page (_index, then index). For the empty slug
// (the root) the candidates are _index then index. When nothing matches it
// returns slug unchanged so the caller loads (and reports) the missing page.
func (w *Wiki) resolveSlug(slug string) string {
	var candidates []string
	if slug == "" {
		candidates = []string{"_index", "index"}
	} else {
		candidates = []string{slug, slug + "/_index", slug + "/index"}
	}
	for _, c := range candidates {
		if w.nodeForSlug(c) != nil {
			return c
		}
	}
	return slug
}

// wikiSlugFromHref reduces an internal link href to a wiki page slug: it drops
// any fragment/query, an optional "wiki://" scheme, leading "./" or "/", and a
// trailing ".md". Any other custom scheme (git://, omni://) reduces to "" —
// cross-context navigation is an app-level concern, not the wiki page's, so the
// link is ignored rather than mis-loaded as a wiki slug.
func wikiSlugFromHref(href string) string {
	s := strings.TrimSpace(href)
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '?'); i >= 0 {
		s = s[:i]
	}
	switch {
	case strings.HasPrefix(s, "wiki://"):
		s = strings.TrimPrefix(s, "wiki://")
	case strings.Contains(s, "://"):
		return "" // a non-wiki custom scheme — not ours to resolve
	}
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	s = strings.TrimSuffix(s, ".md")
	s = strings.TrimSuffix(s, "/")
	return strings.TrimSpace(s)
}

// loadTree fetches the wiki page tree and rebuilds the nav. It runs on every
// show (wikiTree.OnAppear), so pages created elsewhere appear on revisit. The
// open page is reselected after the rebuild when its slug survives, so a
// refresh doesn't lose the reader's place.
func (w *Wiki) loadTree(tree *inputs.Tree, editor *editors.Editor) {
	prevSlug := ""
	if n := tree.SelectedNode(); n != nil {
		prevSlug = w.nodeSlug[n]
	}
	w.client.callAsync("wiki.tree", nil, func(raw []byte, err error) {
		if err != nil {
			// Surface the failure in the viewer rather than leaving a silent
			// empty tree (server unreachable, wrong URL, or wiki plugin not
			// running all land here).
			editor.Reload("# Wiki unavailable\n\n" + err.Error())
			return
		}
		var resp struct {
			Nodes []wikiPageNode `json:"nodes"`
		}
		if json.Unmarshal(raw, &resp) != nil {
			return
		}
		// Rebuild the slug map alongside the tree so stale node pointers from
		// the previous build don't linger.
		w.nodeSlug = map[*inputs.TreeNode]string{}
		root := &inputs.TreeNode{Label: "root", Expanded: true}
		for _, n := range resp.Nodes {
			w.appendTreeNodes(root, n)
		}
		tree.SetRoot(root)
		if prevSlug != "" {
			if n := w.nodeForSlug(prevSlug); n != nil {
				tree.Select(n) // fires SubscribeSelectionChanged → reloads the body
			}
			return
		}
		// A page opened before the first tree arrived (an app URL at
		// startup) has no selected node yet: select it now, keeping its
		// heading. A folder's slug resolves to its folder page only here.
		if w.curSlug != "" {
			slug := w.resolveSlug(w.curSlug)
			if n := w.nodeForSlug(slug); n != nil {
				w.curSlug, w.linkAnchor = slug, w.curAnchor
				tree.Select(n)
			}
		}
	})
}

// nodeForSlug returns the rebuilt tree node mapped to slug, or nil when the
// page no longer exists after a refresh.
func (w *Wiki) nodeForSlug(slug string) *inputs.TreeNode {
	for n, s := range w.nodeSlug {
		if s == slug {
			return n
		}
	}
	return nil
}

// appendTreeNodes recursively converts a wikiPageNode into a *inputs.TreeNode
// subtree and registers each node in w.nodeSlug.
func (w *Wiki) appendTreeNodes(parent *inputs.TreeNode, n wikiPageNode) {
	node := &inputs.TreeNode{Label: n.Title}
	if n.Slug != "" {
		w.nodeSlug[node] = n.Slug
	}
	for _, child := range n.Children {
		w.appendTreeNodes(node, child)
	}
	parent.Children = append(parent.Children, node)
}

// wikiPageNode mirrors the PageNode JSON returned by wiki.tree.
type wikiPageNode struct {
	Slug     string         `json:"slug"`
	Title    string         `json:"title"`
	Weight   float64        `json:"weight"`
	Children []wikiPageNode `json:"children"`
}

// --- wikiClient --------------------------------------------------------------

// wikiClient posts JSON requests to the wiki plugin and delivers responses
// back to the UI goroutine via poll().
//
// **invariant:** pending is only appended from background goroutines and only
// drained by poll(), which runs on the UI goroutine.
type wikiClient struct {
	baseURL string
	apiKey  string
	http    *http.Client

	mu      sync.Mutex
	pending []func()
}

func (c *wikiClient) poll() {
	c.mu.Lock()
	q := c.pending
	c.pending = nil
	c.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

func (c *wikiClient) enqueue(fn func()) {
	c.mu.Lock()
	c.pending = append(c.pending, fn)
	c.mu.Unlock()
}

// callAsync posts to /plugin/{handler} in a background goroutine and enqueues
// the result callback to be drained by poll() on the UI goroutine.
func (c *wikiClient) callAsync(handler string, body any, fn func([]byte, error)) {
	go func() {
		raw, err := c.call(handler, body)
		c.enqueue(func() { fn(raw, err) })
	}()
}

func (c *wikiClient) call(handler string, body any) ([]byte, error) {
	var reqBody []byte
	if body != nil {
		var err error
		reqBody, err = json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("wiki: encode request: %w", err)
		}
	} else {
		reqBody = []byte("{}")
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		c.baseURL+"/plugin/"+handler, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("wiki: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("wiki: %s: %w", handler, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("wiki: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusBadGateway {
			var e struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(payload, &e) == nil && e.Message != "" {
				return nil, fmt.Errorf("wiki: %s: %s", handler, e.Message)
			}
		}
		return nil, fmt.Errorf("wiki: %s: server %d: %s",
			handler, resp.StatusCode, strings.TrimSpace(string(payload)))
	}
	return payload, nil
}

func extractBaseURL(endpoint string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return "", err
	}
	return u.Scheme + "://" + u.Host, nil
}
