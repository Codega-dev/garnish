// Package localfonts reads the user's installed fonts through the
// browser's Local Font Access API (window.queryLocalFonts), when the
// browser offers it. Font bytes and family names never leave the
// client: they are not sent to a server, logged or written to storage.
//
// The browser calls sit behind the Backend interface so the loading
// rules are tested natively with a fake. Nothing blocks the UI
// goroutine: every method runs on the calling goroutine and callers
// invoke it from a background goroutine.
package localfonts

import (
	"context"
	"encoding/binary"
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/ricochet2200/glimmer/canvas"
)

// Permission is the state of the local-fonts permission.
type Permission int

const (
	// PermissionUnknown is the state before any read.
	PermissionUnknown Permission = iota
	// PermissionPrompt means the browser has not yet been asked.
	PermissionPrompt
	// PermissionGranted means queryLocalFonts may be called freely.
	PermissionGranted
	// PermissionDenied means the user refused or the site is blocked.
	PermissionDenied
)

// String renders the permission for diagnostics.
func (p Permission) String() string {
	switch p {
	case PermissionPrompt:
		return "prompt"
	case PermissionGranted:
		return "granted"
	case PermissionDenied:
		return "denied"
	default:
		return "unknown"
	}
}

// ErrUnavailable is returned when the browser has no Local Font
// Access API.
var ErrUnavailable = errors.New("localfonts: feature unavailable")

// ErrNotGranted is returned when the permission is not granted.
var ErrNotGranted = errors.New("localfonts: permission not granted")

// Font is one installed font face as queryLocalFonts reports it.
type Font struct {
	Family         string
	FullName       string
	PostscriptName string
	Style          string
}

// Weight estimates the face's weight from its style and full name.
// Returns 400 when no weight word is recognised.
func (f Font) Weight() int {
	hay := strings.ToLower(f.Style + " " + f.FullName + " " + f.PostscriptName)
	words := []struct {
		needle string
		w      int
	}{
		{"thin", 100}, {"hairline", 100}, {"extralight", 200}, {"extra light", 200},
		{"light", 300}, {"book", 350}, {"regular", 400}, {"normal", 400},
		{"medium", 500}, {"semibold", 600}, {"semi bold", 600}, {"demibold", 600},
		{"bold", 700}, {"extrabold", 800}, {"extra bold", 800}, {"black", 900},
		{"heavy", 900},
	}
	for _, w := range words {
		if strings.Contains(hay, w.needle) {
			return w.w
		}
	}
	return 400
}

// Italic reports whether the face is slanted.
func (f Font) Italic() bool {
	hay := strings.ToLower(f.Style + " " + f.FullName)
	return strings.Contains(hay, "italic") || strings.Contains(hay, "oblique")
}

// Backend is the browser surface behind Client.
type Backend interface {
	Supported() bool
	Permission(ctx context.Context) (Permission, error)
	// Request shows the permission prompt and returns the resulting state.
	Request(ctx context.Context) (Permission, error)
	// Fonts returns every installed face.
	Fonts(ctx context.Context) ([]Font, error)
	// File returns the bytes of one face's file.
	File(ctx context.Context, f Font) ([]byte, error)
}

// Client reads installed fonts through a Backend.
type Client struct {
	backend Backend

	mu       sync.Mutex
	families []string
	loaded   bool
}

func NewClient(b Backend) *Client { return &Client{backend: b} }

// Supported reports whether the feature exists.
func (c *Client) Supported() bool { return c.backend != nil && c.backend.Supported() }

// Permission reads the permission state without showing a prompt.
func (c *Client) Permission(ctx context.Context) (Permission, error) {
	if !c.Supported() {
		return PermissionDenied, ErrUnavailable
	}
	return c.backend.Permission(ctx)
}

// Request shows the prompt and returns the resulting state.
func (c *Client) Request(ctx context.Context) (Permission, error) {
	if !c.Supported() {
		return PermissionDenied, ErrUnavailable
	}
	return c.backend.Request(ctx)
}

// Start reads only the permission state. When granted it reads the
// installed families in the background; it never shows a prompt.
func (c *Client) Start(ctx context.Context) {
	p, err := c.Permission(ctx)
	if err != nil || p != PermissionGranted {
		return
	}
	go c.loadFamilies(ctx)
}

// loadFamilies refreshes the cached family list.
func (c *Client) loadFamilies(ctx context.Context) {
	fams, err := c.Families(ctx)
	if err != nil {
		return
	}
	c.mu.Lock()
	c.families, c.loaded = fams, true
	c.mu.Unlock()
}

// CachedFamilies returns the families loaded by Start, if any.
func (c *Client) CachedFamilies() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.families...)
}

// Families returns the installed family names, deduplicated
// case-insensitively and sorted alphabetically.
func (c *Client) Families(ctx context.Context) ([]string, error) {
	if !c.Supported() {
		return nil, ErrUnavailable
	}
	p, err := c.Permission(ctx)
	if err != nil {
		return nil, err
	}
	if p != PermissionGranted {
		return nil, ErrNotGranted
	}
	fonts, err := c.backend.Fonts(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, f := range fonts {
		if f.Family == "" {
			continue
		}
		k := strings.ToLower(f.Family)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f.Family)
	}
	sort.Strings(out)
	return out, nil
}

// faces returns all installed faces for family (case-insensitive).
func (c *Client) faces(ctx context.Context, family string) ([]Font, error) {
	if !c.Supported() {
		return nil, ErrUnavailable
	}
	p, err := c.Permission(ctx)
	if err != nil {
		return nil, err
	}
	if p != PermissionGranted {
		return nil, ErrNotGranted
	}
	fonts, err := c.backend.Fonts(ctx)
	if err != nil {
		return nil, err
	}
	var out []Font
	for _, f := range fonts {
		if strings.EqualFold(f.Family, family) {
			out = append(out, f)
		}
	}
	return out, nil
}

// validBytes reports whether data parses as a font.
func validBytes(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	_, err := canvas.ParseFaceSource(data)
	return err == nil
}

// Upright returns the bytes of the family's upright file closest to
// regular weight, or an error when none is readable.
func (c *Client) Upright(ctx context.Context, family string) ([]byte, error) {
	faces, err := c.faces(ctx, family)
	if err != nil {
		return nil, err
	}
	var best *Font
	bestDist := 1 << 30
	for i := range faces {
		if faces[i].Italic() {
			continue
		}
		d := faces[i].Weight() - 400
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist, best = d, &faces[i]
		}
	}
	if best == nil {
		return nil, ErrNotGranted
	}
	data, err := c.backend.File(ctx, *best)
	if err != nil || !validBytes(data) {
		return nil, errors.New("localfonts: unreadable local file")
	}
	return data, nil
}

// Italic returns the bytes of the family's italic file, or an error
// when it has none.
func (c *Client) Italic(ctx context.Context, family string) ([]byte, error) {
	faces, err := c.faces(ctx, family)
	if err != nil {
		return nil, err
	}
	for i := range faces {
		if !faces[i].Italic() {
			continue
		}
		data, err := c.backend.File(ctx, faces[i])
		if err == nil && validBytes(data) {
			return data, nil
		}
	}
	return nil, errors.New("localfonts: no readable italic file")
}

// HasWghtAxis reports whether data carries an fvar wght axis.
func HasWghtAxis(data []byte) bool {
	if len(data) < 12 || string(data[0:4]) == "ttcf" {
		return false
	}
	num := int(binary.BigEndian.Uint16(data[4:6]))
	if num <= 0 || num > 64 {
		return false
	}
	for i := 0; i < num; i++ {
		off := 12 + i*16
		if off+16 > len(data) || string(data[off:off+4]) != "fvar" {
			continue
		}
		foff := int(binary.BigEndian.Uint32(data[off+8 : off+12]))
		if foff+16 > len(data) {
			return false
		}
		axisCount := int(binary.BigEndian.Uint16(data[foff+8 : foff+10]))
		axisSize := int(binary.BigEndian.Uint16(data[foff+10 : foff+12]))
		axesOff := foff + int(binary.BigEndian.Uint16(data[foff+4:foff+6]))
		if axisCount <= 0 || axisCount > 64 || axisSize < 20 {
			return false
		}
		for a := 0; a < axisCount; a++ {
			r := axesOff + a*axisSize
			if r+20 > len(data) {
				return false
			}
			if string(data[r:r+4]) == "wght" {
				return true
			}
		}
		return false
	}
	return false
}

// Load resolves family using local files when possible and download
// otherwise. hasAsset reports whether family has an on-demand asset.
// For an asset family a local file is suitable only when it is a
// variable font with a wght axis; for a family without one, the
// upright file closest to regular is used. An unreadable or
// unparseable local file falls back to download when there is one.
func (c *Client) Load(ctx context.Context, family string, hasAsset bool, download func(string) ([]byte, error)) ([]byte, error) {
	if c.Supported() {
		if p, err := c.Permission(ctx); err == nil && p == PermissionGranted {
			if data, ok := c.localUpright(ctx, family, hasAsset); ok {
				return data, nil
			}
		}
	}
	if download != nil {
		return download(family)
	}
	return nil, ErrNotGranted
}

// localUpright tries a suitable local upright file.
func (c *Client) localUpright(ctx context.Context, family string, hasAsset bool) ([]byte, bool) {
	faces, err := c.faces(ctx, family)
	if err != nil {
		return nil, false
	}
	if hasAsset {
		// Prefer any upright variable file; static copies are not used.
		for _, f := range faces {
			if f.Italic() {
				continue
			}
			data, err := c.backend.File(ctx, f)
			if err == nil && validBytes(data) && HasWghtAxis(data) {
				return data, true
			}
		}
		return nil, false
	}
	data, err := c.Upright(ctx, family)
	if err != nil {
		return nil, false
	}
	return data, true
}

// LoadItalic returns the family's local italic file for a family
// without an on-demand asset. Asset families resolve italic through
// their variable file, so this returns an error for them.
func (c *Client) LoadItalic(ctx context.Context, family string, hasAsset bool) ([]byte, error) {
	if hasAsset || !c.Supported() {
		return nil, ErrNotGranted
	}
	if p, err := c.Permission(ctx); err != nil || p != PermissionGranted {
		return nil, ErrNotGranted
	}
	return c.Italic(ctx, family)
}

// Default is the client for the current build.
var Default = newDefaultClient()

// Supported reports whether the feature exists in this build.
func Supported() bool { return Default.Supported() }

// Start reads only the permission state of the default client.
func Start(ctx context.Context) { Default.Start(ctx) }
