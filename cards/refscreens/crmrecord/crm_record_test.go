package crmrecord

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// Reference-screen harness. Copy this file next to your own screen and change
// the four names below; everything else is generic.
const (
	screenName  = "crm_record"            // PNG / layout file prefix
	glimmerFile = "crm_record.glimmer.go" // the designer-owned file
	pageW       = 1440                    // desktop render size
	pageH       = 900
)

func newScreen() core.Widget { return NewCrmRecord() }

// TestScreenRenders builds the COMPILED page (Build + bindData, so the PNG
// shows the real in-memory rows), lays it out at pageW×pageH and draws it on
// the CPU rasteriser in the light and the dark theme. It always checks that
// the bound table received its rows; it writes PNGs and a layout map only when
// REFSCREEN_OUT names a directory:
//
//	REFSCREEN_OUT=/c/tmp/out go test ./cards/refscreens/crmrecord -run TestScreenRenders -v
func TestScreenRenders(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out != "" {
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })

	for _, mode := range []struct {
		name string
		th   *theme.Theme
	}{{"light", themes.Light()}, {"dark", themes.Dark()}} {
		t.Run(mode.name, func(t *testing.T) {
			theme.SetTheme(mode.th)
			root := newScreen()
			t.Cleanup(func() { core.FireUnmount(root) })

			root.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
			root.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
			surf := canvas.NewCPUSurface(pageW, pageH)
			surf.FillRect(image.Rect(0, 0, pageW, pageH), theme.Active().Tokens.Surface)
			root.Draw(surf)

			assertBoundRows(t, root)

			if out == "" {
				return
			}
			png1 := filepath.Join(out, fmt.Sprintf("%s-%s.png", screenName, mode.name))
			f, err := os.Create(png1)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, surf.Image()); err != nil {
				t.Fatal(err)
			}
			t.Logf("wrote %s", png1)
			if mode.name == "light" {
				lm := filepath.Join(out, screenName+"-layout.json")
				if err := writeLayoutMap(lm, root); err != nil {
					t.Fatal(err)
				}
				t.Logf("wrote %s", lm)
			}
		})
	}
}

// assertBoundRows fails when a Tree in the page has a source but no rows —
// the PNG would show an empty table and hide a broken binding.
func assertBoundRows(t *testing.T, root core.Widget) {
	t.Helper()
	walk(root, func(w core.Widget, _ int) {
		tr, ok := w.(*inputs.Tree)
		if !ok || tr.Source() == nil {
			return
		}
		n := 0
		tr.Source().Page("", 0, 0, func(p inputs.Page, err error) { n = len(p.Items) })
		if n == 0 {
			t.Errorf("tree %q is bound but its source served no rows", tr.ID())
		}
	})
}

// TestScreenPageCheck runs the page-level conformance checks (clipping,
// ragged-width, widget-overlap, off-grid-spacing, text-truncation,
// text-contrast, unbound-view, empty-container, touching-buttons and the
// button rules, icon-needs-label among them) on the PARSED glimmer file at the
// desktop size, then once per tab of every TabView with every Accordion
// section open. Every finding fails the test.
func TestScreenPageCheck(t *testing.T) {
	findings, err := pagecheck.CheckGlimmerFile(glimmerFile, pageW, pageH)
	if err != nil {
		t.Fatalf("the designer's reader refuses %s: %v", glimmerFile, err)
	}
	for _, f := range findings {
		t.Errorf("[%s] %s", f.Rule, f.Message)
	}
	sweepPage(t, glimmerFile, pageW, pageH, func() core.Widget { return designerPage(t, glimmerFile) })
}

// TestCompiledPageCheck runs the same rules on the COMPILED page, which holds
// the real rows instead of the designer's placeholder rows (and so sees text a
// cell truncates and fields a tab page clips).
func TestCompiledPageCheck(t *testing.T) {
	sweepPage(t, glimmerFile, pageW, pageH, newScreen)
}

// layoutRect is one widget's laid-out rectangle, in page pixels.
type layoutRect struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Depth int    `json:"depth"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
}

// writeLayoutMap writes every widget with an id (document order) as JSON.
func writeLayoutMap(path string, root core.Widget) error {
	var rects []layoutRect
	walk(root, func(w core.Widget, depth int) {
		if w.ID() == "" || !w.Base().IsVisible() {
			return
		}
		b := w.Bounds()
		typ := strings.TrimPrefix(fmt.Sprintf("%T", w), "*")
		rects = append(rects, layoutRect{w.ID(), typ, depth, b.X, b.Y, b.W, b.H})
	})
	raw, err := json.MarshalIndent(rects, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func walk(w core.Widget, fn func(core.Widget, int)) { walkDepth(w, 0, fn) }

func walkDepth(w core.Widget, d int, fn func(core.Widget, int)) {
	fn(w, d)
	for _, c := range w.Children() {
		walkDepth(c, d+1, fn)
	}
}

// TestScreenTall renders the page 1500px tall so regions that scroll at the
// desktop size are visible. Only writes when REFSCREEN_OUT is set.
func TestScreenTall(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out == "" {
		t.Skip("REFSCREEN_OUT not set")
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
	root := newScreen()
	t.Cleanup(func() { core.FireUnmount(root) })
	const tallH = 1500
	root.Measure(render.Constraints{MaxW: pageW, MaxH: tallH})
	root.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: tallH})
	surf := canvas.NewCPUSurface(pageW, tallH)
	surf.FillRect(image.Rect(0, 0, pageW, tallH), theme.Active().Tokens.Surface)
	root.Draw(surf)
	f, err := os.Create(filepath.Join(out, screenName+"-tall.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestNarrowRenders draws the page at 800px wide (no responsive swap exists in
// a glimmer file). Writes only when REFSCREEN_OUT is set.
func TestNarrowRenders(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out == "" {
		t.Skip("REFSCREEN_OUT not set")
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
	root := newScreen()
	t.Cleanup(func() { core.FireUnmount(root) })
	root.Measure(render.Constraints{MaxW: 800, MaxH: pageH})
	root.Layout(render.Rect{X: 0, Y: 0, W: 800, H: pageH})
	surf := canvas.NewCPUSurface(800, pageH)
	surf.FillRect(image.Rect(0, 0, 800, pageH), theme.Active().Tokens.Surface)
	root.Draw(surf)
	f, err := os.Create(filepath.Join(out, screenName+"-narrow.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatal(err)
	}
}

func labelOf(t *testing.T, root core.Widget, id string) *inputs.Label {
	t.Helper()
	l, ok := core.FindByID(root, id).(*inputs.Label)
	if !ok {
		t.Fatalf("no label %q", id)
	}
	return l
}

func laidOut(c *CrmRecord) {
	c.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
	c.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
}

// TestBuildStageMatchesData: the stage and probability Build declares are the
// ones the sales path starts on, so the designer view and the running page agree.
func TestBuildStageMatchesData(t *testing.T) {
	theme.SetTheme(themes.Light())
	c := NewCrmRecord()
	st := sampleStages[startStage]
	for id, want := range map[string]string{
		"crm-f-stage-value": st.Name,
		"crm-f-prob-value":  fmt.Sprintf("%d%%", st.Prob),
		"crm-hl-prob-value": fmt.Sprintf("%d%%", st.Prob),
	} {
		if got := labelOf(t, c, id).Text; got != want {
			t.Errorf("%s: Build declares %q, the active stage says %q", id, got, want)
		}
	}
	if got := c.paths().ActiveStep(); got != startStage {
		t.Errorf("sales path starts on step %d, want %d", got, startStage)
	}
}

func (c *CrmRecord) paths() *inputs.Stepper {
	return core.FindByID(c, "crm-path-stages").(*inputs.Stepper)
}

// TestMarkStageAsCompleteAdvancesThePath: the button moves the path, the stage
// and probability fields, and is retired on the last stage.
func TestMarkStageAsCompleteAdvancesThePath(t *testing.T) {
	theme.SetTheme(themes.Light())
	c := NewCrmRecord()
	laidOut(c)
	btn := core.FindByID(c, "crm-path-complete").(*inputs.Button)
	btn.TriggerClick()
	if got := c.paths().ActiveStep(); got != startStage+1 {
		t.Fatalf("after one click the path is on step %d, want %d", got, startStage+1)
	}
	if got := labelOf(t, c, "crm-f-stage-value").Text; got != "Negotiation" {
		t.Errorf("stage field = %q, want Negotiation", got)
	}
	if got := labelOf(t, c, "crm-hl-prob-value").Text; got != "80%" {
		t.Errorf("highlight probability = %q, want 80%%", got)
	}
	btn.TriggerClick()
	if !(c.paths().ActiveStep() == len(sampleStages)-1 && !btn.Enabled) {
		t.Errorf("on the last stage the button should be disabled (step %d, enabled=%v)", c.paths().ActiveStep(), btn.Enabled)
	}
	btn.TriggerClick()
	if c.paths().ActiveStep() != len(sampleStages)-1 {
		t.Errorf("the path moved past the last stage")
	}
}

// TestFollowToggles: Follow and Following alternate.
func TestFollowToggles(t *testing.T) {
	theme.SetTheme(themes.Light())
	c := NewCrmRecord()
	b := core.FindByID(c, "crm-follow").(*inputs.Button)
	b.TriggerClick()
	if b.Text != "Following" {
		t.Errorf("after one click: %q", b.Text)
	}
	b.TriggerClick()
	if b.Text != "Follow" {
		t.Errorf("after two clicks: %q", b.Text)
	}
}

func feedRows(c *CrmRecord) []*inputs.TreeNode {
	return core.FindByID(c, "crm-timeline").(*inputs.Tree).VisibleNodes()
}

// TestKindFilterNarrowsTheTimeline: choosing Calls leaves only call rows and
// the group headings that still hold one.
func TestKindFilterNarrowsTheTimeline(t *testing.T) {
	theme.SetTheme(themes.Light())
	c := NewCrmRecord()
	laidOut(c)
	all := len(feedRows(c))
	c.onKindFilter(inputs.ComboChangeEvent{Value: "Calls"})
	laidOut(c)
	rows := feedRows(c)
	if len(rows) == 0 || len(rows) >= all {
		t.Fatalf("Calls filter left %d of %d rows", len(rows), all)
	}
	for _, n := range rows {
		if n.IsSubheader {
			continue
		}
		if k, _ := n.Record["kind"].(string); k != "call" {
			t.Errorf("filtered feed holds a %q row %q", k, n.Label)
		}
	}
}

// TestSaveAddsAnActivity: Save records the composer text under November and
// empties the box; an empty box records nothing.
func TestSaveAddsAnActivity(t *testing.T) {
	theme.SetTheme(themes.Light())
	c := NewCrmRecord()
	laidOut(c)
	before := len(c.activity)
	c.saveActivity()
	if len(c.activity) != before {
		t.Fatal("Save with an empty box recorded an activity")
	}
	box := core.FindByID(c, "crm-composer-call-text").(*inputs.TextInput)
	box.SetText("Walked finance through the redlines\nthey agreed to 12.5%")
	core.FindByID(c, "crm-composer-save").(*inputs.Button).TriggerClick()
	if len(c.activity) != before+1 {
		t.Fatalf("Save left %d entries, want %d", len(c.activity), before+1)
	}
	var added activity
	for i, a := range c.activity {
		if a.ID == "h2" {
			added = c.activity[i+1]
		}
	}
	if added.Subject != "Walked finance through the redlines" || added.Kind != "call" {
		t.Errorf("new entry = %+v", added)
	}
	if box.Text() != "" {
		t.Errorf("the box still holds %q", box.Text())
	}
}

// TestRelatedClickNamesTheRecord: clicking a related record shows what was picked.
func TestRelatedClickNamesTheRecord(t *testing.T) {
	theme.SetTheme(themes.Light())
	c := NewCrmRecord()
	core.FindByID(c, "crm-left-tabs").(*inputs.TabView).Select(1)
	laidOut(c)
	peek := labelOf(t, c, "crm-related-peek")
	if peek.Base().IsVisible() {
		t.Fatal("peek line shows before any click")
	}
	tr := core.FindByID(c, "crm-related-list").(*inputs.Tree)
	n := tr.VisibleNodes()[0]
	c.peekRelated(inputs.RowActivated{Key: tr.RowKeyOf(n), Label: n.Label, Node: n})
	if !peek.Base().IsVisible() || peek.Text != "Selected: Quote Q-00418 - Draft · $184,500.00" {
		t.Errorf("peek = visible %v %q", peek.Base().IsVisible(), peek.Text)
	}
}

// TestScreenStates draws the page with the Related tab open and after the
// sales path has been advanced, so those states can be read. Writes only when
// REFSCREEN_OUT is set.
func TestScreenStates(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out == "" {
		t.Skip("REFSCREEN_OUT not set")
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
	for _, st := range []struct {
		name string
		hook func(c *CrmRecord)
	}{
		{"related", func(c *CrmRecord) {
			core.FindByID(c, "crm-left-tabs").(*inputs.TabView).Select(1)
			laidOut(c)
			tr := core.FindByID(c, "crm-related-list").(*inputs.Tree)
			n := tr.VisibleNodes()[0]
			tr.Select(n)
			c.peekRelated(inputs.RowActivated{Key: tr.RowKeyOf(n), Label: n.Label, Node: n})
		}},
		{"negotiation", func(c *CrmRecord) {
			core.FindByID(c, "crm-path-complete").(*inputs.Button).TriggerClick()
			core.FindByID(c, "crm-follow").(*inputs.Button).TriggerClick()
			c.onKindFilter(inputs.ComboChangeEvent{Value: "Emails"})
		}},
	} {
		c := NewCrmRecord()
		st.hook(c)
		c.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
		c.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
		surf := canvas.NewCPUSurface(pageW, pageH)
		surf.FillRect(image.Rect(0, 0, pageW, pageH), theme.Active().Tokens.Surface)
		c.Draw(surf)
		f, err := os.Create(filepath.Join(out, screenName+"-"+st.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, surf.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
		core.FireUnmount(c)
	}
}
