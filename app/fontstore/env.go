package fontstore

import (
	"context"
	"log"
	"os"
	"path/filepath"
)

// Env bundles the three pieces a FontPicker needs: the catalog, a disk
// cache, and the face registry. Construct one via NewEnv at startup and
// pass it wherever a FontPicker is built.
//
// **invariant:** Catalog, Cache, and Registry are non-nil after NewEnv
// returns without error.
type Env struct {
	Catalog  *Catalog
	Cache    Cache
	Registry *FaceRegistry
}

// NewEnv initialises the font environment: fetches the Google Fonts
// variable-font catalog with apiKey, opens (or creates) a DiskCache at
// cacheDir, and starts preloading the curated 30 faces in the background.
// Returns an error if the catalog fetch fails (bad key, no network).
// Callers should guard against an empty apiKey before calling.
func NewEnv(ctx context.Context, apiKey, cacheDir string) (*Env, error) {
	cat, err := Load(ctx, apiKey)
	if err != nil {
		return nil, err
	}
	cache, err := NewDiskCache(cacheDir)
	if err != nil {
		return nil, err
	}
	reg := NewFaceRegistry()
	go reg.Preload(context.Background(), cat, cache)
	return &Env{Catalog: cat, Cache: cache, Registry: reg}, nil
}

// DefaultCacheDir returns the OS-appropriate directory for cached font
// files: <user-cache-dir>/garnish/fonts. Falls back to a temp subdir if
// os.UserCacheDir fails.
func DefaultCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "garnish", "fonts")
}

// NewBundledEnv returns an Env seeded from pre-embedded font bytes (e.g. from
// go:embed). Catalog and Cache are nil — search and on-demand download are
// unavailable, but all families present in files are immediately usable.
// Call this at startup before the first editor opens so font pickers render
// in their own typefaces without waiting for a network call.
func NewBundledEnv(files map[string][]byte) *Env {
	reg := NewFaceRegistry()
	reg.RegisterBundled(files)
	return &Env{Registry: reg}
}

// InitAsync starts a background goroutine that calls NewEnv and invokes
// done(env) when the catalog is ready, or logs and calls done(nil) on
// failure. Use this from main when you don't want to block startup on the
// network call.
func InitAsync(apiKey, cacheDir string, done func(*Env)) {
	go func() {
		env, err := NewEnv(context.Background(), apiKey, cacheDir)
		if err != nil {
			log.Printf("fontstore: init failed (font picker unavailable): %v", err)
			done(nil)
			return
		}
		done(env)
	}()
}
