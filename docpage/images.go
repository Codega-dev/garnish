package docpage

import (
	"context"
	"image"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"example.com/garnish/app/markdownloader"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/editors"
)

// elsewhereRe matches an address that is no file beside the document: one with a
// scheme, another host, or a heading.
var elsewhereRe = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*:|//|#)`)

// imageRefRe captures the URL of a markdown image, ![alt](url).
var imageRefRe = regexp.MustCompile(`!\[[^\]]*\]\(([^)\s]+)`)

// ImageFetcher is what a remote files.FS implements so a document's relative
// image references load from it. Without it the page reads images from the
// local disk beside the document.
//
// **invariant:** done runs once, with the bytes of the refs that resolved,
// keyed by the ref as given.
type ImageFetcher interface {
	FetchDocRelativeAsync(ctx context.Context, docPath string, refs []string, done func(map[string][]byte))
}

// storeImageLoader backs an editor's OnLoadImage when the document lives in a
// backend that fetches images itself (ImageFetcher; markdownloader handles the
// local-disk case). Load is a UI-thread cache read keyed by the raw ![]() ref;
// prefetchDocImages fills the cache off-thread from the store, then reloads the
// editor so the images appear. How a ref resolves against the document is the
// backend's business.
type storeImageLoader struct {
	mu     sync.Mutex
	cache  map[string]image.Image
	absent map[string]bool // asked for, and not there
	// late are the images the document has shown since it was fetched, which
	// nobody has asked for: a co-editor put them in, or an undo brought them back.
	late map[string]bool
	// waiting is set while the document's images are being fetched, and anchor
	// is the heading asked for meanwhile. Both belong to the UI goroutine.
	waiting bool
	anchor  string
}

func newStoreImageLoader() *storeImageLoader {
	return &storeImageLoader{cache: map[string]image.Image{}, absent: map[string]bool{}, late: map[string]bool{}}
}

func (l *storeImageLoader) Load(ref string) image.Image {
	if strings.Contains(ref, "://") {
		return nil // remote images aren't part of the Files-store asset set
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cache[ref] == nil && !l.absent[ref] && ref != "" && !elsewhereRe.MatchString(ref) {
		l.late[ref] = true
	}
	return l.cache[ref]
}

// takeLate answers the late images, once.
func (l *storeImageLoader) takeLate() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.late) == 0 {
		return nil
	}
	refs := slices.Sorted(maps.Keys(l.late))
	clear(l.late)
	return refs
}

// keep caches what was fetched of refs, and remembers the others as not there.
// It reports whether anything can be shown.
func (l *storeImageLoader) keep(refs []string, blobs map[string][]byte) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	got := false
	for ref, b := range blobs {
		if img, err := canvas.DecodeImage(b); err == nil {
			l.cache[ref], got = img, true
		}
	}
	for _, ref := range refs {
		l.absent[ref] = l.cache[ref] == nil
		delete(l.late, ref)
	}
	return got
}

// fetchLateImages asks the backend for images that came into the open documents
// after they were opened, and draws them when they are in.
func (p *Page) fetchLateImages() {
	fetcher, ok := p.fs.(ImageFetcher)
	if !ok {
		return
	}
	for docPath, l := range p.images {
		ed := p.editorByPath[docPath]
		if ed == nil || l.waiting {
			continue
		}
		refs := l.takeLate()
		if len(refs) == 0 {
			continue
		}
		l.waiting = true
		fetcher.FetchDocRelativeAsync(context.Background(), docPath, refs, func(blobs map[string][]byte) {
			got := l.keep(refs, blobs)
			ed.PostRemote(func() {
				l.waiting = false
				if got && p.editorByPath[docPath] == ed {
					p.redrawImages(ed, blobs)
				}
			})
		})
	}
}

func (l *storeImageLoader) put(ref string, img image.Image) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cache[ref] = img
	delete(l.absent, ref)
	delete(l.late, ref)
}

// CacheImage gives the tab open on docPath the bytes of an image the host has
// just stored, so ref shows as soon as it is inserted. It does nothing for a
// tab whose images come from the local disk.
func (p *Page) CacheImage(docPath, ref string, data []byte) error {
	l := p.images[docPath]
	if l == nil {
		return nil
	}
	img, err := canvas.DecodeImage(data)
	if err != nil {
		return err
	}
	l.put(ref, img)
	return nil
}

// LoadedImages answers the images of the document open at docPath that are here, by the
// address the document has for each; it loads none.
func (p *Page) LoadedImages(docPath string) func(ref string) image.Image {
	if l := p.images[docPath]; l != nil {
		return l.Load
	}
	return func(string) image.Image { return nil }
}

// ImageMissing reports whether the backend was asked for ref on the page open
// at docPath and had no such image.
func (p *Page) ImageMissing(docPath, ref string) bool {
	l := p.images[docPath]
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.absent[ref]
}

// ImageLoader returns the OnLoadImage hook for a document at docPath, and
// prefetch, which an opener calls once the document is loaded into its editor.
// The hook is store-backed when the backend is an ImageFetcher, and prefetch
// then fetches the document's images and reloads the editor so they appear;
// else it reads the local disk and prefetch does nothing.
func (p *Page) ImageLoader(docPath string) (load func(string) image.Image, prefetch func(ed *editors.Editor, src string)) {
	if _, ok := p.fs.(ImageFetcher); ok {
		sl := newStoreImageLoader()
		if p.images == nil {
			p.images = map[string]*storeImageLoader{}
		}
		p.images[docPath] = sl
		return sl.Load, func(ed *editors.Editor, src string) { p.prefetchDocImages(ed, docPath, src, sl) }
	}
	return markdownloader.New(docPath).Load, func(*editors.Editor, string) {}
}

// prefetchDocImages fetches a document's local image refs from the backend
// off the UI thread, decodes and caches them, then reloads the editor so its
// (once-resolved) image embeds pick them up. The reload is skipped when the user
// has started editing (IsDirty), so it never discards unsaved changes; a
// freshly-opened file is not dirty, so its images appear on first load.
func (p *Page) prefetchDocImages(ed *editors.Editor, docPath, src string, loader *storeImageLoader) {
	fetcher, ok := p.fs.(ImageFetcher)
	if !ok {
		return
	}
	var refs []string
	seen := map[string]bool{}
	for _, m := range imageRefRe.FindAllStringSubmatch(src, -1) {
		ref := m[1]
		if strings.Contains(ref, "://") || seen[ref] {
			continue
		}
		seen[ref] = true
		refs = append(refs, ref)
	}
	if len(refs) == 0 {
		return
	}
	loader.waiting = true
	fetcher.FetchDocRelativeAsync(context.Background(), docPath, refs, func(blobs map[string][]byte) {
		gotAny := loader.keep(refs, blobs)
		ed.PostRemote(func() { loader.waiting = false })
		if gotAny {
			// Reload repoints the doc and must run on the UI thread
			// (this callback is background). The dirty check rides along
			// so it reads settled state.
			ed.PostRemote(func() {
				if ed.IsDirty() || p.editorByPath[docPath] != ed {
					return
				}
				if p.reviews[docPath] != nil || p.collabSessions[docPath] != nil {
					// A reload would number the nodes afresh, and peers and
					// suggestions go by those.
					p.redrawImages(ed, blobs)
					if loader.anchor != "" {
						ed.ScrollToAnchor(loader.anchor)
					}
					return
				}
				y := ed.ScrollOffset()
				ed.Reload(src)
				if loader.anchor == "" || !ed.ScrollToAnchor(loader.anchor) {
					ed.SetScrollOffset(y)
				}
			})
		}
	})
}

// redrawImages has every image, and table, of the document that shows one of the
// refs in blobs load it again.
func (p *Page) redrawImages(ed *editors.Editor, blobs map[string][]byte) {
	if v := p.slidesPane(ed.Path); v != nil {
		v.refresh()
		return
	}
	fl, ok := ed.Flavor.(editors.MarkdownFlavor)
	if !ok {
		return
	}
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		eb, ok := l.(*editors.EmbedNode)
		if !ok {
			continue
		}
		shows := eb.Kind() == "table"
		if url, _ := eb.Attr("url").(string); blobs[url] != nil {
			shows = true
		}
		if !shows {
			continue
		}
		if r := fl.EmbedFactory(eb.Kind(), eb.Attrs()); r != nil {
			ed.RebuildEmbedRenderer(eb.NodeID(), r)
		}
	}
}
