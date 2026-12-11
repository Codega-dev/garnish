// Package markdownloader provides a filesystem-backed image loader for
// glimmer's MarkdownFlavor / GlimmerDocFlavor editors. Garnish's editor
// pages wire Loader.Load into the flavor's OnLoadImage hook so ![]()
// embeds in a document resolve against that document's directory.
//
// **invariant:** none — see individual exported symbols.
package markdownloader

import (
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sync"
)

// Loader resolves ![]() image URLs against a document's directory and
// caches decoded images. URLs are treated as filesystem paths; relative
// paths resolve against docDir (the directory of the document holding
// the embed).
//
// **invariant:** entries written into cache are never mutated; nil is
// cached for paths that failed to load so we don't retry on every Paint.
type Loader struct {
	docDir string

	mu    sync.Mutex
	cache map[string]image.Image
}

// New returns a Loader rooted at filepath.Dir(docPath). A blank docPath
// is allowed — only absolute URLs will resolve in that case.
func New(docPath string) *Loader {
	return &Loader{
		docDir: filepath.Dir(docPath),
		cache:  map[string]image.Image{},
	}
}

// Load returns the decoded image for url, or nil if the path can't be
// read or decoded. Subsequent calls for the same path hit the cache.
func (l *Loader) Load(url string) image.Image {
	if url == "" {
		return nil
	}
	abs := url
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(l.docDir, abs)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if img, ok := l.cache[abs]; ok {
		return img
	}
	img := decodeImage(abs)
	l.cache[abs] = img
	return img
}

func decodeImage(path string) image.Image {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	// The editor's OnLoadImage hook takes an image.Image and draws it through
	// the canvas seam, so the decoded image needs no GPU wrap — returning it
	// plain keeps this loader cgo-free.
	return src
}
