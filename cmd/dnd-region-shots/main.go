// dnd-region-shots renders drop-region heatmaps for the designer canvas.
//
// For each scenario it builds a populated Canvas, lays it out, renders the
// real widgets, then samples Canvas.ProbeDrop across the whole surface and
// paints a translucent color per resolved drop action on top. Bugs in the
// drop logic surface as the picture: jagged or asymmetric boundaries,
// unreachable slivers, or a region that resolves to a surprising container.
//
// The decision function is the production one — ProbeDrop shares resolveDrop /
// computeDropIndex with the live drop path (guarded by
// TestProbeDrop_MatchesOnDragOver), and build() enters a drag so the drop
// frames inflate — so the heatmap is what the designer actually does mid-drag,
// not a re-description of it.
//
// Output: PNGs into the drag-and-drop wiki section's asset folder
// (docs/kb/designer/drag-and-drop/index.assets/), embedded by that section's
// drop-regions.md and pushed to the server by cmd/kbupload.
// Like cmd/widget-shots it draws straight onto a pure-Go CPU surface
// (canvas.NewCPUSurface) — no ebiten frame, no window. (It still links ebiten
// transitively through the widgets package, so it is not yet cgo-free on Linux.)
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// sampleStep is the heatmap grid pitch in px. Small enough to catch a 12px
// dropFuzz band or a 6px empty-container rim, coarse enough to stay fast.
const sampleStep = 4

// legendW is the right-hand column width reserved for the color key.
const legendW = 340

// scene is one heatmap figure: a payload type dragged over a canvas built from
// doc(), sampled and colored by the action ProbeDrop returns. stage, when set,
// prepares a mid-gesture state after the initial layout (scrolling a list,
// collapsing an accordion, parking a tab host on another tab) and re-lays out
// before the drag frames inflate. Every scene with a child also renders a
// canvas-move column (the first root child dragged through ProbeMoveDrop);
// scenes with no children (empty root/grid) render palette-only.
type scene struct {
	name    string
	w, h    int    // canvas (left) region; total image is w+legendW × h
	payload string // catalog Type being dragged
	doc     func() *models.Document
	stage   func(c *widgets.Canvas)
}

// moveID names the existing node the canvas-move column drags: the first
// root child, which is always present except in the empty scenes.
func (s scene) moveID() string {
	if kids := s.doc().Root.Children; len(kids) > 0 {
		return kids[0].ID
	}
	return ""
}

func (s scene) build() *widgets.Canvas {
	reg := catalog.New()
	d := s.doc()
	c := widgets.NewCanvas(reg, d, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(d)
	c.Layout(render.Rect{X: 0, Y: 0, W: s.w, H: s.h})
	if s.stage != nil {
		s.stage(c)
		c.Layout(render.Rect{X: 0, Y: 0, W: s.w, H: s.h})
	}
	// Enter the drag so the canvas inflates its drop frames — the heatmap then
	// reflects the real mid-drag layout the user aims at, not the flush resting
	// layout. (OnDragEnter ignores its event and applies the frames.)
	c.OnDragEnter(nil)
	return c
}

// action is the distinct drop outcome for a sampled point — the heatmap's
// unit. Two points share a color iff their action tuples are equal.
type action struct {
	parent    string
	index     int
	escalated bool
}

func (a action) key() string {
	return fmt.Sprintf("%s#%d#%v", a.parent, a.index, a.escalated)
}

// region collects everything needed to draw one bucket's color + legend row.
type region struct {
	col        color.RGBA
	count      int
	sumX, sumY int    // centroid accumulator, for the in-place label
	legend     string // legend sentence
	idxLabel   string // stamped at the centroid ("" to skip)
}

// palette is a set of visually distinct hues; each new action claims the next
// one. More than this many actions in a single scene is itself a smell.
var palette = []color.RGBA{
	{0x42, 0x85, 0xf4, 0xff}, // blue
	{0x34, 0xa8, 0x53, 0xff}, // green
	{0xea, 0x43, 0x35, 0xff}, // red
	{0xfb, 0xbc, 0x05, 0xff}, // amber
	{0x9c, 0x27, 0xb0, 0xff}, // purple
	{0x00, 0xac, 0xc1, 0xff}, // cyan
	{0xff, 0x70, 0x43, 0xff}, // deep orange
	{0x79, 0x55, 0x48, 0xff}, // brown
	{0xec, 0x40, 0x7a, 0xff}, // pink
	{0x8b, 0xc3, 0x4a, 0xff}, // lime
	{0x60, 0x7d, 0x8b, 0xff}, // blue grey
	{0x00, 0x89, 0x7b, 0xff}, // teal
}

// Per-cell fill opacity. The full-resolution view stays light so the widget
// under it reads; the category view is about footprint share, not detail, so it
// fills more solidly to make each bucket's area obvious.
const (
	detailAlpha   = 0x40 // ~25%
	categoryAlpha = 0x80 // ~50%
)

// classify maps a sampled action to a stable bucket key, a legend sentence,
// the label to stamp at the bucket centroid ("" to skip), and an optional fixed
// color (nil → assign the next palette hue in first-seen order). It is the only
// thing that differs between the full-resolution and category views.
type classify func(doc *models.Document, a action) (key, legend, idxLabel string, fixed *color.RGBA)

func (s scene) renderWith(cz classify, alpha uint8) *image.RGBA {
	c := s.build()
	return renderSampled(c, s, cz, alpha, "")
}

// renderMove samples the same surface through the canvas-move probe: the
// dragged node is excluded from the hit-test and the slot scan, so the
// column shows destination-space resolution. It is the same decision
// function moveDragOver shares with the live path.
func (s scene) renderMove(cz classify, alpha uint8, moveID string) *image.RGBA {
	c := s.build()
	return renderSampled(c, s, moveClass(moveID), alpha, moveID)
}

func renderSampled(c *widgets.Canvas, s scene, cz classify, alpha uint8, moveExclude string) *image.RGBA {
	totalW := s.w + legendW
	surf := canvas.NewCPUSurface(totalW, s.h)
	bg := theme.Active().Tokens.SurfaceDim
	if bg.A == 0 {
		bg = color.RGBA{R: 0xfe, G: 0xfb, B: 0xff, A: 0xff}
	}
	surf.FillRect(image.Rect(0, 0, totalW, s.h), bg)

	// Base layer: the real widgets.
	c.Draw(surf)

	// Sample the decision function and bucket points, preserving first-seen
	// order so colors stay stable and the legend reads top-down.
	regions := map[string]*region{}
	var order []string
	for y := 0; y < s.h; y += sampleStep {
		for x := 0; x < s.w; x += sampleStep {
			var parent string
			var idx int
			var esc bool
			if moveExclude != "" {
				parent, idx, esc = c.ProbeMoveDrop(render.Point{X: x, Y: y}, s.payload, moveExclude)
			} else {
				parent, idx, esc = c.ProbeDrop(render.Point{X: x, Y: y}, s.payload)
			}
			a := action{parent: parent, index: idx, escalated: esc}
			key, legend, idxLabel, fixed := cz(c.Doc(), a)
			r := regions[key]
			if r == nil {
				col := palette[len(order)%len(palette)]
				if fixed != nil {
					col = *fixed
				}
				r = &region{col: col, legend: legend, idxLabel: idxLabel}
				regions[key] = r
				order = append(order, key)
			}
			r.count++
			r.sumX += x
			r.sumY += y
			fill := r.col
			fill.A = alpha
			surf.FillRect(image.Rect(x, y, x+sampleStep, y+sampleStep), fill)
		}
	}

	// Outline every widget on top of the overlay so its footprint stays crisp
	// — the widgets' own borders wash out under the translucent fill.
	strokeNodeBorders(surf, c, &c.Doc().Root)

	// Stamp each bucket's label at its centroid (skip tiny or unlabeled ones).
	for _, k := range order {
		r := regions[k]
		if r.count < 12 || r.idxLabel == "" {
			continue
		}
		render.DrawUITextBold(surf, r.idxLabel, r.sumX/r.count-3, r.sumY/r.count-7, color.RGBA{0, 0, 0, 0xff})
	}

	s.drawLegend(surf, regions, order, moveExclude)

	return surf.Image()
}

// strokeNodeBorders walks the doc tree and outlines each node's live bounds in
// a dark stroke so widget footprints (and container nesting) read clearly
// through the translucent heatmap.
func strokeNodeBorders(dst canvas.Surface, c *widgets.Canvas, n *models.NodeJSON) {
	if cn := c.FindCanvasNode(n.ID); cn != nil {
		if b := cn.Bounds(); b.W > 0 && b.H > 0 {
			render.DrawRoundedOutline(dst, b, 0, 2, color.RGBA{0x20, 0x20, 0x20, 0xe0})
		}
	}
	for i := range n.Children {
		strokeNodeBorders(dst, c, &n.Children[i])
	}
}

func (s scene) drawLegend(dst canvas.Surface, regions map[string]*region, order []string, moveExclude string) {
	x0 := s.w + 12
	ink := color.RGBA{0x1a, 0x1a, 0x1a, 0xff}
	render.DrawUITextBold(dst, s.name, x0, 10, ink)
	if moveExclude != "" {
		render.DrawUIText(dst, "moving: "+moveExclude+" ("+s.payload+" shape)", x0, 28, ink)
	} else {
		render.DrawUIText(dst, "dragging: "+s.payload, x0, 28, ink)
	}
	y := 52
	for _, k := range order {
		r := regions[k]
		sw := r.col
		sw.A = 0xff
		dst.FillRect(image.Rect(x0, y, x0+16, y+16), sw)
		render.DrawRoundedOutline(dst, render.Rect{X: x0, Y: y, W: 16, H: 16}, 0, 1, ink)
		render.DrawUIText(dst, r.legend, x0+24, y+1, ink)
		y += 24
	}
}

// tupleClass is the full-resolution view: every distinct (parent, slot, escape)
// gets its own hue.
func tupleClass(doc *models.Document, a action) (key, legend, idxLabel string, fixed *color.RGBA) {
	idxLabel = strconv.Itoa(a.index)
	if a.escalated {
		idxLabel += "*"
	}
	return a.key(), describe(doc, a), idxLabel, nil
}

// categoryClass collapses actions into four meaning buckets so the share of the
// surface each claims is obvious — the view for the append-vs-between question.
func categoryClass(doc *models.Document, a action) (key, legend, idxLabel string, fixed *color.RGBA) {
	green := color.RGBA{0x34, 0xa8, 0x53, 0xff}
	blue := color.RGBA{0x42, 0x85, 0xf4, 0xff}
	orange := color.RGBA{0xff, 0x70, 0x43, 0xff}
	purple := color.RGBA{0x9c, 0x27, 0xb0, 0xff}
	if a.escalated {
		return "escape", "BESIDE the container (edge-escape)", "", &purple
	}
	count := 0
	if p := doc.FindByID(a.parent); p != nil {
		count = len(p.Children)
	}
	switch {
	case count == 0:
		return "fill", "into an empty container (first child)", "", &green
	case a.index >= count:
		return "append", "APPEND (after the last child)", "", &orange
	default:
		return "between", "insert BETWEEN existing children", "", &blue
	}
}

// splitterBugClass highlights only the region whose drop lands directly into a
// Splitter (a third child into a two-slot container) in stark red; everything
// else is muted grey. It isolates the §4.1 bug from the busy full-resolution
// heatmap.
func splitterBugClass(doc *models.Document, a action) (key, legend, idxLabel string, fixed *color.RGBA) {
	red := color.RGBA{0xea, 0x43, 0x35, 0xff}
	grey := color.RGBA{0x9e, 0x9e, 0x9e, 0xff}
	if !a.escalated {
		if p := doc.FindByID(a.parent); p != nil && p.Type == "Splitter" {
			return "bug", "BUG: inserts a 3rd child into the 2-slot Splitter", "X", &red
		}
	}
	return "ok", "everything else (resolves to a pane or escapes)", "", &grey
}

// describe renders one action as a human sentence for the full-resolution
// legend.
func describe(doc *models.Document, a action) string {
	return describeCount(doc, a, docChildCount(doc, a.parent))
}

// docChildCount returns the document child count of parentID.
func docChildCount(doc *models.Document, parentID string) int {
	if p := doc.FindByID(parentID); p != nil {
		return len(p.Children)
	}
	return 0
}

func describeCount(doc *models.Document, a action, count int) string {
	parent := doc.FindByID(a.parent)
	label := a.parent
	if parent != nil {
		if lay, _ := parent.Props["layout"].(string); lay != "" {
			label = fmt.Sprintf("%s [%s]", a.parent, lay)
		}
	}
	verb := "into"
	tail := ""
	if a.escalated {
		verb = "BESIDE→ into"
		tail = "  (edge-escape)"
	}
	return fmt.Sprintf("%s %s, slot %d/%d%s", verb, label, a.index, count, tail)
}

// moveClass renders the canvas-move column: the same tuple buckets as the
// palette view, but counts name destination space (the dragged node no
// longer contends for a slot in its old parent).
func moveClass(moveID string) classify {
	return func(doc *models.Document, a action) (key, legend, idxLabel string, fixed *color.RGBA) {
		idxLabel = strconv.Itoa(a.index)
		if a.escalated {
			idxLabel += "*"
		}
		count := docChildCount(doc, a.parent)
		if parentOf(doc, moveID) == a.parent {
			count--
		}
		if count < 0 {
			count = 0
		}
		return a.key(), describeCount(doc, a, count), idxLabel, nil
	}
}

// parentOf returns the ID of the node directly containing targetID.
func parentOf(doc *models.Document, targetID string) string {
	var walk func(n *models.NodeJSON) string
	walk = func(n *models.NodeJSON) string {
		for i := range n.Children {
			if n.Children[i].ID == targetID {
				return n.ID
			}
			if found := walk(&n.Children[i]); found != "" {
				return found
			}
		}
		return ""
	}
	return walk(&doc.Root)
}

// ---- scenario matrix ------------------------------------------------------

func node(typ, id string, props map[string]interface{}, children ...models.NodeJSON) models.NodeJSON {
	return models.NodeJSON{Type: typ, ID: id, Props: props, Children: children}
}

func stretch(h, v int) map[string]interface{} {
	return map[string]interface{}{"hints": map[string]interface{}{"stretchH": h, "stretchV": v}}
}

func layoutProps(kind string) map[string]interface{} {
	return map[string]interface{}{"layout": kind, "spacing": 8}
}

// rootDoc builds a document whose root carries rootLayout (+ cols for Grid).
func rootDoc(rootLayout string, cols int, children ...models.NodeJSON) func() *models.Document {
	return func() *models.Document {
		d := models.New()
		d.Root.Props["layout"] = rootLayout
		if cols > 0 {
			d.Root.Props["cols"] = cols
		}
		d.Root.Children = children
		return d
	}
}

// cont is a populated sub-container with an explicit layout, for nesting.
func cont(id, kind string, children ...models.NodeJSON) models.NodeJSON {
	return node("Container", id, layoutProps(kind), children...)
}

func scenes() []scene {
	return []scene{
		// ── Flat layouts, populated ────────────────────────────────────
		{
			name: "01-vertical-three-inputs", w: 460, h: 300, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("TextInput", "a", nil),
				node("TextInput", "b", nil),
				node("TextInput", "c", nil),
			),
		},
		{
			name: "02-horizontal-three-buttons", w: 560, h: 200, payload: "NotificationList",
			doc: rootDoc("Horizontal", 0,
				node("Button", "a", nil),
				node("Button", "b", nil),
				node("Button", "c", nil),
			),
		},
		{
			name: "03-wrap-many", w: 560, h: 320, payload: "NotificationList",
			doc: rootDoc("Wrap", 0,
				node("Button", "a", nil), node("Button", "b", nil),
				node("Button", "c", nil), node("Button", "d", nil),
				node("Button", "e", nil), node("Button", "f", nil),
				node("Button", "g", nil),
			),
		},
		{
			name: "04-grid-3col", w: 600, h: 320, payload: "NotificationList",
			doc: rootDoc("Grid", 3,
				node("Button", "a", nil), node("Button", "b", nil),
				node("Button", "c", nil), node("Button", "d", nil),
				node("Button", "e", nil),
			),
		},
		{
			name: "05-none-free", w: 480, h: 280, payload: "NotificationList",
			doc: rootDoc("None", 0,
				node("Button", "a", nil),
				node("Button", "b", nil),
			),
		},

		// ── Stretch hints ──────────────────────────────────────────────
		{
			name: "06-vertical-stretch-middle", w: 460, h: 340, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("Button", "top", nil),
				node("Container", "mid", mergeProps(layoutProps("Vertical"), stretch(0, 1))),
				node("Button", "bot", nil),
			),
		},
		{
			name: "07-horizontal-spacer-middle", w: 600, h: 200, payload: "NotificationList",
			doc: rootDoc("Horizontal", 0,
				node("Button", "left", nil),
				node("Container", "spacer", mergeProps(layoutProps("Horizontal"), stretch(1, 0))),
				node("Button", "right", nil),
			),
		},
		{
			name: "08-vertical-one-tall-child", w: 460, h: 360, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("Container", "tall", mergeProps(layoutProps("Vertical"), stretch(0, 1),
					map[string]interface{}{"hints": map[string]interface{}{"fixedH": 220, "stretchV": 0}}),
					node("TextInput", "x", nil),
				),
			),
		},

		// ── Empty containers ───────────────────────────────────────────
		{
			name: "09-empty-container-among-siblings", w: 460, h: 320, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("Button", "a", nil),
				cont("empty", "Vertical"),
				node("Button", "b", nil),
			),
		},
		{
			name: "10-empty-root", w: 460, h: 280, payload: "NotificationList",
			doc: rootDoc("Vertical", 0),
		},

		// ── Nested ─────────────────────────────────────────────────────
		{
			name: "11-row-in-column", w: 560, h: 340, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				cont("row", "Horizontal",
					node("TextInput", "a", nil),
					node("TextInput", "b", nil),
					node("TextInput", "c", nil),
				),
				node("Button", "below", nil),
			),
		},
		{
			name: "12-column-in-row", w: 600, h: 320, payload: "NotificationList",
			doc: rootDoc("Horizontal", 0,
				cont("col", "Vertical",
					node("Button", "a", nil),
					node("Button", "b", nil),
				),
				node("Button", "side", nil),
			),
		},
		{
			name: "13-three-levels", w: 600, h: 380, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				cont("mid", "Vertical",
					cont("inner", "Horizontal",
						node("TextInput", "a", nil),
						node("TextInput", "b", nil),
					),
				),
				node("Button", "below", nil),
			),
		},
		{
			name: "14-two-sibling-containers", w: 520, h: 380, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				cont("A", "Vertical",
					node("TextInput", "a1", nil),
					node("TextInput", "a2", nil),
				),
				cont("B", "Vertical",
					node("Button", "b1", nil),
				),
			),
		},
		{
			name: "15-single-container-fills-root", w: 480, h: 340, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("Container", "only", mergeProps(layoutProps("Vertical"), stretch(1, 1)),
					node("TextInput", "a", nil),
					node("TextInput", "b", nil),
				),
			),
		},

		// ── Special containers ─────────────────────────────────────────
		{
			name: "16-splitter", w: 640, h: 320, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("Splitter", "split", nil,
					cont("leftcol", "Vertical", node("TextInput", "a", nil)),
					cont("rightcol", "Vertical", node("Button", "b", nil)),
				),
			),
		},
		{
			name: "17-tabview", w: 560, h: 320, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("TabView", "tabs", nil,
					cont("page1", "Vertical",
						node("TextInput", "a", nil),
						node("TextInput", "b", nil),
					),
				),
			),
		},
		{
			name: "19-splitter-empty", w: 640, h: 360, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("Button", "a", nil),
				node("Button", "b", nil),
				node("Splitter", "split", nil),
			),
		},
		{
			name: "20-splitter-half-filled", w: 640, h: 360, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("Button", "b", nil),
				node("Splitter", "split", nil,
					node("Button", "a", nil),
				),
			),
		},
		{
			name: "18-grid-empty", w: 600, h: 280, payload: "NotificationList",
			doc: rootDoc("Grid", 3),
		},

		// ── Scrolled, collapsed, inactive (the matrix states) ─────────
		{
			name: "21-scrolled-list", w: 460, h: 360, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("Button", "above", nil),
				node("Container", "scroll", mergeProps(layoutProps("Vertical"),
					map[string]interface{}{"OverflowY": "OverflowAuto", "hints": map[string]interface{}{"fixedH": 220}}),
					node("TextInput", "r0", nil),
					node("TextInput", "r1", nil),
					node("TextInput", "r2", nil),
					node("TextInput", "r3", nil),
					node("TextInput", "r4", nil),
				),
				node("Button", "below", nil),
			),
			stage: func(c *widgets.Canvas) {
				if cn := c.FindCanvasNode("scroll"); cn != nil {
					if sc, ok := cn.Widget.(interface{ ScrollTo(x, y int) }); ok {
						sc.ScrollTo(0, 120)
					}
				}
			},
		},
		{
			name: "22-collapsed-accordion", w: 460, h: 320, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("Accordion", "acc", nil,
					node("Container", "body0", layoutProps("Vertical"),
						node("TextInput", "b0", nil),
						node("TextInput", "b1", nil),
					),
				),
				node("Button", "below", nil),
			),
			stage: func(c *widgets.Canvas) {
				// Drain the collapse animation headlessly (no update loop
				// runs here): SetExpanded only retargets it.
				if cn := c.FindCanvasNode("acc"); cn != nil {
					if acc, ok := cn.Widget.(interface {
						SetExpanded(bool)
						Update()
					}); ok {
						acc.SetExpanded(true)
						for i := 0; i < 30; i++ {
							acc.Update()
						}
						acc.SetExpanded(false)
						for i := 0; i < 30; i++ {
							acc.Update()
						}
					}
				}
			},
		},
		{
			name: "23-tabview-inactive-page", w: 560, h: 320, payload: "NotificationList",
			doc: rootDoc("Vertical", 0,
				node("TabView", "tabs", map[string]interface{}{"tabLabels": []interface{}{"One", "Two"}},
					node("Container", "page0", layoutProps("Vertical"),
						node("Button", "p0a", nil),
					),
					node("Container", "page1", layoutProps("Vertical"),
						node("TextInput", "p1a", nil),
					),
				),
			),
			stage: func(c *widgets.Canvas) {
				// Visit the second tab so it earns stale bounds, then
				// leave it: the heatmap must show no region resolving
				// into the hidden page.
				if cn := c.FindCanvasNode("tabs"); cn != nil {
					if tv, ok := cn.Widget.(interface {
						Select(int)
						Active() int
					}); ok {
						tv.Select(1)
						c.Layout(render.Rect{X: 0, Y: 0, W: 560, H: 320})
						tv.Select(0)
					}
				}
			},
		},
	}
}

// mergeProps shallow-merges later maps over earlier ones (and nested "hints").
func mergeProps(maps ...map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for _, m := range maps {
		for k, v := range m {
			if k == "hints" {
				h, _ := out["hints"].(map[string]interface{})
				if h == nil {
					h = map[string]interface{}{}
					out["hints"] = h
				}
				for hk, hv := range v.(map[string]interface{}) {
					h[hk] = hv
				}
				continue
			}
			out[k] = v
		}
	}
	return out
}

// ---- render harness -------------------------------------------------------

// categoryScenes also get a second, collapsed-category render (-category.png)
// for the append-vs-between question — the cases where the trailing-whitespace
// "append" footprint vs. the "between" slots is the thing to weigh.
var categoryScenes = map[string]bool{
	"01-vertical-three-inputs":       true,
	"02-horizontal-three-buttons":    true,
	"11-row-in-column":               true,
	"15-single-container-fills-root": true,
}

// renderScenes draws every scene's heatmap straight onto a CPU surface and
// writes the PNGs — no ebiten frame, no window. Every scene with a child
// also gets a canvas-move column (-move.png): the same surface sampled
// through ProbeMoveDrop with the first root child excluded, so the palette
// and move resolutions can be compared side by side.
func renderScenes(outDir string, scenes []scene) {
	for _, s := range scenes {
		writePNG(outDir, s.name, s.renderWith(tupleClass, detailAlpha))
		if categoryScenes[s.name] {
			writePNG(outDir, s.name+"-category", s.renderWith(categoryClass, categoryAlpha))
		}
		if s.name == "16-splitter" {
			writePNG(outDir, s.name+"-bug", s.renderWith(splitterBugClass, categoryAlpha))
		}
		if moveID := s.moveID(); moveID != "" {
			writePNG(outDir, s.name+"-move", s.renderMove(tupleClass, detailAlpha, moveID))
		}
	}
}

func writePNG(outDir, name string, rgba *image.RGBA) {
	f, err := os.Create(filepath.Join(outDir, name+".png"))
	if err != nil {
		log.Printf("%s: %v", name, err)
		return
	}
	defer f.Close()
	if err := png.Encode(f, rgba); err != nil {
		log.Printf("%s: encode: %v", name, err)
		return
	}
	fmt.Printf("ok  %s.png\n", name)
}

func main() {
	out := flag.String("out", filepath.Join("docs", "kb", "designer", "drag-and-drop", "index.assets"), "directory to write the PNGs into")
	filter := flag.String("filter", "", "render only scenes whose name contains this substring")
	flag.Parse()
	theme.SetTheme(themes.Light())
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatalf("mkdir %s: %v", *out, err)
	}
	sc := scenes()
	if *filter != "" {
		kept := sc[:0]
		for _, s := range sc {
			if strings.Contains(s.name, *filter) {
				kept = append(kept, s)
			}
		}
		sc = kept
	}
	sort.Slice(sc, func(i, j int) bool { return sc[i].name < sc[j].name })
	renderScenes(*out, sc)
}
