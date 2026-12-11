package pagedesign

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
	xdraw "golang.org/x/image/draw"
)

// ThumbW/H is the fixed thumbnail size every alternative renders at: the
// same small frame for all three, so the strip reads as a comparison.
const (
	ThumbW = 360
	ThumbH = 240
)

// ThumbCache remembers thumbnails per (ticket, round, alternative, theme):
// a round re-renders nothing while the person picks between its three.
type ThumbCache struct {
	mu   sync.Mutex
	imgs map[string]image.Image
}

// NewThumbCache builds an empty cache.
func NewThumbCache() *ThumbCache { return &ThumbCache{imgs: map[string]image.Image{}} }

// Key names one cached thumbnail.
func ThumbKey(ticket string, round int, alt, themeName string) string {
	return ticket + "/r" + strconv.Itoa(round) + "/" + alt + "/" + themeName
}

// Get returns the cached thumbnail for key, if present.
func (t *ThumbCache) Get(key string) (image.Image, bool) {
	if t == nil {
		return nil, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	img, ok := t.imgs[key]
	return img, ok
}

// Set stores img under key.
func (t *ThumbCache) Set(key string, img image.Image) {
	if t == nil || img == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.imgs == nil {
		t.imgs = map[string]image.Image{}
	}
	t.imgs[key] = img
}

// PageViewportW and PageMaxH are the page viewport a thumbnail renders
// at: the page laid out 1280 wide and as tall as its own content wants,
// capped. The thumbnail is that page scaled down, never a crop of it.
const (
	PageViewportW = 1280
	PageMaxH      = 1600
)

// RenderThumbnail parses one alternative's source with goread.ParseSource,
// materialises it, fills it with preview data and renders the whole page
// on the CPU rasteriser at the page viewport (PageViewportW wide, the
// page's natural height capped at PageMaxH) in the active theme — the
// page-render code path, run in-process. The page is then scaled to fit
// w×h preserving aspect, letterboxed on SurfaceDim. The returned
// layout rects are in page coordinates. It never shells out.
func RenderThumbnail(source string, w, h int, dark bool) (image.Image, []LayoutRect, error) {
	if w <= 0 {
		w = ThumbW
	}
	if h <= 0 {
		h = ThumbH
	}
	prev := theme.Active()
	if dark {
		theme.SetTheme(themes.Dark())
	} else {
		theme.SetTheme(themes.Light())
	}
	defer theme.SetTheme(prev)

	reg := catalog.New()
	doc, err := goread.ParseSource(thumbFilename(source), []byte(source), reg)
	if err != nil {
		return nil, nil, fmt.Errorf("pagedesign: thumbnail parse: %w", err)
	}
	var placed []thumbPlaced
	root := thumbMaterialize(reg, &doc.Root, &placed)
	if root == nil {
		return nil, nil, fmt.Errorf("pagedesign: thumbnail materialize: no widget for root type %q", doc.Root.Type)
	}
	core.PreviewTree(root)
	PinNaturalHeights(root, PageViewportW)
	pw := PageViewportW
	ph := root.Measure(render.Constraints{MaxW: pw}).H
	if ph > PageMaxH {
		ph = PageMaxH
	}
	if ph < 1 {
		ph = 1
	}
	root.Measure(render.Constraints{MaxW: pw, MaxH: ph})
	root.Layout(render.Rect{X: 0, Y: 0, W: pw, H: ph})
	surf := canvas.NewCPUSurface(pw, ph)
	surf.FillRect(image.Rect(0, 0, pw, ph), theme.Active().Tokens.SurfaceDim)
	root.Draw(surf)
	rects := make([]LayoutRect, 0, len(placed))
	for _, p := range placed {
		b := p.w.Bounds()
		rects = append(rects, LayoutRect{
			ID:   p.w.ID(),
			X:    float64(b.X),
			Y:    float64(b.Y),
			W:    float64(b.W),
			H:    float64(b.H),
			Type: p.typ,
		})
	}
	return fitImage(surf.Image(), w, h, theme.Active().Tokens.SurfaceDim), rects, nil
}

// fitImage scales src to fit w×h preserving aspect and centres it on a
// canvas of bg.
func fitImage(src image.Image, w, h int, bg color.Color) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.Draw(dst, dst.Bounds(), &image.Uniform{C: bg}, image.Point{}, xdraw.Src)
	sb := src.Bounds()
	if sb.Dx() == 0 || sb.Dy() == 0 {
		return dst
	}
	scale := math.Min(float64(w)/float64(sb.Dx()), float64(h)/float64(sb.Dy()))
	tw := int(math.Max(1, math.Round(float64(sb.Dx())*scale)))
	th := int(math.Max(1, math.Round(float64(sb.Dy())*scale)))
	x0, y0 := (w-tw)/2, (h-th)/2
	xdraw.CatmullRom.Scale(dst, image.Rect(x0, y0, x0+tw, y0+th), src, sb, xdraw.Over, nil)
	return dst
}

// buildRecvRe finds the Build method's receiver type: the source's own
// file may be named anything, so the thumbnail parse names its buffer
// after the receiver instead of guessing.
var buildRecvRe = regexp.MustCompile(`func\s*\(\s*[A-Za-z_][A-Za-z0-9_]*\s+\*([A-Za-z_][A-Za-z0-9_]*)\s*\)\s*Build\s*\(`)

// thumbFilename names the parse buffer after the source's Build receiver:
// DeriveReceiverTypeName inverts the lower-cased stem back to the type.
func thumbFilename(source string) string {
	if m := buildRecvRe.FindStringSubmatch(source); m != nil && m[1] != "" {
		t := m[1]
		return strings.ToLower(t[:1]) + t[1:] + ".glimmer.go"
	}
	return "alt.glimmer.go"
}

type thumbPlaced struct {
	w   core.Widget
	typ string
}

// thumbMaterialize builds node's widget from the catalog and appends it,
// with every widget it builds below it, to ws. A child saved with
// Visible=false is left out with its whole subtree — the thumbnail shows
// what the page shows, unlike the design canvas, which keeps hidden
// widgets so they stay selectable. The root is never skipped: a page's
// root is the page.
func thumbMaterialize(reg *catalog.Registry, node *models.NodeJSON, ws *[]thumbPlaced) core.Widget {
	entry := reg.Get(node.Type)
	if entry == nil {
		return nil
	}
	w := sourcetrip.Construct(entry.ConstructKey(), node.ID, node.Props)
	if w == nil {
		return nil
	}
	*ws = append(*ws, thumbPlaced{w: w, typ: node.Type})
	for i := range node.Children {
		if thumbHidden(&node.Children[i]) {
			continue
		}
		child := thumbMaterialize(reg, &node.Children[i], ws)
		if child == nil {
			continue
		}
		if tc, ok := w.(thumbTabContainer); ok {
			labels := thumbTabLabels(node)
			label := ""
			if i < len(labels) {
				label = labels[i]
			}
			if label == "" {
				label = "Tab " + strconv.Itoa(i+1)
			}
			tc.AddTab(label, child)
			continue
		}
		w.AddChild(child)
	}
	return w
}

// thumbHidden reports whether n was saved hidden: Props["Visible"] is the bool false.
func thumbHidden(n *models.NodeJSON) bool {
	v, ok := n.Props["Visible"].(bool)
	return ok && !v
}

type thumbTabContainer interface {
	AddTab(label string, content core.Widget)
}

func thumbTabLabels(node *models.NodeJSON) []string {
	if raw, ok := node.Props["tabLabels"].([]string); ok {
		return raw
	}
	if iface, ok := node.Props["tabLabels"].([]interface{}); ok {
		out := make([]string, 0, len(iface))
		for _, v := range iface {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
