package conformance

import (
	"testing"
)

func TestCheckSingleActiveSignal(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad_border.go": `package w

import "github.com/ricochet2200/glimmer/render"

func checkedBtnStyles(c colorRGBA) *render.Style {
	Checked := &render.Style{BackgroundColor: &c, BorderWidth: 1}
	_ = Checked
	return Checked
}

type colorRGBA = render.Style
`,
		"bad_tab.go": `package w

import "github.com/ricochet2200/glimmer/render"

func drawTabIndicator(s any, r render.Rect, c any) {
	render.FillRect(s, r, c)
	_ = render.Style{BorderWidth: 1}
}
`,
		"good_fillrect_no_indicator.go": `package w

import "github.com/ricochet2200/glimmer/render"

func drawSomething(s any, r render.Rect, c any) {
	render.FillRect(s, r, c)
	_ = render.Style{BorderWidth: 1}
}
`,
		"good_fill_only.go": `package w

import "github.com/ricochet2200/glimmer/render"

func checkedBtnStyles(c colorRGBA) *render.Style {
	Checked := &render.Style{BackgroundColor: &c, BorderWidth: 0}
	_ = Checked
	return Checked
}

type colorRGBA = render.Style
`,
		"good_outline_only.go": `package w

import "github.com/ricochet2200/glimmer/render"

func normalBtnStyles() *render.Style {
	return &render.Style{BorderWidth: 1}
}
`,
	})
	got := CheckSingleActiveSignal(cfg)
	if n := len(findingsIn(got, "bad_border.go")); n != 1 {
		t.Errorf("bad_border.go: want 1 single-active-signal finding, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "bad_tab.go")); n != 1 {
		t.Errorf("bad_tab.go: Indicator + FillRect + outline must flag, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "good_fillrect_no_indicator.go")); n != 0 {
		t.Errorf("good_fillrect_no_indicator.go: FillRect+border without Indicator marker must not flag, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "good_fill_only.go")); n != 0 {
		t.Errorf("good_fill_only.go: fill with BorderWidth 0 must not flag, got %d", n)
	}
	if n := len(findingsIn(got, "good_outline_only.go")); n != 0 {
		t.Errorf("good_outline_only.go: outline without checked fill must not flag, got %d", n)
	}
	if len(got) > 0 && got[0].Severity != Blocking {
		t.Errorf("single-active-signal findings must be Blocking, got %v", got[0].Severity)
	}
}

func TestCheckSingleActiveSignalTabUnderline(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"tab.go": `package w

import "github.com/ricochet2200/glimmer/render"

func drawTabIndicator(s any, r render.Rect, c any) {
	render.FillRect(s, r, c)
	_ = render.Style{BorderWidth: 1}
}
`,
	})
	got := CheckSingleActiveSignal(cfg)
	// Indicator ident + FillRect + outline in one func: the tab half fires.
	if n := len(findingsIn(got, "tab.go")); n != 1 {
		t.Errorf("tab.go: want 1 tab-underline finding, got %d: %+v", n, got)
	}
}
