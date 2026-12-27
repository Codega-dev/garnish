package conformance

import (
	"os"
	"testing"
)

// TestSelectionChromeRegression is the cross-boundary regression test for the
// three screenshots that motivated the rules: a context menu wrapping sharp
// rows in a rounded vertical-only paper (redundant-chrome), and a checked
// button/tab painting fill plus outline (single-active-signal). One corpus,
// both rules, every finding jumpable.
func TestSelectionChromeRegression(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"menu.go": `package w

import "github.com/ricochet2200/glimmer/render"

var menuPaper = render.Box{Top: 4, Bottom: 4}

func drawRow(s any, r render.Rect) { render.DrawRoundedFilled(s, r, 4, nil) }
`,
		"tabbutton.go": `package w

import "github.com/ricochet2200/glimmer/render"

func checkedTabStyle(c render.Style) *render.Style {
	Checked := &render.Style{BackgroundColor: c.BackgroundColor, BorderWidth: 1}
	_ = Checked
	return Checked
}

func drawTabIndicator(s any, r render.Rect, c any) {
	render.FillRect(s, r, c)
	_ = render.Style{BorderWidth: 1}
}
`,
	})
	redundant := byRule(CheckRedundantChrome(cfg), ruleRedundantChrome)
	single := byRule(CheckSingleActiveSignal(cfg), ruleSingleActiveSignal)
	if len(redundant) != 1 {
		t.Errorf("menu.go: want 1 redundant-chrome finding, got %d: %+v", len(redundant), redundant)
	}
	if len(single) < 1 {
		t.Errorf("tabbutton.go: want >=1 single-active-signal findings, got %d: %+v", len(single), single)
	}
	for _, f := range append(redundant, single...) {
		if f.File == "" || f.Line < 1 {
			t.Errorf("finding has no jumpable File:Line: %+v", f)
			continue
		}
		if _, err := os.Stat(f.File); err != nil {
			t.Errorf("finding points at unreadable path %s: %v", f.File, err)
		}
		if f.Severity != Blocking {
			t.Errorf("selection-chrome findings must be Blocking, got %v", f.Severity)
		}
	}
}
