package fontstore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	// apiBase is the Google Fonts catalog endpoint. Tests replace it to
	// point Load at an httptest.Server.
	apiBase = "https://www.googleapis.com/webfonts/v1/webfonts"

	// allowedFontHosts lists the HTTPS hosts font files may be fetched
	// from. Tests replace it to allow a local TLS server.
	allowedFontHosts = map[string]struct{}{
		"fonts.gstatic.com":    {},
		"fonts.googleapis.com": {},
	}

	// catalogClient fetches the catalog; fontClient fetches font files.
	catalogClient = &http.Client{Timeout: 30 * time.Second}
	fontClient    = &http.Client{Timeout: 60 * time.Second}
)

const (
	maxCatalogBody  = 16 << 20
	maxFontFileBody = 32 << 20
)

// keylessError wraps err so its message never carries the API key while
// still allowing errors.Is to see the underlying error.
type keylessError struct {
	msg string
	err error
}

func (e *keylessError) Error() string { return e.msg }
func (e *keylessError) Unwrap() error { return e.err }

func wrapKeyless(prefix string, err error, key string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if key != "" {
		msg = strings.ReplaceAll(msg, key, "[redacted]")
	}
	return &keylessError{msg: prefix + ": " + msg, err: err}
}

// readLimited reads at most limit bytes from r; a larger body is an error.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("response body exceeds %d byte limit", limit)
	}
	return b, nil
}

// validateFontURL rejects font URLs that are not https on an allowed host.
func validateFontURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid font URL: %v", err)
	}
	if u.Scheme != "https" {
		return fmt.Errorf("font URL scheme %q is not https", u.Scheme)
	}
	host := strings.ToLower(u.Hostname())
	if _, ok := allowedFontHosts[host]; !ok {
		return fmt.Errorf("font URL host %q is not allowed", host)
	}
	return nil
}

// Entry is one font family from the Google Fonts catalog.
//
// **invariant:** FileURL is a non-empty https URL pointing to the primary
// downloadable font file for the family. ItalicURL is the italic cut's URL
// when the catalog lists one, else "" (no slanted cut to fetch).
type Entry struct {
	Family   string
	Category string // "sans-serif", "serif", "monospace", "display", "handwriting"
	FileURL  string // primary variable-font file from the GF files map
	// ItalicURL is the italic-cut file from the GF files map ("" when the
	// family ships no italic cut).
	ItalicURL string
}

// Cache stores downloaded font bytes keyed by family name. Callers supply
// a Cache to Download; the package ships DiskCache for native targets.
// WASM targets can supply their own IndexedDB-backed implementation.
//
// **invariant:** Get and Put are safe to call from any goroutine.
type Cache interface {
	Get(family string) ([]byte, bool)
	Put(family string, data []byte) error
}

// Catalog is the in-memory variable-font catalog fetched from Google Fonts.
//
// **invariant:** entries and byName are immutable after Load returns.
type Catalog struct {
	entries []Entry
	byName  map[string]*Entry
}

// Len returns the number of families in the catalog.
func (c *Catalog) Len() int { return len(c.entries) }

// Entry returns the i-th family, or zero value if i is out of range.
func (c *Catalog) Entry(i int) Entry {
	if i < 0 || i >= len(c.entries) {
		return Entry{}
	}
	return c.entries[i]
}

// EntryByFamily returns the entry for the given family name (case-insensitive),
// and a bool indicating whether it was found.
func (c *Catalog) EntryByFamily(family string) (Entry, bool) {
	e, ok := c.byName[strings.ToLower(family)]
	if !ok {
		return Entry{}, false
	}
	return *e, true
}

// gfResponse is the JSON envelope returned by the Google Fonts API v1.
type gfResponse struct {
	Items []gfItem `json:"items"`
}

type gfItem struct {
	Family   string            `json:"family"`
	Category string            `json:"category"`
	Files    map[string]string `json:"files"`
}

// primaryURL picks the best downloadable URL from a GF files map.
// For variable fonts there is typically one entry; we prefer "regular"
// and fall back to the first key found.
func primaryURL(files map[string]string) string {
	if u, ok := files["regular"]; ok {
		return u
	}
	for _, u := range files {
		return u
	}
	return ""
}

// Load fetches the variable-font catalog from the Google Fonts API and
// returns an immutable Catalog. apiKey is a Google API key with the Web
// Fonts Developer API enabled; see https://developers.google.com/fonts/docs/developer_api.
func Load(ctx context.Context, apiKey string) (*Catalog, error) {
	endpoint := fmt.Sprintf("%s?capability=VF&sort=popularity", apiBase)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, wrapKeyless("fontstore: catalog request", err, apiKey)
	}
	req.Header.Set("X-Goog-Api-Key", apiKey)
	resp, err := catalogClient.Do(req)
	if err != nil {
		return nil, wrapKeyless("fontstore: catalog request", err, apiKey)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fontstore: GF API returned %s", resp.Status)
	}
	body, err := readLimited(resp.Body, maxCatalogBody)
	if err != nil {
		return nil, wrapKeyless("fontstore: GF API body", err, apiKey)
	}
	var gf gfResponse
	if err := json.Unmarshal(body, &gf); err != nil {
		return nil, fmt.Errorf("fontstore: parse GF response: %w", err)
	}
	entries := make([]Entry, 0, len(gf.Items))
	byName := make(map[string]*Entry, len(gf.Items))
	for _, item := range gf.Items {
		u := primaryURL(item.Files)
		if u == "" {
			continue
		}
		e := Entry{Family: item.Family, Category: item.Category, FileURL: u, ItalicURL: item.Files["italic"]}
		entries = append(entries, e)
		byName[strings.ToLower(item.Family)] = &entries[len(entries)-1]
	}
	return &Catalog{entries: entries, byName: byName}, nil
}

// Download fetches the font file for the given family, stores it in cache,
// and returns the bytes. If the family is already in cache, the network
// fetch is skipped. Returns an error if the family is not in the catalog.
func (c *Catalog) Download(ctx context.Context, family string, cache Cache) ([]byte, error) {
	return c.downloadURL(ctx, family, cache, false)
}

// DownloadItalic fetches the family's italic-cut file for slanted runs.
// Cache and registry keys derive from the family name (see italicCacheKey),
// so upright and italic cuts never collide. Returns an error when the
// family is unknown or the catalog lists no italic cut for it.
func (c *Catalog) DownloadItalic(ctx context.Context, family string, cache Cache) ([]byte, error) {
	return c.downloadURL(ctx, family, cache, true)
}

// italicCacheKey derives the cache/registry key for a family's italic cut.
// A space-separated suffix stays filename-safe for DiskCache
// ("roboto-flex" → "roboto-flex-italic") and cannot collide with a real
// family name (Google families never end in " Italic"... they are style
// variants of the base name, not separate families).
func italicCacheKey(family string) string { return family + " Italic" }

func (c *Catalog) downloadURL(ctx context.Context, family string, cache Cache, italic bool) ([]byte, error) {
	key := family
	if italic {
		key = italicCacheKey(family)
	}
	if b, ok := cache.Get(key); ok {
		return b, nil
	}
	e, ok := c.EntryByFamily(family)
	if !ok {
		return nil, fmt.Errorf("fontstore: family %q not found in catalog", family)
	}
	u := e.FileURL
	if italic {
		u = e.ItalicURL
		if u == "" {
			return nil, fmt.Errorf("fontstore: family %q has no italic cut in catalog", family)
		}
	}
	if err := validateFontURL(u); err != nil {
		return nil, fmt.Errorf("fontstore: family %q: %w", family, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := fontClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fontstore: downloading %q: %s", family, resp.Status)
	}
	b, err := readLimited(resp.Body, maxFontFileBody)
	if err != nil {
		return nil, fmt.Errorf("fontstore: downloading %q: %w", family, err)
	}
	if err := cache.Put(key, b); err != nil {
		return nil, err
	}
	return b, nil
}
