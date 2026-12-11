package conformance

import (
	"go/ast"
	"go/token"
	"strings"
)

const ruleHandDrawing = "hand-drawing"

const (
	renderImport  = "github.com/ricochet2200/glimmer/render"
	vectorImport  = "github.com/hajimehoshi/ebiten/v2/vector"
	canvasImport  = "github.com/ricochet2200/glimmer/canvas"
)

// ebitenPaintMethods are *ebiten.Image methods that paint pixels. The names are
// distinctive enough that matching by selector name alone rarely false-positives
// in widget code.
var ebitenPaintMethods = map[string]bool{
	"Fill": true, "DrawImage": true, "DrawTriangles": true,
	"DrawRectShader": true, "DrawTrianglesShader": true, "WritePixels": true,
}

// canvasPaintMethods are the painting methods of canvas.Surface (the way
// glimmer actually draws). Fill is already covered by ebitenPaintMethods;
// SubSurface, Bounds, NewLayer, Clear and the metrics (NewFace) do not paint
// and are excluded. These names are less distinctive than the ebiten ones, so
// the check requires the file to import glimmer/canvas.
var canvasPaintMethods = map[string]bool{
	"FillRect": true, "Stroke": true, "DrawImageRect": true,
	"DrawImageRectTinted": true, "DrawText": true, "DrawSurface": true,
	"DrawSurfaceAlpha": true, "DrawSurfaceClipped": true, "DrawSurfaceScaled": true,
}

// CheckHandDrawing enforces the tier-specific drawing boundary:
//
//   - Framework (glimmer): widget code may call the render AA primitives, but
//     must not rasterize curves by hand. The actionable, deterministic ban is
//     per-pixel writes — X.Set(x,y,c) / X.SetRGBA(x,y,c). render/ itself is the
//     drawing layer and is not in the scanned roots.
//   - Consumer (garnish): no direct drawing at all. Calls into render.Draw*,
//     ebiten paint methods, vector.*, and the canvas.Surface painting methods
//     (in files that import glimmer/canvas) are flagged — garnish composes
//     glimmer widgets; an affordance that needs painting belongs in glimmer.
func CheckHandDrawing(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleHandDrawing, f.Key) {
			return nil
		}
		renderLocal, hasRender := importsPkg(f, renderImport)
		vectorLocal, hasVector := importsPkg(f, vectorImport)
		_, hasCanvas := importsPkg(f, canvasImport)
		var out []Finding
		add := func(pos token.Pos, msg string) {
			out = append(out, Finding{File: f.Abs, Line: f.line(pos), Rule: ruleHandDrawing, Severity: Blocking, Message: msg})
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			// Per-pixel rasterization — banned in BOTH tiers.
			if (sel.Sel.Name == "Set" || sel.Sel.Name == "SetRGBA") && len(call.Args) == 3 {
				add(sel.Sel.Pos(), "per-pixel "+sel.Sel.Name+"(x,y,c) — rasterize curves through the render AA primitives (DrawRoundedFilled/DrawArc/…), never a per-pixel mask")
				return true
			}
			if f.Tier != Consumer {
				return true
			}
			// Consumer tier: no direct drawing of any kind.
			if pkg, ok := sel.X.(*ast.Ident); ok {
				if hasRender && pkg.Name == renderLocal && strings.HasPrefix(sel.Sel.Name, "Draw") {
					add(sel.Sel.Pos(), "garnish must not draw: render."+sel.Sel.Name+" — compose glimmer widgets; if an affordance needs painting, add the widget to glimmer")
					return true
				}
				if hasVector && pkg.Name == vectorLocal {
					add(sel.Sel.Pos(), "garnish must not draw: vector."+sel.Sel.Name+" — compose glimmer widgets instead")
					return true
				}
			}
			if ebitenPaintMethods[sel.Sel.Name] {
				add(sel.Sel.Pos(), "garnish must not draw: ."+sel.Sel.Name+"(...) paints an ebiten.Image — compose glimmer widgets instead")
			}
			if hasCanvas && canvasPaintMethods[sel.Sel.Name] {
				add(sel.Sel.Pos(), "garnish must not draw: ."+sel.Sel.Name+"(...) paints a canvas.Surface — compose glimmer widgets; if an affordance needs painting, add the widget to glimmer")
			}
			return true
		})
		return out
	})
}
