package conformance

import (
	"testing"
)

func TestCheckRedundantChrome(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go": `package w

import "github.com/ricochet2200/glimmer/render"

var paper = render.Box{Top: 4, Bottom: 4}

func draw(s any, r render.Rect) { render.DrawRoundedFilled(s, r, 4, nil) }
`,
		"good_symmetric.go": `package w

import "github.com/ricochet2200/glimmer/render"

var pad = render.Box{Left: 8, Top: 8, Right: 8, Bottom: 8}

func draw(s any, r render.Rect, w, h int) { render.DrawRoundedFilled(s, r, 0, nil) }
`,
		"good_no_inner.go": `package w

import "github.com/ricochet2200/glimmer/render"

var paper = render.Box{Top: 4, Bottom: 4}

func f() int { return 1 }
`,
	})
	got := CheckRedundantChrome(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: want 1 redundant-chrome finding, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "good_symmetric.go")); n != 0 {
		t.Errorf("good_symmetric.go: symmetric padding must not flag, got %d", n)
	}
	if n := len(findingsIn(got, "good_no_inner.go")); n != 0 {
		t.Errorf("good_no_inner.go: no inner highlight must not flag, got %d", n)
	}
	if len(got) > 0 && got[0].Severity != Blocking {
		t.Errorf("redundant-chrome findings must be Blocking, got %v", got[0].Severity)
	}
}
