package pages

import (
	"fmt"
	"image/color"
	"strconv"

	"example.com/garnish/app/fontstore"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// This file holds the data tables that back the Theme page: the color-role
// specs (the ColorField tiles) and the advanced integer- and text style-token
// fields. The widgets themselves are declared in theme_page.glimmer.go (so the
// designer can arrange them) and seeded / subscribed by id in theme_page.go.

// colorRole is one editable color token backing the pre-built scheme tiles in
// theme_page.glimmer.go: a stable key (matching the "theme-cp-<key>" ColorPair
// tile ids there), the display label, read/write accessors against the logical
// Tokens, and fg — the contrasting "on" color the tile draws its label in.
type colorRole struct {
	key   string
	label string
	desc  string // one-line explanation of the role's intended use (tooltip)
	get   func(theme.Tokens) color.RGBA
	set   func(*theme.Tokens, color.RGBA)
	fg    func(theme.Tokens) color.RGBA
}

// colorRoles returns the unpaired color roles — those with no "on" partner —
// each shown as a single-colour ColorPair tile (base only, no On swatch). Keys
// are the role name with spaces removed; theme_page.glimmer.go declares a
// "theme-cp-<key>" ColorPair per role and ThemePage seeds/subscribes each by
// key. Paired roles (base + "on") are handled separately by colorPairs().
func colorRoles() []colorRole {
	// No single tiles remain: every colour role now lives on a ramp — Primary,
	// Surface, Status (Error/Warning/Success/Info), and Utility (Outline, Outline
	// Variant, Scrim, Shadow). Kept as an empty seam so the seed/wire loops and the
	// drift test stay general.
	return nil
}

// sectionHelp maps each section header id to a plain-language explanation of
// what that group of tokens is for and how it differs from the others — the
// teaching text shown by the header's help icon. This page is meant to teach the
// M3 system, not just configure it.
func sectionHelp() map[string]string {
	return map[string]string{
		"theme-section-accent-hdr": "Accent colors carry your brand and signal interactivity — buttons, links, " +
			"selected and active states. Primary is the single accent seed: it pairs a base color with an \"on\" " +
			"color and derives an Inverse Primary of the same hue for dark surfaces. There is no tonal container fill — " +
			"neutral chrome (selected rows, chips, cards) uses a Surface state layer. The status colors — " +
			"Error, Warning, Success, Info — sit alongside on their own Status ramp, each independently editable.",
		"theme-section-surfaces-hdr": "Surfaces are the neutral backgrounds your content sits on. The Surface ramp runs " +
			"from the base Surface Dim — the canvas everything rests on — up through elevation levels that grow " +
			"lighter as they rise, as if lit from above: Surface Low, Surface, Surface High, Surface Highest, plus Surface Variant " +
			"and the high-contrast Inverse Surface used by snackbars and tooltips. Their on-colors (On Surface) are your " +
			"default text and icon colors.",
		"theme-section-utility-hdr": "Utility roles cover everything outside the core palette: Outline and dividers, " +
			"and effects like Scrim and Shadow.",
		"theme-section-shape-hdr":     "App-wide sizing: the corner-shape family every general surface follows, the base type size (1 rem, the anchor the whole type scale rescales from), and the spacing base — the grid unit every spacing value is a multiple of.",
		"theme-section-motion-hdr":    "Animation durations, in frames at 60fps, for transitions — plus interaction timings like the undo-coalesce window.",
		"theme-section-textstyle-hdr": "The type scale: each role's font family, size (in rem, relative to the base body size), and weight. Editing the base size rescales the whole scale.",
	}
}

// colorPair is a base color and its paired "on" color, rendered as one ColorPair
// tile under id "theme-cp-<key>" that carries both: the base fills the tile and
// the on-color is its swatch + caption tint. Both are editable. key is the base
// role's name with spaces removed.
type colorPair struct {
	key    string
	label  string
	bgDesc string // explains the background (base) color's use
	fgDesc string // explains the foreground ("on") color's use
	bgGet  func(theme.Tokens) color.RGBA
	bgSet  func(*theme.Tokens, color.RGBA)
	fgGet  func(theme.Tokens) color.RGBA
	fgSet  func(*theme.Tokens, color.RGBA)
}

// colorPairs returns every base+"on" pair in section order. Each pair reuses the
// token accessors from the swatch specs (base + its "on" spec), so the get/set
// logic lives in one place. The Fixed families pair Fixed→On Fixed and
// Fixed Dim→On Fixed Variant.
func colorPairs() []colorPair {
	// No paired tiles remain: Primary / Error and the Surface family (including
	// Surface Variant and the Inverse Surface) are all ColorRamps now, and the
	// status/utility roles are single tiles in colorRoles(). Kept as an empty
	// seam so the seed/wire loops and the drift test stay general.
	return nil
}

// ── Color families (ramps) ───────────────────────────────────────────────────

// derivedTone is one read-only stop in a colorFamily ramp: a tone the UI
// computes from the family's Base. label/usage drive its caption + tooltip; on
// is the contrasting tone its caption is drawn in. narrow renders the tone as a
// thin sliver (no caption, tooltip only) instead of a full swatch — used for the
// surface elevation levels, which are tonal steps of the one Surface swatch
// rather than distinct roles.
type derivedTone struct {
	label  string
	usage  string
	get    func(theme.Tokens) color.RGBA
	on     func(theme.Tokens) color.RGBA
	narrow bool
	// noStates suppresses the interaction-state slivers a read-only derived tone
	// would otherwise generate. Set for a tone that is *itself* an interaction
	// state (Primary Active is the pressed fill), so it has no hover/pressed/
	// disabled sub-states of its own — unlike a resting fill such as Primary.
	noStates bool
	// editable marks an independent tone: it's editable on its own (set writes
	// just this token, no cascade) and renders in the ramp's bottom "Editable"
	// group rather than as a read-only derived stop. Such tones are NOT touched
	// by the family's recompute, so a manual edit survives a seed change.
	editable bool
	set      func(*theme.Tokens, color.RGBA)
	// child marks a nested sub-row rendered indented under the tone declared
	// immediately before it — used by the Status ramp to hang each On <status>
	// colour beneath its status colour, the way a derived tone nests under its
	// base. A child may itself be editable (its own pencil), unlike a read-only
	// state sliver.
	child bool
	// usageFn, when set, replaces usage with text computed from the logical
	// tokens and the tokens themes.Build makes of them — for a tone whose note
	// reports a built value (a contrast ratio, a nudged fill).
	usageFn func(lg, built theme.Tokens) string
	// reset, when set, restores the tone's default value (a categorical slot's
	// default hue); the Theme page wires it to the tone's reset button.
	reset func(*theme.Tokens)
}

// colorFamily backs one ColorRamp on the Theme page: an editable Base seed plus
// the tones derived from it (shown read-only). recompute writes the derived
// tones back into a Tokens copy from a new Base — the cascade the wiring runs
// when the Base is edited. A family lists only its *real* derived tones, so a
// family with no distinct derived shade (Tertiary's container falls back to a
// surface tone) renders as just its Base. key matches the "theme-ramp-<key>"
// widget id in theme_page.glimmer.go.
type colorFamily struct {
	key, label string
	// baseLabel names the seed swatch when it differs from the family header —
	// a family whose seed edits a token other than its title names the swatch
	// here. Empty falls back to label.
	baseLabel string
	// seedInPlace renders the seed within the derived elevation ladder rather than
	// pinned first (Surface: the editable tone sits mid-ladder). The seed keeps its
	// ring/pencil/Base badge; the ramp drops the DERIVED caption since the whole top
	// run is one family. seedAfterLabel names the derived tone the seed follows —
	// the ladder keeps its authored elevation order (Dim → Low → Surface →
	// High → Highest) rather than re-sorting by measured luminance, which does not
	// track elevation once the tones are hand-authored.
	seedInPlace    bool
	seedAfterLabel string
	baseGet        func(theme.Tokens) color.RGBA
	baseSet        func(*theme.Tokens, color.RGBA)
	baseOn         func(theme.Tokens) color.RGBA // Base caption colour (the On tone)
	baseUse        string
	derived        []derivedTone
	recompute      func(tk *theme.Tokens, base color.RGBA)
	// badgeBg / badgeFg colour the seed's "Base" chip. The background is the
	// family's own inverse tone so the chip stays legible on the seed fill; the
	// text is a contrasting tone. Nil on seedless families (no badge).
	badgeBg func(theme.Tokens) color.RGBA
	badgeFg func(theme.Tokens) color.RGBA
}

// accentFamilies returns the four M3 accent ramps. Each Base is editable; its
// On / Container / On-Container tones are recomputed via themes.DeriveAccentFamily
// so the ramp stays a faithful preview of what the seed generates. Usage notes
// are sourced from the codebase audit of where each tone is consumed.
func accentFamilies() []colorFamily {
	accent := func(key, label, baseUse, containerUse string,
		baseGet func(theme.Tokens) color.RGBA, baseSet func(*theme.Tokens, color.RGBA), onGet func(theme.Tokens) color.RGBA,
		contGet func(theme.Tokens) color.RGBA, onContGet func(theme.Tokens) color.RGBA,
		set func(tk *theme.Tokens, on, cont, onCont color.RGBA)) colorFamily {
		f := colorFamily{
			key: key, label: label,
			baseGet: baseGet, baseSet: baseSet, baseOn: onGet, baseUse: baseUse,
			recompute: func(tk *theme.Tokens, base color.RGBA) {
				on, cont, onCont := themes.DeriveAccentFamily(base, themes.IsDarkTokens(*tk))
				set(tk, on, cont, onCont)
			},
		}
		// Only families with a real, consumed container shade get the derived
		// stop; Tertiary's container falls back to a surface tone, so it shows
		// just its Base.
		if containerUse != "" {
			f.derived = []derivedTone{{
				label: "Container", usage: containerUse, get: contGet, on: onContGet,
			}}
		}
		return f
	}
	// Primary is the only accent ramp (single-seed). Error has no container role
	// and shows up as a status tile alongside Success/Warning/Info (see
	// semanticSpecs), not as a ramp.
	fams := []colorFamily{
		accent("Primary", "Primary",
			"Highest-emphasis brand colour, used on a normal surface. Reach for it for the single most "+
				"important action and for active / selected / focus states — filled buttons, links, the focus ring, "+
				"selection accents. It's a bold fill that carries white (On Primary) text, so use it sparingly; too "+
				"many Primary fills compete for attention. There is no tonal container fill — quieter, neutral chrome "+
				"(selected rows, chips, cards) uses a Surface state layer instead.",
			"", // no container tone — Primary is the sole brand fill
			func(t theme.Tokens) color.RGBA { return t.Primary }, func(t *theme.Tokens, c color.RGBA) { t.Primary = c },
			func(t theme.Tokens) color.RGBA { return t.OnPrimary },
			nil, nil,
			func(tk *theme.Tokens, on, _, _ color.RGBA) {
				tk.OnPrimary = on
			}),
	}
	// Inverse Primary is a second Primary-derived stop (snackbar/tooltip action
	// text on the inverse surface). It rides the Primary ramp and recomputes from
	// the Primary seed alongside the container tones, via the same glimmer rule.
	p := &fams[0]
	p.derived = append(p.derived, derivedTone{
		label: "Inverse Primary",
		usage: "Primary re-lightened to stay legible on a dark, inverted surface. Plain Primary is too dark to " +
			"read on the Inverse Surface used by snackbars and tooltips, so this is the brand accent there — " +
			"action text and links on those dark chips. Use it only on Inverse Surface; on normal surfaces use " +
			"Primary instead.",
		get:      func(t theme.Tokens) color.RGBA { return t.InversePrimary },
		on:       func(t theme.Tokens) color.RGBA { return t.InverseSurface },
		noStates: true,
		child:    true,
	})
	// Primary has no separate "active" swatch: the reacting Primary seed shows its
	// active (selected) tone live when clicked, so a static Primary Active stop
	// would just duplicate it.
	baseRecompute := p.recompute
	p.recompute = func(tk *theme.Tokens, base color.RGBA) {
		baseRecompute(tk, base)
		tk.InversePrimary = themes.DeriveInversePrimary(base, themes.IsDarkTokens(*tk))
	}
	// The Base chip uses Primary's own inverse as its fill so it stays legible on
	// the Primary seed swatch.
	p.badgeBg = func(t theme.Tokens) color.RGBA { return t.InversePrimary }
	p.badgeFg = func(t theme.Tokens) color.RGBA { return t.Primary }
	return fams
}

// surfaceFamily returns the Surface ramp: Surface is the editable Base and the
// four elevation-tinted container levels are derived from it via
// themes.SurfaceLevels. All levels read text in OnSurface. SurfaceVariant
// remains its own tile (it isn't a tint of Surface).
func surfaceFamily() colorFamily {
	onSurf := func(t theme.Tokens) color.RGBA { return t.OnSurface }
	return colorFamily{
		key: "Surface", label: "Surface", // the seed is Surface; ramp id theme-ramp-Surface
		// Surface is the authored seed and sits mid-ladder (seedInPlace, after Low):
		// the recessed Dim / Low tones derive below it, the elevated High /
		// Highest above. It reacts and edits like any fill; editing it recomputes the
		// ladder.
		seedInPlace:    true,
		seedAfterLabel: "Low",
		baseGet:        func(t theme.Tokens) color.RGBA { return t.Surface },
		baseSet:        func(t *theme.Tokens, c color.RGBA) { t.Surface = c },
		baseOn:         onSurf,
		baseUse:        "Standard card and sheet fill — the neutral surface content rests on.",
		// The Base chip uses the Surface inverse pair (dark fill, light text) so it
		// stays legible on the light Surface seed swatch.
		badgeBg: func(t theme.Tokens) color.RGBA { return t.InverseSurface },
		badgeFg: func(t theme.Tokens) color.RGBA { return t.InverseOnSurface },
		derived: []derivedTone{
			// The elevation ladder, derived from Surface. Real interactive fills, so
			// they react; read-only (no pencil) — the seed drives them.
			{label: "Surface Dim", usage: "the dimmest surface: the ground behind content.", get: func(t theme.Tokens) color.RGBA { return t.SurfaceDim }, on: onSurf},
			{label: "Low", usage: "slightly recessed surfaces (Surface Low).", get: func(t theme.Tokens) color.RGBA { return t.SurfaceLow }, on: onSurf},
			{label: "High", usage: "visibly elevated containers (Surface High).", get: func(t theme.Tokens) color.RGBA { return t.SurfaceHigh }, on: onSurf},
			{label: "Highest", usage: "toolbars, menus, headers — highest elevation (Surface Highest).", get: func(t theme.Tokens) color.RGBA { return t.SurfaceHighest }, on: onSurf},
			// Independent (editable) members — edited on their own, left out of the
			// recompute, shown in the Independent group.
			{label: "Surface Variant", usage: "an alternate neutral surface, a touch more tinted than the base — chips, outlined input fills, and elements that need to separate subtly from the surface behind them. Pairs with On Surface Variant text.", get: func(t theme.Tokens) color.RGBA { return t.SurfaceVariant }, on: func(t theme.Tokens) color.RGBA { return t.OnSurfaceVariant }, noStates: true, editable: true, set: func(tk *theme.Tokens, c color.RGBA) { tk.SurfaceVariant = c }},
			{label: "Inverse Surface", usage: "a high-contrast surface of the opposite brightness — dark in a light theme, light in a dark one. Snackbars and tooltips use it to stand out against the page. Pairs with Inverse On Surface text (and Inverse Primary for actions).", get: func(t theme.Tokens) color.RGBA { return t.InverseSurface }, on: func(t theme.Tokens) color.RGBA { return t.InverseOnSurface }, noStates: true, editable: true, set: func(tk *theme.Tokens, c color.RGBA) { tk.InverseSurface = c }},
		},
		recompute: func(tk *theme.Tokens, base color.RGBA) {
			dim, low, high, highest := themes.SurfaceLadder(base)
			tk.SurfaceDim, tk.SurfaceLow = dim, low
			tk.SurfaceHigh, tk.SurfaceHighest = high, highest
		},
	}
}

// colorFamilies returns every ramp on the Theme page in section order.
func colorFamilies() []colorFamily {
	return append(accentFamilies(), surfaceFamily(), statusFamily(), categoricalFamily(), utilityFamily())
}

// categoricalSlotLabel names palette slot i for the Categorical ramp: its
// one-based position and hue name from theme.CategoricalNames ("1 Indigo").
// The label is also the key an edit of the slot is routed by.
func categoricalSlotLabel(i int) string {
	return strconv.Itoa(i+1) + " " + theme.CategoricalNames[i]
}

// categoricalFamily returns the Categorical ramp: the ten categorical palette
// slots (theme.Tokens.Categorical) as a seedless family. Each slot is an
// independent editable hue — the colour series, label tags and avatars draw
// from — with its derived Soft fill and the Ink drawn on it
// (Tokens.CategoricalTone) nested beneath as a read-only child, and the Ink on
// Soft ratio in its usage note. A slot's reset writes the default hue for the
// tokens' ground (theme.DefaultCategorical, dark from theme.IsDarkGround).
//
// **invariant:** the family lists theme.CategoricalCount slots in slot order,
// each labelled by categoricalSlotLabel and followed by its Soft child.
func categoricalFamily() colorFamily {
	f := colorFamily{key: "Categorical", label: "Categorical"}
	for i := 0; i < theme.CategoricalCount; i++ {
		slot := i
		name := categoricalSlotLabel(slot)
		f.derived = append(f.derived, derivedTone{
			label: name,
			get:   func(t theme.Tokens) color.RGBA { return t.Categorical[slot] },
			// The caption sits on the authored hue, so it takes whichever of the
			// page's text and ground tones reads better there.
			on: func(t theme.Tokens) color.RGBA {
				return render.BestInk(t.Categorical[slot], t.Surface, t.OnSurface)
			},
			usageFn: func(lg, _ theme.Tokens) string {
				tone := lg.CategoricalTone(slot)
				return "Categorical slot " + strconv.Itoa(slot+1) + " (" + theme.CategoricalNames[slot] + "): " +
					"a chart series colour, a label tag, an avatar. The hue is kept; the mark (Strong) darkens or " +
					"lightens only as far as the page needs. Ink on Soft " + ratioText(render.ContrastRatio(tone.Ink, tone.Soft)) + "."
			},
			editable: true, noStates: true,
			set: func(tk *theme.Tokens, c color.RGBA) { tk.Categorical[slot] = c },
			reset: func(tk *theme.Tokens) {
				tk.Categorical[slot] = theme.DefaultCategorical(theme.IsDarkGround(*tk))[slot]
			},
		})
		f.derived = append(f.derived, derivedTone{
			label: "Soft",
			usage: "The slot's soft fill — a tag or avatar background, the hue mixed over the page — captioned in " +
				"the slot's Ink, the text and icon colour drawn on it. Both derive from the slot's hue.",
			get:      func(t theme.Tokens) color.RGBA { return t.CategoricalTone(slot).Soft },
			on:       func(t theme.Tokens) color.RGBA { return t.CategoricalTone(slot).Ink },
			child:    true,
			noStates: true,
		})
	}
	return f
}

// ratioText formats a WCAG contrast ratio the way the Theme page's usage
// notes print it: one decimal place, then ":1".
func ratioText(r float64) string {
	return strconv.FormatFloat(r, 'f', 1, 64) + ":1"
}

// utilityFamily returns the Utility ramp: Outline, Outline Variant, and Scrim as
// a seedless family — like Status, each is an independent editable stop (no base,
// no cascade). Scrim is the modal-backdrop tint (widgets apply their own alpha
// over it), so it's edited here as an opaque colour. Shadow is deliberately
// excluded: it isn't read by the elevation painter, so exposing it would be a
// dead control.
func utilityFamily() colorFamily {
	f := colorFamily{key: "Utility", label: "Utility"}
	for _, s := range utilitySpecs() {
		s := s
		f.derived = append(f.derived, derivedTone{
			label: s.name, usage: s.desc,
			get: s.get, on: s.fg,
			// Utility roles (Outline, Scrim, Shadow) are borders / overlays, not
			// interactive fills, so they don't react (noStates).
			editable: true, set: s.set, noStates: true,
		})
	}
	return f
}

// statusFamily returns the Status ramp: the semantic colours (Error, Warning,
// Success, Info) as a seedless family. They're peers — none derives from another —
// so each is an independent editable stop (no base, no state slivers). Each status
// colour hangs its paired On <status> colour beneath it as an editable child, so
// the ramp shows (and lets you tune) the text/icon tone drawn on the fill right
// where it's used.
//
// Editing a status colour cascades: its On <status>, <status> Container and On
// <status> Container are re-derived from the new colour by glimmer's rules
// (rederiveStatus). Editing an On <status> writes just that ink, which the
// build then keeps (the fill nudges to reach the pair's minimum). Each status
// swatch's note reports the built pair's contrast ratio, and says when the
// built fill was adjusted away from the authored one.
func statusFamily() colorFamily {
	f := colorFamily{key: "Status", label: "Status"}
	for _, s := range semanticSpecs() {
		s := s
		f.derived = append(f.derived, derivedTone{
			label: s.name, usage: s.desc,
			usageFn: func(lg, built theme.Tokens) string { return statusUsage(s, lg, built) },
			get:     s.get, on: s.fg,
			editable: true,
			set: func(tk *theme.Tokens, c color.RGBA) {
				s.set(tk, c)
				rederiveStatus(tk, s)
			},
		})
		// The On <status> tone, nested under its status colour. Its fill is the On
		// token (s.fg) and its caption is drawn in the status colour (s.get), so the
		// swatch previews the actual on-fill pairing. Editable, keyed by its own
		// label, so an edit writes just the On token.
		if s.onSet != nil {
			f.derived = append(f.derived, derivedTone{
				label: "On " + s.name, usage: s.onDesc,
				get: s.fg, on: s.get,
				editable: true, set: s.onSet, child: true,
			})
		}
	}
	return f
}

// rederiveStatus zeroes the status role's derived tones (s.derivedOf: its
// On-colour, container and on-container) in tk and fills them back from
// themes.Build of the result, so glimmer's rules — the automatic ink and the
// soft-container recipe over the page — derive them from the new status
// colour. The derived values are written into tk (not left zero) because the
// logical tokens hold every value the Theme page displays and saves.
func rederiveStatus(tk *theme.Tokens, s swatchSpec) {
	for _, p := range s.derivedOf(tk) {
		*p = color.RGBA{}
	}
	built := themes.Build(*tk).Tokens
	dst, src := s.derivedOf(tk), s.derivedOf(&built)
	for i := range dst {
		*dst[i] = *src[i]
	}
}

// statusUsage is a status swatch's note: the role description, the built
// pair's contrast ratio (themes.ContrastPairs of the built tokens), and —
// when the build moved the fill away from the authored colour to reach the
// pair's minimum — that the fill was adjusted.
func statusUsage(s swatchSpec, lg, built theme.Tokens) string {
	out := s.desc
	for _, cp := range themes.ContrastPairs(built) {
		if cp.Name != s.name {
			continue
		}
		out += ". On " + s.name + " on " + s.name + ": " + ratioText(render.ContrastRatio(cp.Ink, cp.Fill)) + "."
		if built := s.get(built); built != s.get(lg) {
			out += " The fill was adjusted to reach " + ratioText(cp.Min) + " (built as " + hexText(built) + ")."
		}
		break
	}
	return out
}

// hexText renders c as a #rrggbb hex string for a usage note.
func hexText(c color.RGBA) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// ── Color Scheme ─────────────────────────────────────────────────────────────

// swatchSpec describes one editable color token in the scheme grid.
type swatchSpec struct {
	name string                          // display name, e.g. "Primary"
	desc string                          // one-line role description
	get  func(theme.Tokens) color.RGBA   // read current value
	set  func(*theme.Tokens, color.RGBA) // mutate a token copy
	fg   func(theme.Tokens) color.RGBA   // text color (usually the "on" counterpart)
	// onSet / onDesc expose the paired "on" colour (fg is its getter) as a
	// separately editable value. Set on the status specs so the Status ramp can
	// nest an editable On <status> child under each colour; nil where the on-colour
	// isn't an independently editable token.
	onSet  func(*theme.Tokens, color.RGBA)
	onDesc string
	// derivedOf points at the status role's derived tones in tk — its
	// On-colour, container and on-container — which an edit of the status
	// colour re-derives (rederiveStatus). Nil on the non-status specs.
	derivedOf func(tk *theme.Tokens) []*color.RGBA
}

// ── Swatch specs by group ─────────────────────────────────────────────────────
// Each spec group returns the swatches for one column or row of the grid.
// fg is always the paired "on" color so text is readable on the swatch.

func utilitySpecs() []swatchSpec {
	return []swatchSpec{
		{
			name: "Outline",
			desc: "Borders on interactive elements — text fields, checkboxes",
			get:  func(tk theme.Tokens) color.RGBA { return tk.Outline },
			set:  func(tk *theme.Tokens, c color.RGBA) { tk.Outline = c },
			fg:   func(tk theme.Tokens) color.RGBA { return tk.SurfaceDim },
		},
		{
			name: "Outline Variant",
			desc: "Dividers and decorative borders",
			get:  func(tk theme.Tokens) color.RGBA { return tk.OutlineVariant },
			set:  func(tk *theme.Tokens, c color.RGBA) { tk.OutlineVariant = c },
			fg:   func(tk theme.Tokens) color.RGBA { return tk.OnSurface },
		},
		{
			name: "Scrim",
			desc: "The dim tint painted behind a modal dialog, drawer, or menu to " +
				"veil the content beneath it. Set as an opaque colour here (near-black " +
				"by default); each overlay applies its own alpha over it.",
			get: func(tk theme.Tokens) color.RGBA { return tk.Scrim },
			set: func(tk *theme.Tokens, c color.RGBA) { tk.Scrim = c },
			// Caption/pencil read in a colour that contrasts with the scrim itself
			// (white on a dark scrim, near-black on a light one), via the same
			// on-colour rule the accent families use — so it stays legible whatever
			// tint the scrim is set to.
			fg: func(tk theme.Tokens) color.RGBA {
				on, _, _ := themes.DeriveAccentFamily(tk.Scrim, themes.IsDarkTokens(tk))
				return on
			},
		},
	}
}

func semanticSpecs() []swatchSpec {
	return []swatchSpec{
		{
			name:  "Error",
			desc:  "Error states, invalid input, color=\"error\"",
			get:   func(tk theme.Tokens) color.RGBA { return tk.Error },
			set:   func(tk *theme.Tokens, c color.RGBA) { tk.Error = c },
			fg:    func(tk theme.Tokens) color.RGBA { return tk.OnError },
			onSet: func(tk *theme.Tokens, c color.RGBA) { tk.OnError = c },
			derivedOf: func(tk *theme.Tokens) []*color.RGBA {
				return []*color.RGBA{&tk.OnError, &tk.ErrorContainer, &tk.OnErrorContainer}
			},
			onDesc: "Text and icons drawn on an Error fill — the message, its glyph, an action label. Keep it high-contrast against Error so the alert stays legible.",
		},
		{
			name:  "Warning",
			desc:  "Caution and non-critical alerts",
			get:   func(tk theme.Tokens) color.RGBA { return tk.Warning },
			set:   func(tk *theme.Tokens, c color.RGBA) { tk.Warning = c },
			fg:    func(tk theme.Tokens) color.RGBA { return tk.OnWarning },
			onSet: func(tk *theme.Tokens, c color.RGBA) { tk.OnWarning = c },
			derivedOf: func(tk *theme.Tokens) []*color.RGBA {
				return []*color.RGBA{&tk.OnWarning, &tk.WarningContainer, &tk.OnWarningContainer}
			},
			onDesc: "Text and icons drawn on a Warning fill. Amber warnings often read best with dark on-text rather than white — this is the token that lets you set that.",
		},
		{
			name:  "Success",
			desc:  "Positive actions and confirmations",
			get:   func(tk theme.Tokens) color.RGBA { return tk.Success },
			set:   func(tk *theme.Tokens, c color.RGBA) { tk.Success = c },
			fg:    func(tk theme.Tokens) color.RGBA { return tk.OnSuccess },
			onSet: func(tk *theme.Tokens, c color.RGBA) { tk.OnSuccess = c },
			derivedOf: func(tk *theme.Tokens) []*color.RGBA {
				return []*color.RGBA{&tk.OnSuccess, &tk.SuccessContainer, &tk.OnSuccessContainer}
			},
			onDesc: "Text and icons drawn on a Success fill — the confirmation message and its check glyph. Set for contrast against Success.",
		},
		{
			name:  "Info",
			desc:  "Informational alerts and color=\"info\" controls",
			get:   func(tk theme.Tokens) color.RGBA { return tk.Info },
			set:   func(tk *theme.Tokens, c color.RGBA) { tk.Info = c },
			fg:    func(tk theme.Tokens) color.RGBA { return tk.OnInfo },
			onSet: func(tk *theme.Tokens, c color.RGBA) { tk.OnInfo = c },
			derivedOf: func(tk *theme.Tokens) []*color.RGBA {
				return []*color.RGBA{&tk.OnInfo, &tk.InfoContainer, &tk.OnInfoContainer}
			},
			onDesc: "Text and icons drawn on an Info fill — informational message text and its glyph. Set for contrast against Info.",
		},
	}
}

// ── Editable token sections (spacing, sizing, motion, text style) ──────

// intField is one editable integer token: a label, a reader/writer against the
// logical Tokens, the unit shown after the input, and the input's clamp range.
type intField struct {
	name     string
	unit     string
	get      func(theme.Tokens) int
	set      func(*theme.Tokens, int)
	min, max int
}

// dpField2 is a dp field clamped to two digits (0–99) — for tokens that are
// always small (spacing steps). The narrower range lets the Theme page render a
// compact 2-digit input.
func dpField2(name string, get func(theme.Tokens) int, set func(*theme.Tokens, int)) intField {
	return intField{name: name, unit: "dp", get: get, set: set, min: 0, max: 99}
}
func frameField(name string, get func(theme.Tokens) int, set func(*theme.Tokens, int)) intField {
	return intField{name: name, unit: "frames", get: get, set: set, min: 0, max: 600}
}

func spacingFields() []intField {
	return []intField{
		dpField2("SpacingBase", func(t theme.Tokens) int { return t.SpacingBase }, func(t *theme.Tokens, v int) { t.SpacingBase = v }),
	}
}

func motionFields() []intField {
	return []intField{
		frameField("MotionDurationShort", func(t theme.Tokens) int { return t.MotionDurationShort }, func(t *theme.Tokens, v int) { t.MotionDurationShort = v }),
		frameField("MotionDurationMedium", func(t theme.Tokens) int { return t.MotionDurationMedium }, func(t *theme.Tokens, v int) { t.MotionDurationMedium = v }),
		frameField("MotionDurationLong", func(t theme.Tokens) int { return t.MotionDurationLong }, func(t *theme.Tokens, v int) { t.MotionDurationLong = v }),
		frameField("UndoCoalesceWindow", func(t theme.Tokens) int { return t.UndoCoalesceWindow }, func(t *theme.Tokens, v int) { t.UndoCoalesceWindow = v }),
	}
}

// advancedIntFields returns every editable integer token (the spacing base and
// the motion durations) in the order theme_page.glimmer.go declares them. Each
// field's name is the slug in its "theme-dim-<name>-*" widget ids; a drift test
// guards that Build declares exactly these. Component sizing tokens (control
// heights, icon sizes, …) are intentionally not surfaced here.
func advancedIntFields() []intField {
	var out []intField
	out = append(out, spacingFields()...)
	out = append(out, motionFields()...)
	return out
}

// baseFontField is the base type size (the "1 rem = body" anchor). Its unit
// is text units, not pixels: 16 is body, and each Rem-authored role resolves
// to round(BaseFontSize × Rem) — see glimmer docs/kb/text-units.md. Its
// widgets use the "theme-base-font-*" ids rather than the generic
// "theme-dim-" scheme because its display name isn't id-safe.
func baseFontField() intField {
	return intField{
		name: "Base size (1 rem = body)", unit: "units", min: 8, max: 40,
		get: func(t theme.Tokens) int { return t.BaseFontSize },
		set: func(t *theme.Tokens, v int) { t.BaseFontSize = v },
	}
}

// fontPreviewRenderRow returns a ComboBox row renderer that previews each font
// option in its own typeface (the name as the sample text). It lives here, not
// in theme_page.go, because previewing a font must paint via
// render.DrawFontPreview — a direct draw only the conformance-exempted files may
// do. Lifting a "font preview" affordance into a glimmer widget is the tracked
// migration that would let this move.
func fontPreviewRenderRow(opts []fontOption) func(canvas.Surface, render.Rect, int, string) {
	return func(dst canvas.Surface, rect render.Rect, idx int, label string) {
		if idx < 0 || idx >= len(opts) {
			return
		}
		o := opts[idx]
		render.DrawFontPreview(dst, label, rect, theme.Active().Tokens.OnSurface, o.family, o.custom, render.UIEm())
	}
}

// uiTextStyleVariant pairs a display name + role description with its UI variant.
type uiTextStyleVariant struct {
	name    string
	desc    string
	variant theme.UITextStyleVariant
}

// editorTextStyleVariant pairs a display name + role description with its editor variant.
type editorTextStyleVariant struct {
	name    string
	desc    string
	variant theme.EditorTextStyleVariant
}

// uiTextStyleCatalog is the ordered list of UI type-scale roles shown on the Theme
// page, largest first. Display and Headline carry dashboard numbers and page
// titles; the rest are for dialogs, forms, buttons, menus, notifications.
func uiTextStyleCatalog() []uiTextStyleVariant {
	return []uiTextStyleVariant{
		{"Display", "Big dashboard numbers", theme.UITextStyleDisplay},
		{"Headline", "Page titles, picker headlines", theme.UITextStyleHeadline},
		{"Title", "Dialog titles, section headers", theme.UITextStyleTitle},
		{"Subtitle", "Card titles, subsection headers", theme.UITextStyleSubtitle},
		{"Body", "Main content in dialogs and panels", theme.UITextStyleBody},
		{"Strong", "Emphasised text at Body size", theme.UITextStyleStrong},
		{"Label", "Form field labels, list items", theme.UITextStyleLabel},
		{"Caption", "Helper text, timestamps, secondary info", theme.UITextStyleCaption},
		{"Button", "Button and action labels", theme.UITextStyleButton},
		{"Overline", "Tiny uppercase label above content", theme.UITextStyleOverline},
		{"Placeholder", "Input placeholder text", theme.UITextStylePlaceholder},
	}
}

// uiTextStyleUsage returns a one-sentence "when to use this role" explanation,
// shown as the upper sample on each Theme-page FontCard in place of placeholder
// text. Falls back to the catalog's short desc for any unlisted variant.
func uiTextStyleUsage(v theme.UITextStyleVariant) string {
	switch v {
	case theme.UITextStyleDisplay:
		return "Use for big dashboard numbers — KPI figures and funnel or flow counts."
	case theme.UITextStyleHeadline:
		return "Use for page titles and headline values, such as the date or time a picker shows."
	case theme.UITextStyleTitle:
		return "Use for dialog titles and top-level section headers."
	case theme.UITextStyleSubtitle:
		return "Use for card titles and subsection headers that sit beneath a Title."
	case theme.UITextStyleBody:
		return "Use for the main running content inside dialogs, panels, and forms."
	case theme.UITextStyleStrong:
		return "Use for emphasised text at Body size, such as totals and the strong part of a line."
	case theme.UITextStyleLabel:
		return "Use for form-field labels and list-item text that name a control or row."
	case theme.UITextStyleCaption:
		return "Use for helper text, timestamps, and other small secondary information."
	case theme.UITextStyleButton:
		return "Use for button and action labels — short, emphasized call-to-action text."
	case theme.UITextStyleOverline:
		return "Use for the tiny uppercase label that sits above a block of content."
	case theme.UITextStylePlaceholder:
		return "Use for the hint text shown inside an empty input field."
	}
	for _, e := range uiTextStyleCatalog() {
		if e.variant == v {
			return e.desc
		}
	}
	return ""
}

// editorTextStyleUsage returns a one-sentence "when to use this role"
// explanation, shown as the upper sample on each editor-scale FontCard in place
// of placeholder text. Falls back to the catalog's short desc for any unlisted
// variant.
func editorTextStyleUsage(v theme.EditorTextStyleVariant) string {
	switch v {
	case theme.EditorTextStyleH1:
		return "Use for the single top-level title at the top of a document."
	case theme.EditorTextStyleH2:
		return "Use for major section headings that divide a document."
	case theme.EditorTextStyleH3:
		return "Use for sub-section headings nested under an H2."
	case theme.EditorTextStyleH4:
		return "Use for smaller headings deeper in the document outline."
	case theme.EditorTextStyleH5:
		return "Use for a minor heading below H4 — rarely needed."
	case theme.EditorTextStyleH6:
		return "Use for the smallest heading level, deepest in the outline."
	case theme.EditorTextStyleParagraph:
		return "Use for ordinary body text — the default paragraph style in documents."
	case theme.EditorTextStyleCode:
		return "Use for code, inline and in blocks."
	}
	for _, e := range editorTextStyleCatalog() {
		if e.variant == v {
			return e.desc
		}
	}
	return ""
}

// uiTextStyleSample returns the representative specimen text a UI Text-archetype
// card previews, so each role shows something true to its use rather than a
// shared placeholder. The non-Text roles (Button / Caption / Overline /
// Placeholder) preview their own widget, so they return "" and keep it.
func uiTextStyleSample(v theme.UITextStyleVariant) string {
	switch v {
	case theme.UITextStyleDisplay:
		return "1,000"
	case theme.UITextStyleHeadline:
		return "Theme"
	case theme.UITextStyleTitle:
		return "Create a new theme"
	case theme.UITextStyleSubtitle:
		return "Customise your palette"
	case theme.UITextStyleBody:
		return "Body text carries the main content of a panel, sized to stay comfortable at reading distance."
	case theme.UITextStyleStrong:
		return "Total 1,240.00"
	case theme.UITextStyleLabel:
		return "Email address"
	}
	return ""
}

// editorTextStyleSample returns the representative specimen text an editor
// Text-archetype card previews. The Code role returns "" because its card
// previews through the Code archetype's editor rather than a text specimen.
func editorTextStyleSample(v theme.EditorTextStyleVariant) string {
	switch v {
	case theme.EditorTextStyleH1:
		return "The Typographic Scale"
	case theme.EditorTextStyleH2:
		return "Headings & Structure"
	case theme.EditorTextStyleH3:
		return "Nested Sections"
	case theme.EditorTextStyleH4:
		return "Smaller Headings"
	case theme.EditorTextStyleH5:
		return "A Minor Heading"
	case theme.EditorTextStyleH6:
		return "The Deepest Heading"
	case theme.EditorTextStyleParagraph:
		return "Good typography builds a clear hierarchy, so a reader's eye moves through the page without effort."
	}
	return ""
}

// editorTextStyleCatalog is the ordered list of editor type-scale roles shown on the
// Theme page. These are for markdown, documents, code, rich text editing.
func editorTextStyleCatalog() []editorTextStyleVariant {
	return []editorTextStyleVariant{
		{"H1", "Top-level document heading", theme.EditorTextStyleH1},
		{"H2", "Major section heading", theme.EditorTextStyleH2},
		{"H3", "Sub-section heading", theme.EditorTextStyleH3},
		{"H4", "Smaller heading", theme.EditorTextStyleH4},
		{"H5", "Minor heading", theme.EditorTextStyleH5},
		{"H6", "Smallest heading", theme.EditorTextStyleH6},
		{"Paragraph", "Body text in documents", theme.EditorTextStyleParagraph},
		{"Code", "Code, inline and in blocks", theme.EditorTextStyleCode},
	}
}

// fontOption is one entry in the per-role font selector: either a bundled
// family (custom == "") or a custom typeface referenced by name.
type fontOption struct {
	label  string
	family render.Family
	custom string // "" → bundled family; else a custom font name
}

// fontOptions lists the three bundled typefaces followed by the curated custom
// fonts (Google fonts the host loads via fontstore). A custom pick renders
// through render.CustomFaceResolver, falling back to its family until the face
// finishes loading.
func fontOptions() []fontOption {
	opts := []fontOption{
		{render.FamilySans.TypefaceName(), render.FamilySans, ""},
		{render.FamilySerif.TypefaceName(), render.FamilySerif, ""},
		{render.FamilyMono.TypefaceName(), render.FamilyMono, ""},
	}
	for _, name := range fontstore.Curated {
		opts = append(opts, fontOption{name, render.FamilySans, name})
	}
	return opts
}

// selectedFontIndex returns the fontOptions index matching ts (its custom font
// if set, else its bundled family).
func selectedFontIndex(opts []fontOption, ts theme.TextStyle) int {
	for i, o := range opts {
		if ts.FontFamily != "" {
			if o.custom == ts.FontFamily {
				return i
			}
		} else if o.custom == "" && o.family == ts.Family {
			return i
		}
	}
	return 0
}
