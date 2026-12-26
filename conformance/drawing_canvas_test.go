package conformance

import (
	"fmt"
	"testing"
)

// canvasPaintBody is a Draw method that calls every canvas.Surface painting
// method once.
const canvasPaintBody = `
func (w *%s) Draw(s canvas.Surface) {
	s.FillRect(nil, nil)
	s.Stroke(nil, 1, nil)
	s.DrawImageRect(nil, nil)
	s.DrawImageRectTinted(nil, nil, nil)
	s.DrawText("hi", nil, nil, nil)
	s.DrawSurface(nil, nil)
	s.DrawSurfaceAlpha(nil, nil, 0.5)
	s.DrawSurfaceClipped(nil, nil, nil)
	s.DrawSurfaceScaled(nil, nil)
}
`

func TestCheckHandDrawing_canvasSurface(t *testing.T) {
	t.Parallel()
	// Consumer tier (cards/ and pages/): every painting method on a
	// canvas.Surface is flagged, once per call.
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/strip.go": "package cards\n\nimport \"github.com/ricochet2200/glimmer/canvas\"\n\ntype strip struct{}\n" +
			fmt.Sprintf(canvasPaintBody, "strip"),
		"pages/panel.go": "package pages\n\nimport \"github.com/ricochet2200/glimmer/canvas\"\n\ntype panel struct{}\n" +
			fmt.Sprintf(canvasPaintBody, "panel"),
		// The same calls without the canvas import are not flagged.
		"cards/noimport.go": "package cards\n\ntype p interface {\n\tFillRect(r, c any)\n\tStroke(p any, w float64, c any)\n\tDrawImageRect(src, dst any)\n\tDrawImageRectTinted(src, dst, tint any)\n\tDrawText(str string, face, dot, c any)\n\tDrawSurface(src, at any)\n\tDrawSurfaceAlpha(src, at any, a float64)\n\tDrawSurfaceClipped(src, at, clip any)\n\tDrawSurfaceScaled(src, dst any)\n}\n\nfunc d(s p) {\n\ts.FillRect(nil, nil)\n\ts.Stroke(nil, 1, nil)\n\ts.DrawImageRect(nil, nil)\n\ts.DrawImageRectTinted(nil, nil, nil)\n\ts.DrawText(\"hi\", nil, nil, nil)\n\ts.DrawSurface(nil, nil)\n\ts.DrawSurfaceAlpha(nil, nil, 0.5)\n\ts.DrawSurfaceClipped(nil, nil, nil)\n\ts.DrawSurfaceScaled(nil, nil)\n}\n",
		// A Draw that only clips and delegates is not drawing.
		"pages/delegate.go": "package pages\n\nimport \"github.com/ricochet2200/glimmer/canvas\"\n\ntype panel struct {\n\tchild interface{ Draw(canvas.Surface) }\n}\n\nfunc (p *panel) Draw(s canvas.Surface) {\n\ts.SubSurface(nil)\n\tp.child.Draw(s)\n}\n",
	})
	got := CheckHandDrawing(cfg)
	if n := len(findingsIn(got, "strip.go")); n != len(canvasPaintMethods) {
		t.Errorf("cards/strip.go: want %d findings (one per painting method), got %d: %+v", len(canvasPaintMethods), n, findingsIn(got, "strip.go"))
	}
	if n := len(findingsIn(got, "panel.go")); n != len(canvasPaintMethods) {
		t.Errorf("pages/panel.go: want %d findings (one per painting method), got %d: %+v", len(canvasPaintMethods), n, findingsIn(got, "panel.go"))
	}
	if n := len(findingsIn(got, "noimport.go")); n != 0 {
		t.Errorf("noimport.go: same calls without the canvas import must not flag, got %d: %+v", n, findingsIn(got, "noimport.go"))
	}
	if n := len(findingsIn(got, "delegate.go")); n != 0 {
		t.Errorf("delegate.go: SubSurface and child.Draw(s) must not flag, got %d: %+v", n, findingsIn(got, "delegate.go"))
	}
	// Every finding is Blocking.
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("finding %s:%d: want Blocking, got %v", f.File, f.Line, f.Severity)
		}
	}

	// Framework tier: glimmer widgets paint through the canvas by design.
	cfgFW := fixtureRoot(t, Framework, map[string]string{
		"widgets/widget.go": "package widgets\n\nimport \"github.com/ricochet2200/glimmer/canvas\"\n\nfunc paint(s canvas.Surface) {\n\ts.FillRect(nil, nil)\n}\n",
	})
	if n := len(CheckHandDrawing(cfgFW)); n != 0 {
		t.Errorf("framework tier: s.FillRect must not flag, got %d: %+v", n, CheckHandDrawing(cfgFW))
	}
}
