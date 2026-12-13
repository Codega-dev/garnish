package cards

import (
	"image/color"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// The Code archetype previews through one read-only editor that is built once and
// reused across archetype switches (SetSource, not a rebuild), and the card has no
// decoration control.
func TestFontCardCodeArchetypeReusesEditor(t *testing.T) {
	c := NewFontCard("fontCard")
	if c.CodePreview() != nil {
		t.Fatal("a Text card built a code editor")
	}
	c.SetArchetype(FontArchetypeCode)
	ed := c.CodePreview()
	if ed == nil || ed.Editable() {
		t.Fatalf("Code archetype editor = %v (editable=%v), want a read-only editor", ed, ed != nil && ed.Editable())
	}
	c.SetArchetype(FontArchetypeText)
	c.SetArchetype(FontArchetypeCode)
	if c.CodePreview() != ed {
		t.Error("switching back to Code rebuilt the preview editor")
	}
	if got := FontArchetypeCode.String(); got != "Code" {
		t.Errorf("archetype label = %q, want Code", got)
	}
}

// A moved type control marks the Code preview stale; the next Layout re-lays it
// out against the active theme's Code role.
func TestFontCardCodePreviewFollowsControls(t *testing.T) {
	c := NewFontCard("fontCard")
	c.SetArchetype(FontArchetypeCode)
	c.Layout(render.Rect{W: 225, H: 600})
	if c.codeStale {
		t.Fatal("stale right after layout")
	}
	c.ColorField().SetColor(color.RGBA{R: 1, G: 2, B: 3, A: 255})
	if !c.codeStale {
		t.Fatal("colour edit did not mark the preview stale")
	}
	c.Layout(render.Rect{W: 225, H: 600})
	if c.codeStale {
		t.Error("Layout did not refresh the stale preview")
	}
}

// Every archetype's specimen is declared in Build and toggled by visibility:
// switching archetypes shows exactly one stage child id, hides the rest, and
// shows the block-text controls only for Text.
func TestFontCardArchetypeSpecimenIDs(t *testing.T) {
	c := NewFontCard("fontCard")

	// Root order is designer-declared: header, usage, stage, controls.
	var rootIDs []string
	for _, ch := range c.Children() {
		rootIDs = append(rootIDs, ch.ID())
	}
	wantRoot := []string{"fc-head", "Label1", "fc-stage", "Container5", "Container6", "ColorField12"}
	if len(rootIDs) != len(wantRoot) {
		t.Fatalf("root children = %v, want %v", rootIDs, wantRoot)
	}
	for i := range wantRoot {
		if rootIDs[i] != wantRoot[i] {
			t.Fatalf("root children = %v, want %v", rootIDs, wantRoot)
		}
	}

	visibleStageChild := func() string {
		stage, _ := core.FindByID(c, "fc-stage").(*inputs.Container)
		if stage == nil {
			return "<no stage>"
		}
		for _, ch := range stage.Children() {
			if ch.Base().IsVisible() {
				return ch.ID()
			}
		}
		return "<none visible>"
	}
	blockVisible := func() bool {
		top := c.TopPaddingInput()
		bot := c.BottomPaddingInput()
		if top == nil || bot == nil {
			return false
		}
		return top.Base().IsVisible() && bot.Base().IsVisible()
	}

	cases := []struct {
		archetype FontArchetype
		stageID   string
		block     bool
	}{
		{FontArchetypeText, "style-preview", true},
		{FontArchetypeButton, "fc-preview-btn", false},
		{FontArchetypeTooltip, "fc-preview-tip", false},
		{FontArchetypeOverline, "fc-preview-overline", false},
		{FontArchetypePlaceholder, "fc-preview-input", false},
		{FontArchetypeCode, "fc-preview-code", false},
	}
	for _, tc := range cases {
		c.SetArchetype(tc.archetype)
		if got := visibleStageChild(); got != tc.stageID {
			t.Errorf("%s: visible stage child = %q, want %q", tc.archetype, got, tc.stageID)
		}
		if got := blockVisible(); got != tc.block {
			t.Errorf("%s: block controls visible = %v, want %v", tc.archetype, got, tc.block)
		}
		if pill, _ := core.FindByID(c, "fc-arch").(*inputs.Label); pill == nil || pill.Text != tc.archetype.String() {
			t.Errorf("%s: arch pill = %v, want %q", tc.archetype, pill, tc.archetype.String())
		}
	}

	// A host-stamped custom preview shows through the custom host alone.
	custom := inputs.NewLabel("custom-specimen", "custom")
	c.SetPreview(custom)
	if got := visibleStageChild(); got != "fc-custom-host" {
		t.Errorf("custom preview: visible stage child = %q, want fc-custom-host", got)
	}
	host, _ := core.FindByID(c, "fc-custom-host").(*inputs.Container)
	if host == nil || !host.Base().IsVisible() {
		t.Fatal("custom preview: custom host missing or hidden")
	}
	if found := core.FindByID(c, "custom-specimen"); found == nil {
		t.Error("custom preview: stamped widget not under the card")
	}
	// Leaving the custom preview for an archetype drops its binding.
	c.SetArchetype(FontArchetypeText)
	if got := visibleStageChild(); got != "style-preview" {
		t.Errorf("after custom: visible stage child = %q, want style-preview", got)
	}
}

// Build alone declares the card's constant configuration, so the designer
// sees it: no NewFontCard styling runs here.
func TestFontCardBuildDeclaresConstantConfiguration(t *testing.T) {
	c := &FontCard{BaseWidget: core.NewBaseWidget("fontCard")}
	c.Build()

	label := func(id string) *inputs.Label {
		t.Helper()
		l, _ := core.FindByID(c, id).(*inputs.Label)
		if l == nil {
			t.Fatalf("%s: label missing from Build", id)
		}
		return l
	}

	for id, want := range map[string]theme.UITextStyleVariant{
		"Label1":              theme.UITextStyleLabel,
		"fc-arch":             theme.UITextStyleCaption,
		"fc-size-badge":       theme.UITextStyleCaption,
		"fc-preview-overline": theme.UITextStyleOverline,
	} {
		if got := label(id).Typography; got != want {
			t.Errorf("%s: Typography = %v, want %v", id, got, want)
		}
	}

	sample := label("style-preview")
	if !sample.Wrap {
		t.Error("style-preview: Wrap = false, want true")
	}
	const wantText = "Body text carries the main content of a panel, sized to stay comfortable at reading distance."
	if sample.Text != wantText {
		t.Errorf("style-preview: text = %q, want %q", sample.Text, wantText)
	}

	tk := theme.Active().Tokens
	for _, tc := range []struct {
		id    string
		token theme.ColorToken
		want  color.RGBA
	}{
		{"fc-preview-tip-text", "InverseOnSurface", tk.InverseOnSurface},
		{"fc-preview-input-text", "Outline", tk.Outline},
	} {
		l := label(tc.id)
		if got := l.TextColor.Token; got != tc.token {
			t.Errorf("%s: TextColor token = %q, want %q", tc.id, got, tc.token)
		}
		if got := l.ResolvedTextColor(); got != tc.want {
			t.Errorf("%s: painted colour = %v, want %v", tc.id, got, tc.want)
		}
	}

	ed, _ := core.FindByID(c, "fc-preview-code").(*editors.Editor)
	if ed == nil {
		t.Fatal("fc-preview-code: editor missing from Build")
	}
	if ed.Editable() {
		t.Error("fc-preview-code: editable, want read-only")
	}
	if got := ed.Variant(); got != theme.EditorPage {
		t.Errorf("fc-preview-code: variant = %v, want EditorPage", got)
	}
}

// A fresh card previews Build's default sentence; a host's specimen text
// replaces it and survives an archetype round trip.
func TestFontCardTextSpecimenDefaultAndOverride(t *testing.T) {
	c := NewFontCard("fontCard")
	const wantDefault = "Body text carries the main content of a panel, sized to stay comfortable at reading distance."
	if got := c.PreviewLabel().Text; got != wantDefault {
		t.Errorf("fresh card preview = %q, want %q", got, wantDefault)
	}
	c.SetSpecimenText("x")
	c.SetArchetype(FontArchetypeCode)
	c.SetArchetype(FontArchetypeText)
	if got := c.PreviewLabel().Text; got != "x" {
		t.Errorf("after Code -> Text: preview = %q, want %q", got, "x")
	}
}

// An archetype switch after a stamped custom preview hides the custom host and
// shows the archetype's specimen alone.
func TestFontCardSetArchetypeDropsCustomPreview(t *testing.T) {
	c := NewFontCard("fontCard")
	c.SetPreview(inputs.NewLabel("custom-specimen", "custom"))
	c.SetArchetype(FontArchetypeButton)

	host, _ := core.FindByID(c, "fc-custom-host").(*inputs.Container)
	if host == nil {
		t.Fatal("fc-custom-host missing from card")
	}
	if host.Base().IsVisible() {
		t.Error("fc-custom-host still visible after SetArchetype")
	}
	stage, _ := core.FindByID(c, "fc-stage").(*inputs.Container)
	if stage == nil {
		t.Fatal("fc-stage missing from card")
	}
	var visible []string
	for _, ch := range stage.Children() {
		if ch.Base().IsVisible() {
			visible = append(visible, ch.ID())
		}
	}
	if len(visible) != 1 || visible[0] != "fc-preview-btn" {
		t.Errorf("visible stage children = %v, want [fc-preview-btn]", visible)
	}
}

func TestFontCardColorFieldLabeled(t *testing.T) {
	c := NewFontCard("fc")
	cf := c.ColorField()
	if cf == nil {
		t.Fatal("ColorField() is nil")
	}
	if got := cf.Label(); got != "Color" {
		t.Errorf("ColorField().Label() = %q, want %q", got, "Color")
	}
}
