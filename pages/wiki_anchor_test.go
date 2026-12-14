package pages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// anchorDoc is a page body whose "# Target Heading" sits below enough filler
// that landing on it scrolls: with a short viewer the heading's position is
// past the fold, so an anchor scroll must move the offset off zero.
const anchorDoc = `# Intro

lead paragraph

filler one

filler two

filler three

filler four

# Target Heading

after the heading
`

// tallDoc is a long body for the opens-at-the-top checks: its content height
// exceeds any scroll offset a previously opened page could leave behind.
func tallDoc() string {
	var b strings.Builder
	b.WriteString("# Tall Page\n\n")
	for i := 1; i <= 80; i++ {
		fmt.Fprintf(&b, "filler line %d\n\n", i)
	}
	return b.String()
}

// anchorMock serves the wiki plugin endpoints the anchor tests touch: page
// bodies by slug (counting every wiki.page fetch), the wiki tree, and — for
// the image test — the Files listing, presigned download, and asset bytes.
// The asset fetch blocks on gate until the test opens it, so the first
// layout always runs against the placeholder and the prefetch reload always
// lands after it.
type anchorMock struct {
	pages map[string]string
	png   []byte
	gate  chan struct{}

	mu        sync.Mutex
	pageCalls int
}

func (m *anchorMock) calls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pageCalls
}

func (m *anchorMock) handler(tsURL func() string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/plugin/wiki.page":
			var req struct {
				Slug string `json:"slug"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			m.mu.Lock()
			m.pageCalls++
			m.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"body": m.pages[req.Slug]})
		case "/plugin/wiki.tree":
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"nodes": []any{}})
		case "/query":
			var req struct {
				Query string `json:"query"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.Contains(req.Query, "filesDownloadURL"):
				json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
					"filesDownloadURL": tsURL() + "/asset/img.png",
				}})
			case strings.Contains(req.Query, "files(limit"):
				json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
					"files": []any{map[string]any{
						"id":          "f1",
						"folderId":    "",
						"filename":    "img.png",
						"confirmedAt": "2026-01-01T00:00:00Z",
					}},
					"folders": []any{},
				}})
			default:
				http.NotFound(w, r)
			}
		case "/asset/img.png":
			<-m.gate
			w.Header().Set("Content-Type", "image/png")
			w.Write(m.png)
		default:
			http.NotFound(w, r)
		}
	})
}

// anchorFixture is a Wiki wired to a mock wiki plugin, plus the nav tree and
// viewer the tests drive. openGate releases the image test's asset fetch.
type anchorFixture struct {
	w        *Wiki
	tree     *inputs.Tree
	editor   *editors.Editor
	mock     *anchorMock
	openGate func()
}

func newAnchorFixture(t *testing.T, pages map[string]string, pngBytes []byte) *anchorFixture {
	t.Helper()
	m := &anchorMock{pages: pages, png: pngBytes, gate: make(chan struct{})}
	var ts *httptest.Server
	ts = httptest.NewServer(m.handler(func() string { return ts.URL }))
	t.Cleanup(ts.Close)
	var gateOnce sync.Once
	openGate := func() { gateOnce.Do(func() { close(m.gate) }) }
	// LIFO: the gate opens before ts.Close, so a fetch blocked on it cannot
	// wedge the server shutdown when a test fails early.
	t.Cleanup(openGate)

	w := NewWiki()
	w.Wire(gql.New(ts.URL+"/query", "k"))
	tree, _ := core.FindByID(w, "wikiTree").(*inputs.Tree)
	editor, _ := core.FindByID(w, "wiki-viewer").(*editors.Editor)
	if tree == nil || editor == nil {
		t.Fatal("wiki page has no wikiTree or wiki-viewer")
	}
	return &anchorFixture{w: w, tree: tree, editor: editor, mock: m, openGate: openGate}
}

// seedNodes builds a fresh root with one node per slug mapped to that slug,
// the way loadTree would, and returns the nodes by slug.
func (f *anchorFixture) seedNodes(slugs ...string) map[string]*inputs.TreeNode {
	root := &inputs.TreeNode{Label: "root", Expanded: true}
	out := map[string]*inputs.TreeNode{}
	for _, s := range slugs {
		n := &inputs.TreeNode{Label: s}
		root.Children = append(root.Children, n)
		f.w.nodeSlug[n] = s
		out[s] = n
	}
	f.tree.SetRoot(root)
	return out
}

// follow activates an inline link exactly the way the viewer's editor would.
func (f *anchorFixture) follow(href string) {
	f.w.followLink(f.tree, f.editor, core.ClassifyLink(href))
}

// layout gives the viewer the bounds of a short pane — the viewport an
// anchor scroll has to move within.
func (f *anchorFixture) layout() {
	f.editor.Layout(render.Rect{X: 0, Y: 0, W: 320, H: 80})
}

// waitBody pumps frames until the viewer shows the loaded page body.
func (f *anchorFixture) waitBody(t *testing.T, marker string) {
	t.Helper()
	waitWiki(t, f.w, "page body "+marker, func() bool {
		return strings.Contains(f.editor.Source(), marker)
	})
}

// TestWikiCrossPageAnchorScrolls proves the core promise: a link to another
// page's section ("other-page#target-heading") opens that page — the sidebar
// selection follows — and lands the viewer on the heading the fragment names.
func TestWikiCrossPageAnchorScrolls(t *testing.T) {
	f := newAnchorFixture(t, map[string]string{"other-page": anchorDoc}, nil)
	nodes := f.seedNodes("other-page")

	f.follow("other-page#target-heading")
	f.waitBody(t, "Target Heading")

	if f.tree.SelectedNode() != nodes["other-page"] {
		t.Errorf("sidebar selection did not follow the link to the target page")
	}
	f.layout()
	if off := f.editor.ScrollOffset(); off <= 0 {
		t.Fatalf("offset after landing on the heading = %d, want > 0", off)
	}
}

// TestWikiCrossPageAnchorViaTreeNode proves the same promise when the target
// page is already open: its node is selected, so the link scrolls straight
// to the heading instead of refetching the page.
func TestWikiCrossPageAnchorViaTreeNode(t *testing.T) {
	f := newAnchorFixture(t, map[string]string{"other-page": anchorDoc}, nil)
	nodes := f.seedNodes("other-page")

	// Open the page the way the sidebar does: select its node. It opens at
	// the top — no fragment was involved.
	f.tree.Select(nodes["other-page"])
	f.waitBody(t, "Target Heading")
	f.layout()
	if off := f.editor.ScrollOffset(); off != 0 {
		t.Fatalf("page opened by selection sits at offset %d, want 0", off)
	}

	before := f.mock.calls()
	f.follow("other-page#target-heading")
	f.layout()
	if off := f.editor.ScrollOffset(); off <= 0 {
		t.Fatalf("offset after a section link on the open page = %d, want > 0", off)
	}
	if got := f.mock.calls(); got != before {
		t.Fatalf("section link on the already-open page refetched it: wiki.page calls %d → %d", before, got)
	}
}

// TestWikiCrossPageAnchorSurvivesImageReload proves the anchor survives the
// page's image prefetch: the tall image replaces its placeholder after the
// first layout, moving the heading down — the re-asked anchor scroll must
// carry the viewer down with it.
func TestWikiCrossPageAnchorSurvivesImageReload(t *testing.T) {
	// A 20×600 PNG: the placeholder is a 26px square, the loaded image its
	// natural 600px height, so the heading sits 574px lower once it lands.
	img := image.NewRGBA(image.Rect(0, 0, 20, 600))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	body := "# Intro\n\n![tall](img.png)\n\nfiller one\n\nfiller two\n\nfiller three\n\nfiller four\n\n# Target Heading\n\nafter the heading\n"
	f := newAnchorFixture(t, map[string]string{"other-page": body}, buf.Bytes())
	f.seedNodes("other-page")

	f.follow("other-page#target-heading")
	f.waitBody(t, "Target Heading")
	f.layout()
	off1 := f.editor.ScrollOffset()
	if off1 <= 0 {
		t.Fatalf("offset on the heading with the image placeholder = %d, want > 0", off1)
	}

	// Let the gated asset fetch proceed, then wait for the prefetch reload
	// to land: the cache is filled on the UI goroutine just before it.
	f.openGate()
	waitWiki(t, f.w, "image prefetch", func() bool {
		f.w.imgMu.Lock()
		defer f.w.imgMu.Unlock()
		return f.w.imgCache["img.png"] != nil
	})
	f.layout()
	off2 := f.editor.ScrollOffset()
	if off2 <= off1+100 {
		t.Fatalf("offset after the image loaded = %d, want > %d — the heading moved down with the image", off2, off1+100)
	}
}

// TestWikiSidebarSelectOpensAtTop proves a page picked in the sidebar opens
// at the top even when the previously open page was left scrolled down:
// Reload keeps the old offset, so the fresh page must reset it.
func TestWikiSidebarSelectOpensAtTop(t *testing.T) {
	f := newAnchorFixture(t, map[string]string{
		"other-page": anchorDoc,
		"tall-page":  tallDoc(),
	}, nil)
	nodes := f.seedNodes("other-page", "tall-page")

	// Land on the anchor heading first — the scroll the link asked for.
	f.follow("other-page#target-heading")
	f.waitBody(t, "Target Heading")
	f.layout()
	if off := f.editor.ScrollOffset(); off <= 0 {
		t.Fatalf("anchor link left offset %d, want > 0", off)
	}

	// Now pick a different page in the sidebar: it must open at the top.
	f.tree.Select(nodes["tall-page"])
	f.waitBody(t, "filler line 80")
	f.layout()
	if off := f.editor.ScrollOffset(); off != 0 {
		t.Fatalf("page selected in the sidebar opened at offset %d, want 0", off)
	}
}

// TestWikiUnknownFragmentOpensAtTop proves a fragment that names no heading
// is a no-op: the page still opens, at the top, without an error.
func TestWikiUnknownFragmentOpensAtTop(t *testing.T) {
	f := newAnchorFixture(t, map[string]string{"other-page": anchorDoc}, nil)
	f.seedNodes("other-page")

	f.follow("other-page#no-such-heading")
	f.waitBody(t, "Target Heading")
	f.layout()
	if off := f.editor.ScrollOffset(); off != 0 {
		t.Fatalf("unknown fragment opened the page at offset %d, want 0", off)
	}
	if src := f.editor.Source(); strings.Contains(src, "Couldn't load page") {
		t.Errorf("page failed to load: %s", src)
	}
}
