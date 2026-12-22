package cards

import (
	"fmt"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// FontArchetype selects which specimen a FontCard previews and which controls it
// exposes — the structural half of a card's "variant". Text is the running-text
// specimen (and the only archetype that carries Top/Bottom/Leading controls);
// the others each preview a self-contained widget that owns its own layout, so a
// card in those archetypes drops the block-text controls. Code previews its role
// through a read-only Page editor, because the editor reads the Code role for
// every inline span and fenced block.
//
// The archetypes mirror the font-cards mock: Text, Button, Tooltip, Overline,
// Placeholder, plus Code. SetArchetype reshapes a card between them; the Theme page (piece
// 4) reaches them as named catalog variants of FontCard.
type FontArchetype int

const (
	FontArchetypeText        FontArchetype = iota // running text (default)
	FontArchetypeButton                           // a filled Button label
	FontArchetypeTooltip                          // an inverse-surface tooltip chip
	FontArchetypeOverline                         // a tiny uppercase eyebrow label
	FontArchetypePlaceholder                      // muted prompt text inside an input frame
	FontArchetypeCode                             // a read-only editor showing an inline span and a fenced block
	fontArchetypeCount
)

// String is the label shown in the card's archetype pill.
func (a FontArchetype) String() string {
	switch a {
	case FontArchetypeButton:
		return "Button"
	case FontArchetypeTooltip:
		return "Tooltip"
	case FontArchetypeOverline:
		return "Overline"
	case FontArchetypePlaceholder:
		return "Placeholder"
	case FontArchetypeCode:
		return "Code"
	default:
		return "Text"
	}
}

// isText reports whether the archetype carries block-text controls (padding,
// leading) — only the Text archetype does.
func (a FontArchetype) isText() bool { return a == FontArchetypeText }

// FontCard is the compact per-role type specimen the Theme page edits — one card
// per type-scale role. It matches the font-cards mock: a Soft-cornered surface
// with a header (role name · archetype pill · size badge), a one-line usage
// explanation, a preview stage whose specimen follows the card's FontArchetype,
// and a compact control block (size / weight always; top / bottom / leading /
// leading for the Text archetype; font + colour). SetArchetype reshapes the
// card between archetypes.
//
// FontCard is a project widget — an opaque atom whose internal child IDs are not
// addressable from a parent canvas (see projectwidgets.RegisterAll). A host
// reaches each instance's controls through the accessor methods below, which
// resolve by ID within that card's own subtree, so many cards sharing the same
// internal IDs never collide.
type FontCard struct {
	*core.BaseWidget

	archetype FontArchetype

	// Cached child references, resolved once in NewFontCard. Nil-safe: a host
	// tolerates a missing control (the accessors already degrade to nil).
	headName   *inputs.Label
	archPill   *inputs.Label
	sizeBadge  *inputs.Label
	usage      *inputs.Label
	stage      *inputs.Container
	preview    *inputs.Label      // the live-driven text specimen (Build's style-preview)
	colorField *inputs.ColorField // cached — it stays in the root control block

	// customHost is the stage's empty slot for SetPreview's stamped widget. Hidden
	// until a host stamps a custom preview through it.
	customHost *inputs.Container

	// specimenLabel is the current specimen's drivable text label — style-preview
	// for Text (already wired by Build), or a swapped specimen's inner label
	// (the Button's caption, the tooltip text, …), which SetArchetype wires to the
	// size / weight / family controls so the preview tracks live edits.
	specimenLabel *inputs.Label

	// codeEditor is the Code archetype's read-only preview, declared in Build and
	// reused across archetype switches. It reads the Code role from the active theme, so
	// codeStale marks that a type control moved and Layout must re-lay it out.
	codeEditor *editors.Editor
	codeStale  bool

	// specimenText is the Text-archetype sample the card previews; a host sets it
	// per role (SetSpecimenText) so each role shows representative text. Empty
	// falls back to a generic body sentence.
	specimenText string
}

// FontCardMaxW is a FontCard's maximum width (75% of the original 300) and the
// width its radius derives from. Groups that sit beside the cards, such as the
// Theme page's editor-colours group, take the same width so the column stays even.
const FontCardMaxW = 225

// NewFontCard constructs a FontCard with the host-given root id: runs Build()
// to install the designer-defined controls, then applies the mock's token
// styling — a token-styled surface, a header row, a preview stage, and the
// compact control block — and establishes the default Text archetype. The host
// (a page, a shot table) gives each card its own id; ids inside the card stay
// card-scoped. Build declares the full tree in final order
// (header, usage, stage with every specimen, controls), so this wires and styles
// without child-list mutations.
func NewFontCard(id string) *FontCard {
	fontCard := &FontCard{BaseWidget: core.NewBaseWidget(id)}
	fontCard.Build()
	// The family list lives here because the designer cannot model FontPicker
	// options in Build() — a SetOptions call there would not round-trip.
	fontCard.FamilyPicker().SetOptions([]string{"Geist", "Roboto Serif", "Geist Mono", "Roboto Flex", "Montserrat", "Roboto Slab", "Roboto Mono", "Oswald", "Playfair Display", "Crimson Pro", "Dancing Script", "Caveat"})
	tk := theme.Active().Tokens

	// The card is a Soft-cornered SurfaceLow panel with a hairline
	// OutlineVariant edge — the same "card behind its content" treatment the
	// sibling ColorRamp uses.
	surf, edge := tk.SurfaceLow, tk.OutlineVariant
	fontCard.SetStyle(&render.Style{
		BackgroundColor: &surf,
		BorderColor:     &edge,
		BorderWidth:     1,
		BorderRadius:    theme.ShapeRadius(fontCard.Shape(), FontCardMaxW, 360),
	})
	// A plain BaseWidget root does not inset children by Style.Padding, so the
	// layout's InnerPadding is what actually pads the card.
	p := tk.Space(3)
	if vl, ok := fontCard.LayoutEngine().(*layout.VerticalLayout); ok {
		vl.Spacing = tk.Space(2)
		vl.InnerPadding = render.Box{Left: p, Top: p, Right: p, Bottom: p}
	}
	// Auto-size to content: short for a Button/Tooltip role, taller for a wrapped
	// body specimen. Keep 300 only as a maximum so a card never overflows its
	// panel (Min/Max are cleared directly — SetFixedSize only sets pins).
	fontCard.Hints.Min.H = 0
	fontCard.Hints.Max.H = 0
	fontCard.Hints.Min.W = 0
	fontCard.Hints.Max.W = FontCardMaxW

	// Resolve the Build-declared pieces we keep.
	fontCard.usage, _ = core.FindByID(fontCard, "Label1").(*inputs.Label)
	fontCard.preview, _ = core.FindByID(fontCard, "style-preview").(*inputs.Label)
	fontCard.colorField, _ = core.FindByID(fontCard, "ColorField12").(*inputs.ColorField)
	fontCard.headName, _ = core.FindByID(fontCard, "role-name").(*inputs.Label)
	fontCard.archPill, _ = core.FindByID(fontCard, "fc-arch").(*inputs.Label)
	fontCard.sizeBadge, _ = core.FindByID(fontCard, "fc-size-badge").(*inputs.Label)
	fontCard.stage, _ = core.FindByID(fontCard, "fc-stage").(*inputs.Container)
	fontCard.customHost, _ = core.FindByID(fontCard, "fc-custom-host").(*inputs.Container)
	// codeEditor stays nil until the card first takes the Code archetype
	// (TestFontCardCodeArchetypeReusesEditor pins the lazy reuse contract):
	// the Build-declared editor is styled below via a local, cached on show.

	// The usage line reads as quiet chrome under the header; its wrap and
	// text role are declared in Build.
	if fontCard.usage != nil {
		usageFg := tk.OnSurfaceVariant
		fontCard.usage.SetStyle(&render.Style{TextColor: &usageFg})
	}

	// Header: role name (bold, fills the row) · archetype pill · size badge.
	if fontCard.headName != nil {
		nameFg := tk.OnSurface
		fontCard.headName.SetStyle(&render.Style{TextColor: &nameFg})
		fontCard.headName.SetFontWeight(600) // conformance:ignore wire-config -- the weight has no text style, so raw-type owns it through rawTypeBacklog; Build cannot hold this call without a blocking raw-type finding
		fontCard.headName.Hints.StretchH = 1 // eat the slack so pill + badge sit right
	}
	if fontCard.archPill != nil {
		styleOutlinedPill(fontCard.archPill, tk)
	}
	if fontCard.sizeBadge != nil {
		styleFilledBadge(fontCard.sizeBadge, tk)
	}
	if head, _ := core.FindByID(fontCard, "fc-head").(*inputs.Container); head != nil {
		if hl, ok := head.LayoutEngine().(*layout.HorizontalLayout); ok {
			hl.CrossAlign = core.AlignCenter
		}
	}

	// Stage: a recessed well the specimen sits in.
	if fontCard.stage != nil {
		// A step of recession from the card (SurfaceLow) — but only one step
		// (Surface, not High), so the Mark highlight and Placeholder input
		// frame keep enough contrast to read against the well. An Outline edge frames
		// the specimen.
		stageFill, stageEdge := tk.Surface, tk.Outline
		fontCard.stage.SetStyle(&render.Style{
			BackgroundColor: &stageFill,
			BorderColor:     &stageEdge,
			BorderWidth:     1,
			Padding: render.Box{
				Left: tk.Space(2), Right: tk.Space(2),
				Top: tk.Space(2), Bottom: tk.Space(2),
			},
		})
	}

	// Chrome text roles: Build declares which role each of the four chrome
	// labels reads from the active theme. The weight overrides are seeded here,
	// and re-seeded on every theme change (a seeded TextAttr would otherwise pin
	// the old size after a base change).
	fontCard.styleChromeRoles()
	fontCard.AddUnmountCancel(theme.SubscribeThemeChange(fontCard.restyleChromeRoles))

	// Specimen styling: Build declares the structure, tokens land here.
	fontCard.styleSpecimens(tk)

	// The Build-declared Code editor stays empty until the card first takes the
	// Code archetype (TestFontCardCodeArchetypeReusesEditor pins the lazy reuse
	// contract): content lands on first show, so Text cards never parse Markdown.

	// Give the family picker the same floating label + small trigger the other
	// controls use (Build leaves it bare).
	if fp := fontCard.FamilyPicker(); fp != nil {
		fp.SetLabel("Font")
		fp.Trigger().SetSize(theme.TextInputSizeSmall)
	}

	// The colour field keeps its own full-width row at the root: glimmer's
	// editable colour field is wider than the mock's compact swatch, so pairing
	// it with another control overflows the card and clips the hex.
	if fontCard.colorField != nil {
		fontCard.colorField.Hints.StretchH = 1
	}

	// Establish the default archetype (also seeds the stage). Build declares
	// the custom host hidden and nothing is stamped yet, so there is no custom
	// preview to tear down.
	fontCard.applyArchetype(FontArchetypeText)
	return fontCard
}

// styleSpecimens applies token styling to the Build-declared preview specimens.
// Structure and constant configuration (including the tooltip and placeholder
// text tokens) live in font_card.glimmer.go; only the paint Build cannot hold
// lands here.
func (fc *FontCard) styleSpecimens(tk theme.Tokens) {
	if tip, _ := core.FindByID(fc, "fc-preview-tip").(*inputs.Container); tip != nil {
		bg := tk.InverseSurface
		tip.SetStyle(&render.Style{
			BackgroundColor: &bg,
			Padding: render.Box{
				Left: tk.Space(2), Right: tk.Space(2),
				Top: tk.Space(1), Bottom: tk.Space(1),
			},
		})
	}
	if l, _ := core.FindByID(fc, "fc-preview-overline").(*inputs.Label); l != nil {
		fg := tk.OnSurfaceVariant
		// Horizontal padding slack: the sans face has no real 600 weight, so it
		// faux-bolds at paint time — wider than the measured width, which clips
		// the last glyph without a little breathing room. Build declares its
		// Overline role; the weight lands in styleChromeRoles.
		l.SetStyle(&render.Style{TextColor: &fg, Padding: render.Box{Left: tk.Space(1), Right: tk.Space(1)}})
	}
	if box, _ := core.FindByID(fc, "fc-preview-input").(*inputs.Container); box != nil {
		fill, edge := tk.SurfaceDim, tk.Outline
		box.SetStyle(&render.Style{
			BackgroundColor: &fill,
			BorderColor:     &edge,
			BorderWidth:     1,
			Padding: render.Box{
				Left: tk.Space(2), Right: tk.Space(2),
				Top: tk.Space(1.5), Bottom: tk.Space(1.5),
			},
		})
	}
	if lbl, _ := core.FindByID(fc, "fc-preview-input-text").(*inputs.Label); lbl != nil {
		lbl.Hints.StretchH = 1
	}
}

// Archetype reports the archetype the card currently previews.
func (fc *FontCard) Archetype() FontArchetype { return fc.archetype }

// SetArchetype reshapes a card at runtime to archetype a. A custom stamped
// preview (SetPreview) never survives it: the custom host's binding is dropped
// and the host hidden before applyArchetype shows the archetype's specimen.
// Safe to call more than once. This teardown is runtime-only; NewFontCard calls
// applyArchetype directly, because Build already declares the host hidden.
func (fc *FontCard) SetArchetype(a FontArchetype) {
	// A custom stamped preview never survives an archetype switch: drop its
	// binding and hide its host before showing the archetype's specimen.
	if fc.customHost != nil {
		fc.customHost.SetSource(nil, nil)
		fc.customHost.SetVisible(false)
	}
	fc.applyArchetype(a)
}

// applyArchetype shows archetype a's preview specimen and shows the block-text
// controls (Top/Bottom padding) only for the Text archetype, hiding them for
// the other specimens, which own their own layout. It never touches the custom
// host, so it is safe at construction; a runtime caller goes through
// SetArchetype, which tears a custom preview down first.
//
// Every specimen is declared in Build; this only toggles visibility, so the
// designer-owned tree never changes at runtime.
func (fc *FontCard) applyArchetype(a FontArchetype) {
	fc.archetype = a
	if fc.archPill != nil {
		fc.archPill.SetText(a.String())
	}

	fc.showSpecimen(a)

	// Preview specimen alignment: Button / Tooltip / Overline / Placeholder read
	// as centred chips; running Text fills the well from the left.
	if fc.stage != nil {
		if sl, ok := fc.stage.LayoutEngine().(*layout.VerticalLayout); ok {
			if a == FontArchetypeText {
				sl.CrossAlign = core.AlignStart
			} else {
				sl.CrossAlign = core.AlignCenter
			}
		}
	}

	// A swapped specimen (Button caption, tooltip text, …) is a fresh label; wire
	// it to the type controls so it tracks live edits. Text's specimen is
	// style-preview, which Build already wires — re-wiring would double-fire.
	if !a.isText() {
		fc.wireSpecimen(fc.specimenLabel)
	}

	// Block-text controls belong to Text only. Hidden (not removed) for other
	// archetypes — a hidden child takes no space and no gap.
	showBlock := a.isText()
	if in := fc.TopPaddingInput(); in != nil {
		in.SetVisible(showBlock)
	}
	if in := fc.BottomPaddingInput(); in != nil {
		in.SetVisible(showBlock)
	}
}

// showSpecimen hides every Build-declared specimen and shows the one for
// archetype a, recording its drivable label. The Code specimen is the shared
// read-only editor (its source refreshes when shown); every other specimen is a
// static Build child.
//
// No child-list mutation: visibility only.
func (fc *FontCard) showSpecimen(a FontArchetype) {
	for _, id := range []string{
		"style-preview", "fc-preview-btn", "fc-preview-tip",
		"fc-preview-overline", "fc-preview-input", "fc-preview-code",
	} {
		if w := core.FindByID(fc, id); w != nil {
			w.Base().SetVisible(false)
		}
	}
	setVisible := func(id string) {
		if w := core.FindByID(fc, id); w != nil {
			w.Base().SetVisible(true)
		}
	}
	switch a {
	case FontArchetypeButton:
		setVisible("fc-preview-btn")
		if btn, _ := core.FindByID(fc, "fc-preview-btn").(*inputs.Button); btn != nil && btn.Label != nil {
			fc.specimenLabel = btn.Label
		}
	case FontArchetypeTooltip:
		setVisible("fc-preview-tip")
		if lbl, _ := core.FindByID(fc, "fc-preview-tip-text").(*inputs.Label); lbl != nil {
			fc.specimenLabel = lbl
		}
	case FontArchetypeOverline:
		setVisible("fc-preview-overline")
		if l, _ := core.FindByID(fc, "fc-preview-overline").(*inputs.Label); l != nil {
			fc.specimenLabel = l
		}
	case FontArchetypePlaceholder:
		setVisible("fc-preview-input")
		if lbl, _ := core.FindByID(fc, "fc-preview-input-text").(*inputs.Label); lbl != nil {
			fc.specimenLabel = lbl
		}
	case FontArchetypeCode:
		setVisible("fc-preview-code")
		fc.codePreview()
	default: // Text
		setVisible("style-preview")
		if fc.preview != nil {
			if fc.specimenText != "" {
				fc.preview.SetText(fc.specimenText)
			}
			fc.specimenLabel = fc.preview
		}
	}
}

// wireSpecimen seeds a swapped specimen's label from the card's current type
// controls (only when they carry a real value, so a freshly-constructed card's
// unset 0 doesn't zero the specimen's built-in default) and subscribes it to
// later edits, so the preview tracks size / weight / family live — the same
// behaviour the Text specimen gets from Build's wiring.
func (fc *FontCard) wireSpecimen(lbl *inputs.Label) {
	if lbl == nil {
		return
	}
	if rem := fc.SizeRemInput(); rem != nil {
		if v := rem.Value(); v > 0 {
			lbl.SetFontSizeRem(v)
		}
		rem.SubscribeChanged(func(v float64) { lbl.SetFontSizeRem(v) })
	}
	if wt := fc.WeightInput(); wt != nil {
		if v := wt.Value(); v > 0 {
			lbl.SetFontWeight(v)
		}
		wt.SubscribeChanged(func(v float64) { lbl.SetFontWeight(v) })
	}
	if fp := fc.FamilyPicker(); fp != nil {
		fp.SubscribeChanged(func(name string) { lbl.SetFontFamily(name) })
	}
}

// codePreviewSource is what the Code archetype's editor shows: one inline span
// and one short fenced block, the two places the editor reads the Code role.
const codePreviewSource = "Call `fmt.Println(x)` to print.\n\n```go\nfunc add(a, b int) int {\n\treturn a + b\n}\n```"

// codePreview returns the Code archetype's specimen: the Build-declared editor
// (declared read-only Page there), given its Markdown flavor and content on
// first show and reused across archetype switches, its source reset (SetSource) rather than the
// editor rebuilt.
func (fc *FontCard) codePreview() core.Widget {
	if fc.codeEditor == nil {
		if ed, _ := core.FindByID(fc, "fc-preview-code").(*editors.Editor); ed != nil {
			ed.SetFlavor(editors.MarkdownFlavor{}) // conformance:ignore wire-config -- Flavor is not a catalog field and font_card.glimmer.go has no round-trip drop budget
			ed.SetSource(codePreviewSource)
			ed.Hints.StretchH = 1
			ed.SetFixedSize(0, theme.Active().Tokens.Space(30))
			fc.codeEditor = ed
		}
	} else {
		fc.refreshCodePreview()
	}
	return fc.codeEditor
}

// refreshCodePreview re-lays the preview editor out against the active theme's
// Code role, which its cached layout would otherwise keep showing stale.
func (fc *FontCard) refreshCodePreview() {
	fc.codeStale = false
	if fc.codeEditor != nil {
		fc.codeEditor.SetSource(codePreviewSource)
	}
}

// markCodeStale records that a type control (family, weight, size or colour)
// moved, so the next Layout re-lays the Code preview out. Build connects it as
// a wire on each of those controls' Changed signals.
func (fc *FontCard) markCodeStale() { fc.codeStale = true }

// CodePreview returns the Code archetype's read-only editor, or nil until the
// card has taken that archetype.
func (fc *FontCard) CodePreview() *editors.Editor { return fc.codeEditor }

// Layout refreshes the Code preview first when a type control has moved since it
// was last laid out, so the preview follows the card's live font, size, weight
// and colour.
func (fc *FontCard) Layout(r render.Rect) {
	if fc.codeStale && fc.archetype == FontArchetypeCode {
		fc.refreshCodePreview()
	}
	fc.BaseWidget.Layout(r)
}

// styleChromeRoles lands the type Build cannot hold on the chrome labels: the
// archetype pill and size badge weight overrides, and the overline preview's
// through styleOverlineRole. Build declares every label's text role (the usage
// line Label, the overline preview Overline, the pill and badge Caption), so
// the role is in place before each weight override and the weight seeds from
// the role's size. It runs once at construction, on labels with no TextAttr to
// clear; a theme change goes through restyleChromeRoles.
func (fc *FontCard) styleChromeRoles() {
	if l, _ := core.FindByID(fc, "fc-preview-overline").(*inputs.Label); l != nil {
		fc.styleOverlineRole(l)
	}
	if fc.archPill != nil {
		fc.archPill.SetFontWeight(600) // conformance:ignore wire-config -- the weight has no text style, so raw-type owns it through rawTypeBacklog; Build cannot hold this call without a blocking raw-type finding
	}
	if fc.sizeBadge != nil {
		fc.sizeBadge.SetFontWeight(500) // conformance:ignore wire-config -- the weight has no text style, so raw-type owns it through rawTypeBacklog; Build cannot hold this call without a blocking raw-type finding
	}
}

// restyleChromeRoles is the theme-change handler. A label's explicit TextAttr
// pins its size, so it clears TextAttr on the usage line, pill and badge (their
// Build-declared Typography persists and resolves against the new theme) and
// then calls styleChromeRoles to re-seed the weight overrides. The overline's
// TextAttr is reset by styleOverlineRole, which must read it first.
func (fc *FontCard) restyleChromeRoles() {
	for _, l := range []*inputs.Label{fc.usage, fc.archPill, fc.sizeBadge} {
		if l != nil {
			l.TextAttr = nil
		}
	}
	fc.styleChromeRoles()
}

// styleOverlineRole puts the overline preview back on its Build-declared role
// (by dropping any explicit TextAttr; Typography persists) and then, when
// the overline label is the card's active specimen, re-applies the specimen's
// current size, weight and family on top of the role — otherwise the role
// re-application on a theme change would clobber the Overline specimen's
// user-driven type, which the specimen controls own. The family is captured
// before the role clears TextAttr; it lives nowhere else (the picker embeds a
// ComboBox, whose Selection is an index, not a family name).
func (fc *FontCard) styleOverlineRole(l *inputs.Label) {
	family := ""
	if l.TextAttr != nil {
		family = l.TextAttr.FontFamily
	}
	l.TextAttr = nil
	l.SetFontWeight(600)
	if l != fc.specimenLabel {
		return
	}
	if in := fc.SizeRemInput(); in != nil {
		if v := in.Value(); v > 0 {
			l.SetFontSizeRem(v)
		}
	}
	if in := fc.WeightInput(); in != nil {
		if v := in.Value(); v > 0 {
			l.SetFontWeight(v)
		}
	}
	if family != "" {
		l.SetFontFamily(family)
	}
}

// styleOutlinedPill renders l as the quiet outlined archetype pill.
func styleOutlinedPill(l *inputs.Label, tk theme.Tokens) {
	// Intrinsic pill: pin the family on the widget so the radius below
	// resolves from l.Shape() — overridable, and a related surface can
	// match it — instead of hard-coding render.Pill at the draw site.
	l.SetShape(render.Pill)
	fg, edge := tk.OnSurfaceVariant, tk.OutlineVariant
	l.SetStyle(&render.Style{
		TextColor:    &fg,
		BorderColor:  &edge,
		BorderWidth:  1,
		BorderRadius: theme.ShapeRadius(l.Shape(), 48, 18),
		Padding:      render.Box{Left: tk.Space(1), Right: tk.Space(1), Top: tk.Space(0.5), Bottom: tk.Space(0.5)},
	})
}

// styleFilledBadge renders l as the filled size badge (e.g. "1.12rem").
func styleFilledBadge(l *inputs.Label, tk theme.Tokens) {
	// Intrinsic pill, as above: the badge owns its shape family.
	l.SetShape(render.Pill)
	bg, fg := tk.SurfaceHighest, tk.OnSurfaceVariant
	l.SetStyle(&render.Style{
		BackgroundColor: &bg,
		TextColor:       &fg,
		BorderRadius:    theme.ShapeRadius(l.Shape(), 56, 18),
		Padding:         render.Box{Left: tk.Space(1), Right: tk.Space(1), Top: tk.Space(0.5), Bottom: tk.Space(0.5)},
	})
}

// The accessors below resolve controls by the IDs Build() assigns them. If a
// control is renamed or dropped, the matching accessor returns nil and the host
// degrades gracefully. Keep these in sync with Build().
const (
	fcSizeRemID   = "NumberInput7"  // "rem"
	fcWeightID    = "font-weight"   // "Weight"
	fcTopPadID    = "NumberInput8"  // "Top Padding"
	fcBottomPadID = "NumberInput10" // "Bottom Padding"
	fcFamilyID    = "FontPicker11"
	fcColorID     = "ColorField12"
)

// FamilyPicker returns the font-family selector, or nil if absent.
func (fc *FontCard) FamilyPicker() *inputs.FontPicker {
	w, _ := core.FindByID(fc, fcFamilyID).(*inputs.FontPicker)
	return w
}

// SizeRemInput returns the rem (font-size) input, or nil if absent.
func (fc *FontCard) SizeRemInput() *inputs.NumberInput {
	w, _ := core.FindByID(fc, fcSizeRemID).(*inputs.NumberInput)
	return w
}

// WeightInput returns the font-weight input, or nil if absent.
func (fc *FontCard) WeightInput() *inputs.NumberInput {
	w, _ := core.FindByID(fc, fcWeightID).(*inputs.NumberInput)
	return w
}

// TopPaddingInput returns the top-padding input, or nil if absent.
func (fc *FontCard) TopPaddingInput() *inputs.NumberInput {
	w, _ := core.FindByID(fc, fcTopPadID).(*inputs.NumberInput)
	return w
}

// BottomPaddingInput returns the bottom-padding input, or nil if absent.
func (fc *FontCard) BottomPaddingInput() *inputs.NumberInput {
	w, _ := core.FindByID(fc, fcBottomPadID).(*inputs.NumberInput)
	return w
}

// ColorField returns the text-color input, or nil if absent.
func (fc *FontCard) ColorField() *inputs.ColorField {
	w, _ := core.FindByID(fc, fcColorID).(*inputs.ColorField)
	return w
}

// TitleLabel returns the header's role-name label (the one SetRoleName updates).
func (fc *FontCard) TitleLabel() *inputs.Label { return fc.headName }

// PreviewLabel returns the live-preview text specimen the card's controls drive.
func (fc *FontCard) PreviewLabel() *inputs.Label { return fc.preview }

// SampleTop returns the usage label — the "when to use this role" line under the
// header. Nil if absent.
func (fc *FontCard) SampleTop() *inputs.Label { return fc.usage }

// SampleLabels returns the specimen labels a host may restyle together (the usage
// line, the header name, and the text preview). Missing labels are skipped.
func (fc *FontCard) SampleLabels() []*inputs.Label {
	out := make([]*inputs.Label, 0, 3)
	for _, l := range []*inputs.Label{fc.usage, fc.headName, fc.preview} {
		if l != nil {
			out = append(out, l)
		}
	}
	return out
}

// fontCardSingleSource is the synchronous one-row source behind SetPreview's
// stamped custom host: it pages its single key at once, so a bound host
// populates during layout with no pump.
type fontCardSingleSource struct {
	key     data.Key
	changes core.Publisher[data.Change[data.Row]]
}

// Changes is the broadcast point the binding subscribes to.
func (s *fontCardSingleSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the single row and invokes done synchronously.
func (s *fontCardSingleSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	if offset > 0 {
		done(data.Page[data.Row]{Items: nil, Total: 1}, nil)
		return
	}
	done(data.Page[data.Row]{Items: []data.Row{{Key: s.key}}, Total: 1}, nil)
}

// SetPreview stamps a host-supplied widget into the stage's custom host — a real
// Button, a placeholder frame, anything a host renders in place of the text
// specimen — without child-list mutations in this file (the binding owns the
// host's children). The card's control wiring still targets the displaced preview
// label, so a host driving the replacement should wire it from the controls
// itself. Returns the displaced preview label (nil if the stage is absent).
//
// Runtime-only: it shows one instance's custom specimen, never font_card.glimmer.go.
func (fc *FontCard) SetPreview(w core.Widget) *inputs.Label {
	old := fc.preview
	if fc.stage == nil || w == nil {
		return old
	}
	for _, id := range []string{
		"style-preview", "fc-preview-btn", "fc-preview-tip",
		"fc-preview-overline", "fc-preview-input", "fc-preview-code",
	} {
		if child := core.FindByID(fc, id); child != nil {
			child.Base().SetVisible(false)
		}
	}
	host := fc.customHost
	if host == nil {
		host, _ = core.FindByID(fc, "fc-custom-host").(*inputs.Container)
	}
	if host == nil {
		return old
	}
	fc.customHost = host
	host.SetSource(nil, nil)
	ww := w
	src := &fontCardSingleSource{key: data.Key("custom")}
	host.SetSource(src, func() (core.Widget, func(data.Row)) {
		return ww, nil
	})
	host.SetVisible(true)
	return old
}

// SetRoleName sets the header's role-name label. No-op if the label is absent.
func (fc *FontCard) SetRoleName(name string) {
	if fc.headName != nil {
		fc.headName.SetText(name)
	}
}

// SetSpecimenText sets the Text-archetype sample the card previews, so each role
// shows representative text instead of a shared placeholder. No-op for a
// non-Text archetype (its specimen is the archetype's own widget). Empty is
// ignored so a caller can leave a role on the generic default.
func (fc *FontCard) SetSpecimenText(s string) {
	if s == "" {
		return
	}
	fc.specimenText = s
	if fc.archetype.isText() && fc.preview != nil {
		fc.preview.SetText(s)
	}
}

// SetSizeBadge sets the header's size badge (e.g. "1.12rem"). A host wires this
// from the size control so the badge tracks live edits.
func (fc *FontCard) SetSizeBadge(rem float64) {
	if fc.sizeBadge != nil {
		fc.sizeBadge.SetText(fmt.Sprintf("%.2frem", rem))
	}
}
