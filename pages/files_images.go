package pages

import (
	"bytes"
	"context"
	"image"
	_ "image/gif"  // register decoders for Files-store markdown images
	_ "image/jpeg" // (variant shots are PNG, but docs may embed others)
	_ "image/png"
	"strings"
	"sync"

	"example.com/garnish/app/markdownloader"
	"example.com/garnish/app/omnifs"
	"github.com/ricochet2200/glimmer/editors"
)

// storeImageLoader backs a markdown / glimmerdoc editor's OnLoadImage when the
// document lives in the remote omni Files store (markdownloader handles the
// local-disk case). Load is a UI-thread cache read keyed by the raw ![]() ref;
// prefetchDocImages fills the cache off-thread from the store, then reloads the
// editor so the images appear. The document's own store path is the server's
// UUID ltree, so refs resolve by NAME relative to the doc's folder — that walk
// lives in omnifs.FilesFS.FetchDocRelative.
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

// markdownImageLoader returns the OnLoadImage hook for a document at docPath: a
// store-backed loader when files live in the remote Files store, else the
// local-disk markdownloader (tests / local dev roots). The returned
// *storeImageLoader is non-nil only in the store case, signalling the caller to
// prefetch the document's images.
func (f *Files) markdownImageLoader(docPath string) (func(string) image.Image, *storeImageLoader) {
	if _, ok := f.fs.(*omnifs.FilesFS); ok {
		sl := newStoreImageLoader()
		return sl.Load, sl
	}
	return markdownloader.New(docPath).Load, nil
}

// prefetchDocImages fetches a document's local image refs from the Files store
// off the UI thread, decodes and caches them, then reloads the editor so its
// (once-resolved) image embeds pick them up. The reload is skipped when the user
// has started editing (IsDirty), so it never discards unsaved changes; a
// freshly-opened file is not dirty, so its images appear on first load.
func (f *Files) prefetchDocImages(ed *editors.Editor, docPath, src string, loader *storeImageLoader) {
	ffs, ok := f.fs.(*omnifs.FilesFS)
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
	ffs.FetchDocRelativeAsync(context.Background(), docPath, refs, func(blobs map[string][]byte) {
		gotAny := false
		loader.mu.Lock()
		for ref, b := range blobs {
			if img, _, err := image.Decode(bytes.NewReader(b)); err == nil {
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
					ed.Reload(src)
				}
			})
		}
	})
}
