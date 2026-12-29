// Package imageloader resolves a glimmer inputs.Image Source string to raw
// image bytes, routing by scheme so a single Image widget accepts local, http,
// and omni-server paths. It is the host-side half of glimmer's
// inputs.SetDefaultImageLoader seam: glimmer never speaks the network or the
// filesystem, so the local/http/omni distinction lives here.
//
// Routing:
//   - http:// or https://  → direct HTTP GET
//   - omni://path          → the injected omni files.FS (the Files store)
//   - anything else        → the local filesystem, confined to the open
//     project root (os.OpenRoot); paths outside the root are refused
//
// A Resolver satisfies glimmer's ImageLoader (its Load method) and ImagePoller
// (its Poll method): register it with inputs.SetDefaultImageLoader(r.Load, r).
package imageloader

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/files"
)

// maxImageBytes caps a single fetched image so a bad URL can't exhaust memory.
const maxImageBytes = 64 << 20 // 64 MiB

// Resolver loads image bytes for a Source string. The zero value is not usable;
// call New.
//
// **invariant:** done passed to Load is invoked exactly once on the UI
// goroutine — inline for local reads, or later via Poll for the async http/omni
// paths.
// **invariant:** omni == nil means omni:// paths fail with a clear error rather
// than panicking (e.g. a build with no server backend).
// **invariant:** projectRoot == nil or returns "" means local paths are refused;
// a relative path is resolved against the returned root, an absolute path is
// allowed only when it lies inside the root, and os.OpenRoot rejects traversal
// and symlinks that escape the root.
type Resolver struct {
	httpc       *http.Client
	omni        files.FS      // optional; nil ⇒ omni:// unsupported
	projectRoot func() string // optional; nil or "" ⇒ local paths refused

	mu         sync.Mutex
	pending    []func() // http deliveries awaiting the UI goroutine
	omniWarmed bool     // UploadsFS resolves paths only after one list; warm once
}

// New returns a Resolver. omni is the files.FS backing omni:// paths (the omni
// Files store); pass nil if omni image paths aren't supported in this build.
// projectRoot, when non-nil, returns the current project root; pass nil (or a
// function returning "") to refuse all local paths. The variadic form keeps
// New(omni) working.
func New(omni files.FS, projectRoot ...func() string) *Resolver {
	var pr func() string
	if len(projectRoot) > 0 {
		pr = projectRoot[0]
	}
	return &Resolver{
		httpc:       &http.Client{Timeout: 30 * time.Second},
		omni:        omni,
		projectRoot: pr,
	}
}

// Load fetches the bytes for src and invokes done once. It is glimmer's
// inputs.ImageLoader.
func (r *Resolver) Load(src string, done func([]byte, error)) {
	switch {
	case hasSchemePrefix(src, "http://"), hasSchemePrefix(src, "https://"):
		r.loadHTTP(src, done)
	case hasSchemePrefix(src, "omni://"):
		r.loadOmni(omniFSPath(src), done)
	default:
		// Local disk: synchronous, so done runs inline on the caller's (UI)
		// goroutine. Confined to the open project root: a nil/empty root or a
		// path that does not stay inside it is refused. filepath.FromSlash lets
		// the inspector keep forward-slash paths on Windows.
		data, err := r.loadLocalFile(src)
		done(data, err)
	}
}

// Poll drains async http deliveries and forwards to the omni backend's poller.
// The Image widget calls it each frame while a load is in flight. It is
// glimmer's inputs.ImagePoller.
func (r *Resolver) Poll() {
	r.mu.Lock()
	q := r.pending
	r.pending = nil
	r.mu.Unlock()
	for _, fn := range q {
		fn()
	}
	if p, ok := r.omni.(data.Poller); ok {
		p.Poll()
	}
}

func (r *Resolver) loadHTTP(url string, done func([]byte, error)) {
	go func() {
		data, err := r.httpGet(url)
		r.enqueue(func() { done(data, err) })
	}()
}

func (r *Resolver) httpGet(url string) ([]byte, error) {
	resp, err := r.httpc.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("image GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxImageBytes))
}

// loadOmni reads fsPath through the omni files.FS. UploadsFS resolves a path to a
// stored row only after it has listed once, so the first read warms the cache
// with a ReadDir (one list covers every path) before reading.
func (r *Resolver) loadOmni(fsPath string, done func([]byte, error)) {
	if r.omni == nil {
		done(nil, fmt.Errorf("imageloader: omni:// not supported (no server backend)"))
		return
	}
	r.mu.Lock()
	warmed := r.omniWarmed
	r.mu.Unlock()
	if warmed {
		r.omni.ReadFile(fsPath, "", done)
		return
	}
	r.omni.ReadDir("/", "", func(_ []files.FileEntry, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		r.mu.Lock()
		r.omniWarmed = true
		r.mu.Unlock()
		r.omni.ReadFile(fsPath, "", done)
	})
}

// loadLocalFile reads src from disk, confined to the open project root. It
// returns an error naming src and stating it is outside the project when the
// root is nil/empty or the path escapes it (including via ".." or a symlink).
func (r *Resolver) loadLocalFile(src string) ([]byte, error) {
	root := ""
	if r.projectRoot != nil {
		root = r.projectRoot()
	}
	if root == "" {
		return nil, fmt.Errorf("imageloader: %s: outside the project", src)
	}
	p := filepath.FromSlash(src)
	rel := p
	if filepath.IsAbs(p) {
		rp, err := filepath.Rel(root, p)
		if err != nil {
			return nil, fmt.Errorf("imageloader: %s: outside the project", src)
		}
		rel = rp
	}
	if !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("imageloader: %s: outside the project", src)
	}
	or, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("imageloader: %s: outside the project", src)
	}
	defer or.Close()
	f, err := or.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageBytes {
		return nil, fmt.Errorf("imageloader: %s: image exceeds %d bytes", src, maxImageBytes)
	}
	return data, nil
}
func (r *Resolver) enqueue(fn func()) {
	r.mu.Lock()
	r.pending = append(r.pending, fn)
	r.mu.Unlock()
}

// hasSchemePrefix reports whether s begins with prefix, case-insensitively (URL
// schemes are case-insensitive).
func hasSchemePrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// omniFSPath strips the omni:// scheme and returns a rooted FS path, so
// "omni://docs/logo.png" → "/docs/logo.png".
func omniFSPath(src string) string {
	rest := src[len("omni://"):]
	rest = strings.TrimLeft(rest, "/")
	return "/" + rest
}
