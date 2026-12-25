package docpage

import (
	"context"
	"image"
	"regexp"
	"strings"
	"sync"

	"example.com/garnish/app/markdownloader"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/editors"
)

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
	mu    sync.Mutex
	cache map[string]image.Image
}

func newStoreImageLoader() *storeImageLoader {
	return &storeImageLoader{cache: map[string]image.Image{}}
}

func (l *storeImageLoader) Load(ref string) image.Image {
	if strings.Contains(ref, "://") {
		return nil // remote images aren't part of the Files-store asset set
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cache[ref]
}

// ImageLoader returns the OnLoadImage hook for a document at docPath, and
// prefetch, which an opener calls once the document is loaded into its editor.
// The hook is store-backed when the backend is an ImageFetcher, and prefetch
// then fetches the document's images and reloads the editor so they appear;
// else it reads the local disk and prefetch does nothing.
func (p *Page) ImageLoader(docPath string) (load func(string) image.Image, prefetch func(ed *editors.Editor, src string)) {
	if _, ok := p.fs.(ImageFetcher); ok {
		sl := newStoreImageLoader()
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
	fetcher.FetchDocRelativeAsync(context.Background(), docPath, refs, func(blobs map[string][]byte) {
		gotAny := false
		loader.mu.Lock()
		for ref, b := range blobs {
			if img, err := canvas.DecodeImage(b); err == nil {
				loader.cache[ref] = img
				gotAny = true
			}
		}
		loader.mu.Unlock()
		if gotAny {
			// Reload repoints the doc and must run on the UI thread
			// (this callback is background). The dirty check rides along
			// so it reads settled state. Same src re-parses to identical
			// deterministic IDs, so a collab session's merge state resets
			// onto the same snapshot harmlessly.
			ed.PostRemote(func() {
				if !ed.IsDirty() {
					p.reloadKeepingReview(docPath, ed, src)
				}
			})
		}
	})
}
