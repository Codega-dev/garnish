package pages

import (
	"context"
	"image/color"

	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/localfonts"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/themestate"
	garnishcards "example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// Pair tiles are a fixed width so the columns align; the height fits the On
// swatch plus its tinted caption.
var themeNotify notify.Func

const (
	themePairTileW = 160
	themePairTileH = 48
)

// localFontsClient is the client the Theme page's pickers consult; tests
// replace it.
var localFontsClient = localfonts.Default

// ThemePage is the full-page Theme editor reached from the main navigation
// rail. Build (theme_page.glimmer.go) declares the page chrome plus every
// editable token as a widget with a stable id (designer-arrangeable): the color
// scheme as ColorField tiles, and the spacing / sizing / motion tokens
// plus the two text style scales (UI and Editor) as labeled NumberInput /
// ComboBox rows, all inside a scrolling Container declared in Build. populate
// wires those by id — seeds each control's value and subscribes its edits.
//
// **invariant:** after NewThemePage returns, every colorRoles() role and every
// advanced token (advancedIntFields, the base font, each uiTextStyleCatalog and
// editorTextStyleCatalog variant) with a matching id in Build is seeded and
// subscribed.
type ThemePage struct {
	*core.BaseWidget
	fonts       *fontstore.Env
	localFonts  *localfonts.PickerState
	localClient *localfonts.Client
	notifyFn    notify.Func
}

// NewThemePage builds the page chrome and wires the runtime behavior.
func NewThemePage() *ThemePage {
	p := &ThemePage{BaseWidget: core.NewBaseWidget("theme-page")}
	p.Build()
	p.populate()
	return p
}

// SetFonts connects the font store to every FontCard's family picker so picking
// a non-bundled (Google) font downloads + registers it before the change fires.
// Without this the family token is still saved, but the face never loads — so the
// pick renders as the fallback and looks like it didn't persist. Called after the
// async font catalog finishes loading (see MainPage.SetFonts). The three bundled
// families work without it; this is what makes the rest resolve.
func (p *ThemePage) SetFonts(env *fontstore.Env) {
	if env == nil {
		return
	}
	p.fonts = env
	if p.localFonts == nil {
		client := localFontsClient
		if client == nil {
			client = localfonts.Default
		}
		p.localClient = client
		p.localFonts = localfonts.NewPickerState(client, p.notifyFn)
	}
	walkFontPickers(p, func(fp *inputs.FontPicker) {
		wireFontPickerStore(fp, env)
		p.localFonts.Attach(fp)
	})
	go p.localFonts.Start()
}

// SetNotify wires the shell's toast sink into the Theme page so a failed
// theme save can be reported. Repeats of the same error land on one topic and
// replace the earlier toast instead of stacking.
func (p *ThemePage) SetNotify(fn notify.Func) {
	themeNotify = fn
	p.notifyFn = fn
	if p.localFonts != nil {
		p.localFonts.SetNotify(fn)
	}
}

// reportThemeSaveError shows a failed theme save through the shell's toast
// sink. Repeats of the same error map to the same topic, so a later attempt
// replaces the earlier toast instead of stacking another.
func reportThemeSaveError(err error) { reportThemeSaveErrorTo(themeNotify, err) }

func reportThemeSaveErrorTo(fn notify.Func, err error) {
	if err == nil {
		return
	}
	fn.Error(saveTopic+"theme:"+err.Error(), "Theme save failed: "+err.Error())
}

// NotifyThemeLoadProblem shows a theme-store load problem through the shell's
// toast sink. The theme store loads before the shell and its sink exist at
// start-up, so main hands the pending problem here once the shell is built.
func (s *MainPage) NotifyThemeLoadProblem(problem string) {
	if problem != "" {
		s.env.Notify.Error("theme", problem)
	}
}

// walkFontPickers visits every FontPicker in w's subtree. FontCards expose their
// internal controls through Children (the same path FindByID walks), so the
// cards' pickers are reachable from the page root.
func walkFontPickers(w core.Widget, fn func(*inputs.FontPicker)) {
	if fp, ok := w.(*inputs.FontPicker); ok {
		fn(fp)
	}
	for _, c := range w.Children() {
		if c != nil {
			walkFontPickers(c, fn)
		}
	}
}

// EntryByFamilySafe looks a family up in a possibly-nil catalog.
func EntryByFamilySafe(c *fontstore.Catalog, family string) (fontstore.Entry, bool) {
	if c == nil {
		return fontstore.Entry{}, false
	}
	return c.EntryByFamily(family)
}

// wireFontPickerStore connects a picker to the font store: row previews in the
// font's own face (FaceFor) and a download-on-select hook that registers a Google
// font before firing Changed (mirrors the editor toolbar picker in docpage).
// Until Changed fires, wireFontCard never writes the family token — so this is
// also what lets a non-bundled pick reach persistence.
func wireFontPickerStore(fp *inputs.FontPicker, env *fontstore.Env) {
	if fp == nil || env == nil {
		return
	}
	fp.FaceFor = func(family string, emPx float64) canvas.Face {
		return env.Registry.Face(canvas.FaceSpec{Family: family, SizePx: emPx, Weight: 400})
	}
	fp.SubscribeSelect(func(ev inputs.FontSelectEvent) {
		family, ready := ev.Family, ev.Ready
		if localfonts.LoadInstalledFamily(localFontsClient, env, family, ready) {
			return
		}
		// ready() is what publishes Changed → wireFontCard writes the family
		// token. It must ALWAYS run so the choice persists, even when the face
		// can't be loaded (no catalog/cache) — the pick then renders as the
		// fallback until the font is available, but the selection still saves.
		// A registered upright with a missing slanted cut still kicks off
		// the italic fetch: synthesis covers slanted runs until it lands.
		if family == "" || env.Catalog == nil || env.Cache == nil {
			ready()
			return
		}
		if env.Registry.Has(family) {
			if !env.Registry.HasItalic(family) {
				go func() {
					if ib, err := env.Catalog.DownloadItalic(context.Background(), family, env.Cache); err == nil {
						_ = env.Registry.RegisterItalic(family, ib)
					}
				}()
			}
			ready()
			return
		}
		go func() {
			defer ready() // record the choice even if the download/register fails
			b, err := env.Catalog.Download(context.Background(), family, env.Cache)
			if err != nil {
				return
			}
			_ = env.Registry.Register(family, b)
			// Fetch the italic cut too so slanted runs keep their slant;
			// never blocks readiness.
			if !env.Registry.HasItalic(family) {
				if ib, err := env.Catalog.DownloadItalic(context.Background(), family, env.Cache); err == nil {
					_ = env.Registry.RegisterItalic(family, ib)
				}
			}
		}()
	})
}

// populate applies the visual seeding (labels, colors, control values, header
// styling), then the runtime-only behavior: edit subscriptions and a scroll
// wrapper.
func (p *ThemePage) populate() {
	// Seed and wire the Build-declared FontCards first, then the editor chrome
	// groups, then the visual pass and the remaining edit subscriptions.
	installTypoCards(p)
	installEditorTypoCards(p)
	installEditorChrome(p)
	seedThemePageVisuals(p)
	wireColorEdits(p)
	wireAdvancedEdits(p)
}

// installTypoCards builds the specs for the UI text-style FontCards Build
// declares under theme-section-textstyle — one per role, in
// uiTextStyleCatalog order. Each card's family / rem / weight controls are
// seeded from the role's TextStyle and write edits back through themestate; the
// card's remaining controls (padding, colour, sample text) drive its own live
// preview. The editor text-style cards are left to installEditorTypoCards.
func installTypoCards(root core.Widget) {
	lg := themestate.Logical()
	factory := themes.Build(themes.LightTokens()).Tokens // shipped defaults, for clear→revert
	specs := make([]fontCardSpec, 0, len(uiTextStyleCatalog()))
	for _, v := range uiTextStyleCatalog() {
		variant := v.variant
		spec := fontCardSpec{
			id:           "theme-font-" + v.id,
			name:         v.name,
			usage:        uiTextStyleUsage(variant),
			specimen:     uiTextStyleSample(variant),
			seed:         lg.UITextStyles[variant],
			defaultStyle: factory.UITextStyles[variant],
			key:          "ui:" + v.name,
			setFamily: func(tk *theme.Tokens, o fontOption) {
				st := tk.UITextStyles[variant]
				st.Family, st.FontFamily = o.family, o.custom
				tk.UITextStyles[variant] = st
			},
			setRem: func(tk *theme.Tokens, val float64) {
				st := tk.UITextStyles[variant]
				st.Rem = val
				tk.UITextStyles[variant] = st
			},
			setWeight: func(tk *theme.Tokens, n int) {
				st := tk.UITextStyles[variant]
				st.Weight = n
				tk.UITextStyles[variant] = st
			},
			setColor: func(tk *theme.Tokens, c color.RGBA) {
				st := tk.UITextStyles[variant]
				st.Color = c
				tk.UITextStyles[variant] = st
			},
		}
		// The Button and Caption cards preview their role inside a filled Button and
		// a tooltip pill, which paint a contextual on-colour — not the role's own
		// text Color. Bind their colour field to that on-colour token so the swatch
		// matches what the preview shows and edits the token the widget really uses.
		// The archetype also selects the card's preview specimen + control set.
		switch variant {
		case theme.UITextStyleButton:
			spec.archetype = garnishcards.FontArchetypeButton
			spec.colorBinding = &onColorBinding{
				get: func(t theme.Tokens) color.RGBA { return t.OnPrimary },
				set: func(tk *theme.Tokens, c color.RGBA) { tk.OnPrimary = c },
			}
		case theme.UITextStyleCaption:
			spec.archetype = garnishcards.FontArchetypeTooltip
			spec.colorBinding = &onColorBinding{
				get: func(t theme.Tokens) color.RGBA { return t.InverseOnSurface },
				set: func(tk *theme.Tokens, c color.RGBA) { tk.InverseOnSurface = c },
			}
		case theme.UITextStyleOverline:
			spec.archetype = garnishcards.FontArchetypeOverline
		case theme.UITextStylePlaceholder:
			spec.archetype = garnishcards.FontArchetypePlaceholder
		}
		// UI Text cards show Line Spacing: a wrapping Label reads its role's
		// LineSpacing. Single-line previews (Button/Caption/Overline/Placeholder)
		// leave it hidden.
		if spec.archetype == garnishcards.FontArchetypeText {
			spec.setLineSpacing = func(tk *theme.Tokens, val float64) {
				st := tk.UITextStyles[variant]
				st.LineSpacing = val
				tk.UITextStyles[variant] = st
			}
		}
		specs = append(specs, spec)
	}
	installFontCards(root, specs)
}

// installEditorTypoCards is the editor-scale counterpart to installTypoCards:
// it builds the specs for the FontCards Build declares under
// theme-section-editor-textstyle — one per editorTextStyleCatalog role, seeded
// from and wired to the EditorTextStyles token array.
func installEditorTypoCards(root core.Widget) {
	lg := themestate.Logical()
	factory := themes.Build(themes.LightTokens()).Tokens // shipped defaults, for clear→revert
	specs := make([]fontCardSpec, 0, len(editorTextStyleCatalog()))
	for _, v := range editorTextStyleCatalog() {
		variant := v.variant
		spec := fontCardSpec{
			id:           "theme-font-editor-" + v.name,
			name:         v.name,
			usage:        editorTextStyleUsage(variant),
			specimen:     editorTextStyleSample(variant),
			seed:         lg.EditorTextStyles[variant],
			defaultStyle: factory.EditorTextStyles[variant],
			key:          "ed:" + v.name,
			setFamily: func(tk *theme.Tokens, o fontOption) {
				st := tk.EditorTextStyles[variant]
				st.Family, st.FontFamily = o.family, o.custom
				tk.EditorTextStyles[variant] = st
			},
			setRem: func(tk *theme.Tokens, val float64) {
				st := tk.EditorTextStyles[variant]
				st.Rem = val
				tk.EditorTextStyles[variant] = st
			},
			setWeight: func(tk *theme.Tokens, n int) {
				st := tk.EditorTextStyles[variant]
				st.Weight = n
				tk.EditorTextStyles[variant] = st
			},
			setColor: func(tk *theme.Tokens, c color.RGBA) {
				st := tk.EditorTextStyles[variant]
				st.Color = c
				tk.EditorTextStyles[variant] = st
			},
		}
		// Headings and Paragraph preview as running text; Code previews through
		// the editor, which reads this role for every inline span and fenced block.
		if variant == theme.EditorTextStyleCode {
			spec.archetype = garnishcards.FontArchetypeCode
		}
		blockSpacing, lineSpacing := editorRoleSpacingCaps(variant)
		if lineSpacing {
			spec.setLineSpacing = func(tk *theme.Tokens, val float64) {
				st := tk.EditorTextStyles[variant]
				st.LineSpacing = val
				tk.EditorTextStyles[variant] = st
			}
		}
		if blockSpacing {
			spec.setSpaceBefore = func(tk *theme.Tokens, n int) {
				st := tk.EditorTextStyles[variant]
				st.SpaceBefore = n
				tk.EditorTextStyles[variant] = st
			}
			spec.setSpaceAfter = func(tk *theme.Tokens, n int) {
				st := tk.EditorTextStyles[variant]
				st.SpaceAfter = n
				tk.EditorTextStyles[variant] = st
			}
		}
		specs = append(specs, spec)
	}
	installFontCards(root, specs)
}

// installEditorChrome seeds and wires the editor-colours group and the
// code-block spacing group Build declares after the editor font cards in
// theme-section-editor-textstyle. Link colour is a Tokens field; the strike,
// code fill / edge and blockquote bar live in EditorStyles, which themestate
// keeps as EditorChrome so the edit is undoable and persisted with the Tokens.
// Every control therefore writes through themestate (an undo step plus a save)
// and survives a restart.
func installEditorChrome(root core.Widget) {
	lg := themestate.Logical()
	ch := themestate.LogicalEditorChrome()
	pick := func(set, fallback color.RGBA) color.RGBA {
		if set.A != 0 {
			return set
		}
		return fallback
	}
	// The groups keep the cards' width and the headers their weight, as the
	// old composition helper set them.
	group := func(id string) {
		if g, ok := core.FindByID(root, id).(*inputs.Container); ok {
			g.Hints.Max.W = garnishcards.FontCardMaxW
		}
		if hdr, ok := core.FindByID(root, id+"-hdr").(*inputs.Label); ok {
			hdr.SetFontWeight(600)
		}
	}
	group("theme-editor-colours")
	group("theme-editor-blockspacing")
	// write applies one edit through the themestate entry point that owns the
	// field: EditTokens for a Tokens colour, EditEditorChrome for an EditorStyles one.
	colourField := func(id string, seed color.RGBA, write func(color.RGBA)) {
		cf, ok := core.FindByID(root, id).(*inputs.ColorField)
		if !ok {
			return
		}
		cf.SetColor(seed)
		cf.SubscribeChanged(write)
	}
	chrome := func(set func(*themestate.EditorChrome, color.RGBA)) func(color.RGBA) {
		return func(c color.RGBA) {
			reportThemeSaveError(themestate.EditEditorChrome("", func(e *themestate.EditorChrome) { set(e, c) }))
		}
	}
	colourField("theme-editor-colour-link", lg.LinkText, func(c color.RGBA) {
		reportThemeSaveError(themestate.EditTokens(func(tk *theme.Tokens) { tk.LinkText = c }))
	})
	colourField("theme-editor-colour-strike", ch.StrikethroughText,
		chrome(func(e *themestate.EditorChrome, c color.RGBA) { e.StrikethroughText = c }))
	colourField("theme-editor-colour-codebg", pick(ch.CodeBackground, lg.SurfaceHighest),
		chrome(func(e *themestate.EditorChrome, c color.RGBA) { e.CodeBackground = c }))
	colourField("theme-editor-colour-codeborder", pick(ch.CodeBorder, lg.OutlineVariant),
		chrome(func(e *themestate.EditorChrome, c color.RGBA) { e.CodeBorder = c }))
	colourField("theme-editor-colour-quotebar", ch.BlockquoteBar,
		chrome(func(e *themestate.EditorChrome, c color.RGBA) { e.BlockquoteBar = c }))

	numField := func(id string, v int, set func(*themestate.EditorChrome, int)) {
		in, ok := core.FindByID(root, id).(*inputs.NumberInput)
		if !ok {
			return
		}
		in.SetValue(float64(v))
		in.SubscribeChanged(func(val float64) {
			reportThemeSaveError(themestate.EditEditorChrome(id, func(e *themestate.EditorChrome) { set(e, int(val)) }))
		})
		persistOnBlur(in)
	}
	numField("theme-editor-code-padding", ch.CodeBlockPadding,
		func(e *themestate.EditorChrome, n int) { e.CodeBlockPadding = n })
	numField("theme-editor-code-radius", ch.CodeBlockRadius,
		func(e *themestate.EditorChrome, n int) { e.CodeBlockRadius = n })
}

// editorRoleSpacingCaps reports which per-role spacing controls apply to an
// editor text role: blockSpacing (before/after air) on block-level roles —
// paragraph and headings; lineSpacing on the same roles, which the editor wraps
// and line-spaces. Code gets neither (code blocks use Paragraph spacing), so its
// card shows no dead spacing control.
func editorRoleSpacingCaps(v theme.EditorTextStyleVariant) (blockSpacing, lineSpacing bool) {
	switch v {
	case theme.EditorTextStyleParagraph,
		theme.EditorTextStyleH1, theme.EditorTextStyleH2, theme.EditorTextStyleH3,
		theme.EditorTextStyleH4, theme.EditorTextStyleH5, theme.EditorTextStyleH6:
		return true, true
	}
	return false, false
}

// fontCardSpec describes one role's FontCard: the card's id in Build, its
// display name, the "when to use this role" sample text, the style to seed its
// controls from, and the four token setters its controls write through. Shared
// by the UI and editor scales.
type fontCardSpec struct {
	// id is the card's id in Build: theme-font-<Role> / theme-font-editor-<Role>.
	id    string
	name  string
	usage string
	// specimen is the sample text a Text-archetype card previews (role-specific,
	// so each card shows representative text rather than a shared placeholder).
	specimen string
	seed     theme.TextStyle
	// defaultStyle is the role's factory-default TextStyle (a freshly-built
	// theme). The family picker's clear ✕ reverts the role to this family — a
	// font role always has a family, so "clear" means "reset to default", not
	// "none". Zero value falls back to the default sans.
	defaultStyle theme.TextStyle
	key          string
	// archetype selects the card's preview specimen + control set, applied as the
	// matching FontCard catalog variant; it defaults to Text.
	archetype garnishcards.FontArchetype
	setFamily func(*theme.Tokens, fontOption)
	setRem    func(*theme.Tokens, float64)
	setWeight func(*theme.Tokens, int)
	setColor  func(*theme.Tokens, color.RGBA)
	// setLineSpacing / setSpaceBefore / setSpaceAfter, when non-nil, connect the
	// card's Line Spacing and Top/Bottom Padding controls to the role's
	// per-role TextStyle fields. Line spacing is set for UI Text cards (a
	// wrapping Label reads its role's LineSpacing) and for editor wrapping
	// roles; before/after block air only on block-level editor roles. Inline
	// and single-line-preview UI roles leave them nil so no control is dead.
	setLineSpacing func(*theme.Tokens, float64)
	setSpaceBefore func(*theme.Tokens, int)
	setSpaceAfter  func(*theme.Tokens, int)
	// colorBinding, when non-nil, redirects the colour field away from the role's
	// own TextStyle.Color to the token its preview actually paints — used by cards
	// whose preview shows a contextual on-colour (filled Button → On Primary,
	// Caption tooltip → Inverse On Surface). The field seeds from get and writes
	// through set; decorateFontCardPreview drives the preview widget's text colour
	// from the field so swatch and preview agree.
	colorBinding *onColorBinding
}

// onColorBinding redirects a card's colour field to an on-colour token (rather
// than the role's TextStyle.Color), so a card whose preview paints a contextual
// on-colour edits that token and stays in sync with what it shows.
type onColorBinding struct {
	get func(theme.Tokens) color.RGBA
	set func(*theme.Tokens, color.RGBA)
}

// fitFontCardHeader lifts a FontCard's width cap just far enough for its
// header row (role name, archetype pill, size badge) to show at the natural
// width of its text. The cap is FontCardMaxW; a header whose text measures a
// pixel wider than the card's inner width (the Placeholder card's header is
// 202 px against 201) would otherwise clip the role name. A card whose header
// fits keeps the cap, so only the cards that need it widen. It runs from
// seedThemePageVisuals, after the size badge holds its text, and again on
// every reseed, so the width follows the badge.
func fitFontCardHeader(card *garnishcards.FontCard) {
	head := core.FindByID(card, "fc-head")
	vl, ok := card.LayoutEngine().(*layout.VerticalLayout)
	if head == nil || !ok {
		return
	}
	need := head.Measure(render.Constraints{MaxW: 1 << 16, MaxH: 1 << 16}).W +
		vl.InnerPadding.Left + vl.InnerPadding.Right
	card.Hints.Max.W = max(garnishcards.FontCardMaxW, need)
}

// installFontCards seeds and wires the FontCards Build declares — one per
// spec, resolved by id. Build owns the cards, their order, their archetypes
// and the wrap layout; this seeds each card from its style and subscribes its
// controls so edits write back through themestate.
func installFontCards(root core.Widget, specs []fontCardSpec) {
	lg := themestate.Logical()
	fopts := fontOptions()
	famLabels := make([]string, len(fopts))
	for i, o := range fopts {
		famLabels[i] = o.label
	}

	for _, s := range specs {
		card, ok := core.FindByID(root, s.id).(*garnishcards.FontCard)
		if !ok {
			continue
		}
		card.SetRoleName(s.name)
		seedFontCard(card, s.seed, lg, fopts, famLabels)
		if top := card.SampleTop(); top != nil {
			top.SetText(s.usage)
		}
		// A colour-bound card edits the token its preview paints, not the role's
		// own TextStyle.Color; seed the swatch from that token and route edits to it.
		setColor := s.setColor
		if s.colorBinding != nil {
			setColor = s.colorBinding.set
			if cf := card.ColorField(); cf != nil {
				cf.SetColor(s.colorBinding.get(lg))
			}
		}
		defaultIdx := selectedFontIndex(fopts, s.defaultStyle) // family the clear ✕ reverts to
		wireFontCard(card, s.key, fopts, defaultIdx, s.setFamily, s.setRem, s.setWeight, setColor, func() { seedThemePageVisuals(root) })
		wireBlockSpacing(card, s)
		if s.setLineSpacing != nil {
			showLineSpacingControl(card, s.seed, s.key, s.setLineSpacing)
		}
		// Build applied the archetype as the matching FontCard catalog variant;
		// a reset catalog (a test, or a host that clears it) never got it, so a
		// card whose archetype differs takes the typed call. This never re-wires
		// a card Build already reshaped.
		if card.Archetype() != s.archetype {
			card.SetArchetype(s.archetype)
		}
		card.SetSpecimenText(s.specimen)
		// Keep the header size badge in step with the size control.
		if rem := card.SizeRemInput(); rem != nil {
			card.SetSizeBadge(rem.Value())
			rem.SubscribeChanged(func(v float64) { card.SetSizeBadge(v) })
		}
	}
}

// seedFontCard fills one card's family / rem / weight controls from ts, clamping
// each control's range so a card edits a role exactly as the page always did.
func seedFontCard(card *garnishcards.FontCard, ts theme.TextStyle, lg theme.Tokens, fopts []fontOption, famLabels []string) {
	if fp := card.FamilyPicker(); fp != nil {
		fp.SetOptions(famLabels)
		fp.SetSelected(selectedFontIndex(fopts, ts), true)
		fp.RenderRow = fontPreviewRenderRow(fopts)
	}
	if cf := card.ColorField(); cf != nil {
		cf.SetColor(ts.Color)
	}
	if rem := card.SizeRemInput(); rem != nil {
		rem.SetSize(theme.TextInputSizeSmall)
		rem.Decimals = 2
		rem.Step = 0.05
		rem.SetRange(0.1, 10)
		r0 := ts.Rem
		if r0 == 0 && lg.BaseFontSize > 0 {
			r0 = float64(ts.FontSize) / float64(lg.BaseFontSize) // legacy absolute size
		}
		rem.SetValue(r0)
	}
	if wt := card.WeightInput(); wt != nil {
		wt.SetSize(theme.TextInputSizeSmall)
		wt.Step = 100
		wt.SetRange(100, 900)
		w0 := ts.Weight
		if w0 == 0 {
			if ts.Bold {
				w0 = 700
			} else {
				w0 = 400
			}
		}
		wt.SetValue(float64(w0))
	}
}

// wireBlockSpacing connects a card's Top / Bottom padding inputs to the role's
// before/after block air (TextStyle.SpaceBefore / SpaceAfter) — the space above
// and below a paragraph / heading / code block in the document editor. Only
// roles whose spec carries the setters (block-level editor roles) are wired;
// for the rest the padding inputs keep their preview-only behaviour. Seeded
// from the role's style and persisted on blur, like the other typography
// controls.
func wireBlockSpacing(card *garnishcards.FontCard, s fontCardSpec) {
	if top := card.TopPaddingInput(); top != nil && s.setSpaceBefore != nil {
		top.SetValue(float64(s.seed.SpaceBefore))
		top.SubscribeChanged(func(v float64) {
			reportThemeSaveError(themestate.EditTokensCoalesced("space-before:"+s.key, func(tk *theme.Tokens) {
				s.setSpaceBefore(tk, int(v))
			}))
		})
		persistOnBlur(top)
	}
	if bot := card.BottomPaddingInput(); bot != nil && s.setSpaceAfter != nil {
		bot.SetValue(float64(s.seed.SpaceAfter))
		bot.SubscribeChanged(func(v float64) {
			reportThemeSaveError(themestate.EditTokensCoalesced("space-after:"+s.key, func(tk *theme.Tokens) {
				s.setSpaceAfter(tk, int(v))
			}))
		})
		persistOnBlur(bot)
	}
}

// showLineSpacingControl reveals the card's Build-declared "Line Spacing"
// input, seeded from the role's line-height multiple and persisted on blur. The
// value is a multiple of the natural line height (1.0 = natural, 1.5 = roomy);
// a wrapping Label reads it per role, so it is shown on UI Text cards as well
// as on the editor wrapping roles.
func showLineSpacingControl(card *garnishcards.FontCard, seed theme.TextStyle, key string, set func(*theme.Tokens, float64)) {
	in, ok := core.FindByID(card, "line-spacing").(*inputs.NumberInput)
	if !ok {
		return
	}
	v := seed.LineSpacing
	if v <= 0 {
		v = 1.0
	}
	in.SetValue(v)
	in.SetVisible(true)
	in.SubscribeChanged(func(val float64) {
		reportThemeSaveError(themestate.EditTokensCoalesced("linespacing:"+key, func(tk *theme.Tokens) { set(tk, val) }))
	})
	persistOnBlur(in)
}

// wireFontCard subscribes one card's family / rem / weight controls to
// themestate, routing each edit through the supplied role setters. The
// family picker emits a display name; it is matched back to a fontOption by
// label so bundled and custom fonts both resolve.
//
// reseed re-applies the page's derived visuals (seedThemePageVisuals) after a
// discrete commit, so views that read these tokens — notably the colour ramps,
// whose captions paint in an on-colour and the Button type style — refresh live
// instead of going stale until the next structural mutation.
func wireFontCard(card *garnishcards.FontCard, key string, fopts []fontOption, defaultIdx int,
	setFamily func(*theme.Tokens, fontOption),
	setRem func(*theme.Tokens, float64),
	setWeight func(*theme.Tokens, int),
	setColor func(*theme.Tokens, color.RGBA),
	reseed func(),
) {
	if fp := card.FamilyPicker(); fp != nil {
		fp.SubscribeChanged(func(name string) {
			// The clear ✕ emits an empty name. A font role always has a family,
			// so "clear" reverts to the role's shipped default and re-shows it
			// rather than leaving the picker blank.
			if name == "" {
				if defaultIdx >= 0 && defaultIdx < len(fopts) {
					reportThemeSaveError(themestate.EditTokens(func(tk *theme.Tokens) { setFamily(tk, fopts[defaultIdx]) }))
					fp.SetSelected(defaultIdx, true)
					reseed()
				}
				return
			}
			o := pickFontOption(fopts, name)
			reportThemeSaveError(themestate.EditTokens(func(tk *theme.Tokens) { setFamily(tk, o) }))
			reseed()
		})
	}
	if cf := card.ColorField(); cf != nil {
		// The colour field commits discretely (dialog OK), not per keystroke, so
		// it persists immediately like the colour tiles, and re-seeds so any ramp
		// caption painted in this on-colour updates at once.
		cf.SubscribeChanged(func(c color.RGBA) {
			reportThemeSaveError(themestate.EditTokens(func(tk *theme.Tokens) { setColor(tk, c) }))
			reseed()
		})
	}
	if rem := card.SizeRemInput(); rem != nil {
		rem.SubscribeChanged(func(val float64) {
			reportThemeSaveError(themestate.EditTokensCoalesced("typo-rem:"+key, func(tk *theme.Tokens) { setRem(tk, val) }))
		})
		persistOnBlur(rem)
		rem.SubscribeBlurred(reseed)
	}
	if wt := card.WeightInput(); wt != nil {
		wt.SubscribeChanged(func(val float64) {
			reportThemeSaveError(themestate.EditTokensCoalesced("typo-weight:"+key, func(tk *theme.Tokens) { setWeight(tk, int(val)) }))
		})
		persistOnBlur(wt)
		wt.SubscribeBlurred(reseed)
	}
}

// persistOnBlur flushes the theme to disk when n loses focus. Keyed
// (per-keystroke) NumberInput edits apply live but skip the per-character
// write; this saves the final value once the user moves off the field.
func persistOnBlur(n *inputs.NumberInput) {
	if n != nil {
		n.SubscribeBlurred(func() { reportThemeSaveError(themestate.Save()) })
	}
}

// PreviewThemePage seeds a materialized Theme-page tree — e.g. the one the
// garnish designer builds on its canvas when editing theme_page.glimmer.go —
// with each control's display value (label, on-color, fill, variant, numeric
// value) from the current theme, plus the header/section styling. The runtime
// populate doesn't run on the designer canvas (it constructs nodes from the doc,
// not via NewThemePage), so without this the controls render blank and unseeded.
// Visual only — no edit subscriptions or scroll wrapping. Safe to call on any
// root that contains the theme controls by id.
func PreviewThemePage(root core.Widget) { seedThemePageVisuals(root) }

// seedThemePageVisuals sets the static display values that Build can't carry
// (theme colors and numeric values are derived, not literals): header/
// subtitle/section styling, each color tile's label/on-color/fill, and each
// advanced control's variant, range, and current value. Looked up under root by
// id, so it works on either the live page or the designer canvas.
func seedThemePageVisuals(root core.Widget) {
	tok := theme.Active().Tokens
	lg := themestate.Logical()

	if hdr, ok := core.FindByID(root, "theme-page-header").(*core.BaseWidget); ok {
		bg := tok.SurfaceHigh
		hdr.SetStyle(&render.Style{
			BackgroundColor: &bg,
			Padding: render.Box{
				Left: tok.Space(4), Right: tok.Space(4),
				Top: tok.Space(3), Bottom: tok.Space(3),
			},
		})
	}
	// The page title's Headline role is declared in Build
	// (theme_page.glimmer.go), so the designer shows the real value.
	if subtitle, ok := core.FindByID(root, "theme-page-subtitle").(*inputs.Label); ok {
		subtitle.Typography = theme.UITextStyleLabel
		fg := tok.OnSurfaceVariant
		subtitle.SetStyle(&render.Style{TextColor: &fg})
	}
	for _, id := range []string{
		"theme-section-accent-hdr",
		"theme-section-surfaces-hdr", "theme-section-utility-hdr",
		"theme-section-motion-hdr",
		"theme-section-textstyle-hdr", "theme-section-editor-textstyle-hdr",
		"theme-section-shape-hdr",
	} {
		lbl, ok := core.FindByID(root, id).(*inputs.Label)
		if !ok {
			continue
		}
		lbl.Typography = theme.UITextStyleTitle
		fg := tok.OnSurface
		// Breathing room above each section so the heading reads as a divider
		// rather than crowding the row above it.
		lbl.SetStyle(&render.Style{
			TextColor: &fg,
			Padding:   render.Box{Top: tok.Space(4), Bottom: tok.Space(1)},
		})
		// A visible help icon after the title, with the tooltip Build declares
		// beside the header. AttachTo wires hover and focus on the anchor and
		// is a no-op on a second attach to the same anchor, so re-seeding is
		// safe.
		if tip, ok := core.FindByID(root, id+"-tip").(*inputs.ToolTip); ok {
			lbl.EndIconName = "help"
			tip.MaxWidth = 360
			tip.AttachTo(lbl)
		}
	}
	// The designer canvas (PreviewThemePage) shows each Build-declared card's
	// role name; the runtime passes seed it through the specs instead.
	for _, v := range uiTextStyleCatalog() {
		if c, ok := core.FindByID(root, "theme-font-"+v.id).(*garnishcards.FontCard); ok {
			c.SetRoleName(v.name)
			fitFontCardHeader(c)
		}
	}
	for _, v := range editorTextStyleCatalog() {
		if c, ok := core.FindByID(root, "theme-font-editor-"+v.name).(*garnishcards.FontCard); ok {
			c.SetRoleName(v.name)
			fitFontCardHeader(c)
		}
	}

	// Sections carry content padding only — no outer frame. Their tiles and
	// cards (ColorPair, ColorRamp, FontCard) are already self-contained
	// bordered cards, so a frame around them is a redundant box. Styled here
	// (not in Build) since the tokens are derived.
	sectionPad := render.Box{
		Left: tok.Space(3), Right: tok.Space(3),
		Top: tok.Space(2), Bottom: tok.Space(3),
	}
	for _, id := range []string{
		"theme-section-accent", "theme-section-surfaces", "theme-section-utility",
		"theme-section-motion", "theme-section-shape",
		"theme-section-textstyle", "theme-section-editor-textstyle",
	} {
		if box, ok := core.FindByID(root, id).(*core.BaseWidget); ok {
			box.SetStyle(&render.Style{Padding: sectionPad})
		}
	}

	// Label, colors, and fill come from the theme (derived, not literals).
	// Size/stretch are baked into Build (the doc) so the designer's CanvasNodes
	// pick them up at materialize time.
	for _, role := range colorRoles() {
		tile, ok := core.FindByID(root, "theme-cp-"+role.key).(*garnishcards.ColorPair)
		if !ok {
			continue
		}
		tile.SetSize(themePairTileW, themePairTileH)
		tile.SetLabel(role.label)
		tile.SetBaseTooltip(role.label + " — " + role.desc)
		tile.SetLabelColor(role.fg(lg)) // single tile: legible caption, no On swatch
		tile.SetBase(role.get(lg))
	}
	// Each role pair is one ColorPair tile: the base token fills it, while the
	// "on" colour is sampled by the leading swatch and tints the label.
	for _, pair := range colorPairs() {
		tile, ok := core.FindByID(root, "theme-cp-"+pair.key).(*garnishcards.ColorPair)
		if !ok {
			continue
		}
		tile.SetSize(themePairTileW, themePairTileH)
		tile.SetLabel(pair.label)
		tile.SetBaseTooltip(pair.label + " — " + pair.bgDesc)
		tile.SetOnTooltip("On " + pair.label + " — " + pair.fgDesc)
		tile.SetBase(pair.bgGet(lg))
		tile.SetOn(pair.fgGet(lg))
	}
	// Each colour family is one ColorRamp: the editable Base stop plus its
	// derived tones (read-only), laid out dark→light.
	for _, f := range colorFamilies() {
		ramp, ok := core.FindByID(root, "theme-ramp-"+f.key).(*widgets.ColorRamp)
		if !ok {
			continue
		}
		// A seedless family has no Base row to carry its name, so the header is
		// the only thing identifying it.
		ramp.SetFamily(f.label, f.baseGet != nil)
		ramp.SetStops(rampStops(f, lg))
		// No vertical stretch: each ramp stays its intrinsic height so every swatch
		// is the same fixed size. Columns end up ragged (a short family is short)
		// rather than ballooning a few tones to fill the tallest column.
		ramp.SetStretch(0, 0)
	}

	// Corner-shape dropdown: pick the app-wide shape role (Tokens.Shape). The
	// option order mirrors shapeRoles(); a current value outside the four
	// user-pickable roles (e.g. ShapeInherit) falls back to Soft.
	if combo, ok := core.FindByID(root, "theme-shape-combo").(*inputs.ComboBox); ok {
		combo.SetOptions(shapeRoleLabels())
		combo.SetSelected(shapeRoleIndex(tok.Shape), true)
	}

	seedAdvancedVisuals(root, lg)
}

// shapeRoles is the ordered set of user-pickable corner-shape roles, paired with
// shapeRoleLabels by index. render.ShapeInherit is deliberately excluded — it's
// the "follow the theme" sentinel, not a choice the user makes here.
func shapeRoles() []render.ShapeRole {
	return []render.ShapeRole{render.Sharp, render.Soft, render.Pill}
}

func shapeRoleLabels() []string { return []string{"Sharp", "Soft", "Pill"} }

// shapeRoleIndex maps a Tokens.Shape value to its dropdown index, defaulting to
// the Soft index when the value isn't one of the pickable roles.
func shapeRoleIndex(s render.ShapeRole) int {
	for i, r := range shapeRoles() {
		if r == s {
			return i
		}
	}
	return 1 // Soft
}

// rampStops turns a colorFamily into the ColorRamp's stops:
//
//  1. the Seed — pinned first, unless the family is seed-in-place (Surface),
//     where it sorts into the elevation ladder at its own luma position;
//  2. the read-only derived tones, ordered dark→light;
//  3. the independent (editable) tones in the bottom group.
//
// A real interactive fill (the seed and any resting fill that is not itself a
// state, a nested child, an on-colour, or a non-fill utility role) is marked
// Reactive: the swatch shows hover / pressed / active live and follows the
// disabled-preview toggle, replacing the old Hover / Pressed / Disabled slivers.
func rampStops(f colorFamily, lg theme.Tokens) []widgets.ColorRampStop {
	var stops []widgets.ColorRampStop

	// Seed. Pinned first in a normal family; folded into the ladder (below) when
	// the family is seed-in-place. A seedless family (Status, Utility) has none.
	var seed *widgets.ColorRampStop
	if f.baseGet != nil {
		seedLabel := f.label
		if f.baseLabel != "" {
			seedLabel = f.baseLabel
		}
		s := widgets.ColorRampStop{
			Color: f.baseGet(lg), Label: seedLabel, Usage: f.baseUse,
			On: f.baseOn(lg), HasOn: true, Editable: true, Seed: true, Reactive: true,
		}
		if f.badgeBg != nil && f.badgeFg != nil {
			s.BadgeBg, s.BadgeFg = f.badgeBg(lg), f.badgeFg(lg)
		}
		seed = &s
		if !f.seedInPlace {
			stops = append(stops, s)
		}
	}

	// Derived (read-only) tones, kept in their authored elevation order (Container
	// → Low → High → Highest). Independent tones are held back. A seed-in-place
	// family splices its seed in after seedAfterLabel so the editable tone sits at
	// its true elevation rung rather than wherever its measured luminance lands.
	//
	// A read-only child of an independent tone (a categorical slot's Soft)
	// stays with its parent in the independent group, so it renders nested
	// under the tone it derives from.
	var built theme.Tokens
	for _, d := range f.derived {
		if d.usageFn != nil {
			built = themes.Build(lg).Tokens
			break
		}
	}
	usage := func(d derivedTone) string {
		if d.usageFn != nil {
			return d.usageFn(lg, built)
		}
		return d.usage
	}
	var derived []widgets.ColorRampStop
	var independent []derivedTone
	for i, d := range f.derived {
		if d.editable || (d.child && i > 0 && f.derived[i-1].editable) {
			independent = append(independent, d)
			continue
		}
		derived = append(derived, widgets.ColorRampStop{
			Color: d.get(lg), Label: d.label, Usage: usage(d), On: d.on(lg), HasOn: true,
			Child:    d.child,
			Reactive: !d.narrow && !d.noStates && !d.child,
		})
	}
	if f.seedInPlace && seed != nil {
		at := 0 // before the whole ladder unless a rung is named
		for i, d := range derived {
			if d.Label == f.seedAfterLabel {
				at = i + 1
				break
			}
		}
		derived = append(derived[:at:at], append([]widgets.ColorRampStop{*seed}, derived[at:]...)...)
	}
	stops = append(stops, derived...)

	// Independent (editable) tones — keyed so an edit routes to just that token.
	// A genuine fill reacts (a seedless family's severity fills, Surface Variant);
	// an on-colour child or a non-fill utility role opts out via noStates.
	for _, d := range independent {
		key := ""
		if d.editable {
			key = d.label
		}
		stops = append(stops, widgets.ColorRampStop{
			Color: d.get(lg), Label: d.label, Usage: usage(d),
			On: d.on(lg), HasOn: true, Editable: d.editable, Key: key,
			Child:    d.child,
			Reactive: !d.noStates && !d.child,
		})
	}
	return stops
}

// seedAdvancedVisuals seeds the spacing / sizing / motion NumberInputs and
// the base-font row from the logical tokens. The type-scale cards are seeded
// by installFontCards instead.
func seedAdvancedVisuals(root core.Widget, lg theme.Tokens) {
	for _, f := range advancedIntFields() {
		seedIntRow(root, f, "theme-dim-"+f.name, lg)
	}
	seedIntRow(root, baseFontField(), "theme-base-font", lg)
}

// seedIntRow seeds the numeric input found under prefix: its size, clamp
// range, and current value. The label and helper text (unit) are set in Build.
func seedIntRow(root core.Widget, f intField, prefix string, lg theme.Tokens) {
	if in, ok := core.FindByID(root, prefix+"-in").(*inputs.NumberInput); ok {
		in.SetSize(theme.TextInputSizeSmall)
		if f.max > 0 {
			in.SetRange(float64(f.min), float64(f.max))
		}
		in.SetValue(float64(f.get(lg)))
	}
}

// wireColorEdits subscribes each color tile's picker so edits flow to
// themestate. Tokens are solid colors, so only the fill's Color is written back.
// Paired tiles write both the background (base) and the foreground ("on") token.
func wireColorEdits(root core.Widget) {
	for _, role := range colorRoles() {
		tile, ok := core.FindByID(root, "theme-cp-"+role.key).(*garnishcards.ColorPair)
		if !ok {
			continue
		}
		set := role.set
		tile.SubscribeBaseChanged(func(c color.RGBA) {
			reportThemeSaveError(themestate.EditTokens(func(tk *theme.Tokens) { set(tk, c) }))
			seedThemePageVisuals(root)
		})
	}
	for _, pair := range colorPairs() {
		bgSet, fgSet := pair.bgSet, pair.fgSet
		tile, ok := core.FindByID(root, "theme-cp-"+pair.key).(*garnishcards.ColorPair)
		if !ok {
			continue
		}
		tile.SubscribeBaseChanged(func(c color.RGBA) {
			reportThemeSaveError(themestate.EditTokens(func(tk *theme.Tokens) { bgSet(tk, c) }))
			seedThemePageVisuals(root)
		})
		tile.SubscribeOnChanged(func(c color.RGBA) {
			reportThemeSaveError(themestate.EditTokens(func(tk *theme.Tokens) { fgSet(tk, c) }))
			seedThemePageVisuals(root)
		})
	}
	// A ramp edits only its Base; the cascade recomputes the family's derived
	// tones from that Base and writes them back. Re-seeding the page then pushes
	// the recomputed tones into every ramp stop and tile, so editing Primary
	// visibly updates all of its derived colors (container, inverse, state
	// slivers), not just the Base swatch.
	for _, f := range colorFamilies() {
		fam := f
		ramp, ok := core.FindByID(root, "theme-ramp-"+fam.key).(*widgets.ColorRamp)
		if !ok {
			continue
		}
		if fam.baseGet != nil { // seedless families (Status) have no cascade
			ramp.SubscribeBaseChanged(func(c color.RGBA) {
				reportThemeSaveError(themestate.EditTokens(func(tk *theme.Tokens) {
					fam.baseSet(tk, c)
					fam.recompute(tk, c)
				}))
				seedThemePageVisuals(root)
			})
		}
		// Independent (editable, non-seed) tones write only their own token — no
		// cascade — keyed by the derived tone's label.
		setters := map[string]func(*theme.Tokens, color.RGBA){}
		for _, d := range fam.derived {
			if d.editable && d.set != nil {
				setters[d.label] = d.set
			}
		}
		ramp.SubscribeIndependentEdited(func(e widgets.StopEdit) {
			set, ok := setters[e.Key]
			if !ok {
				return
			}
			reportThemeSaveError(themestate.EditTokens(func(tk *theme.Tokens) { set(tk, e.Color) }))
			seedThemePageVisuals(root)
		})
	}
}

// resetCategoricalSlot writes categorical palette slot slot's default hue
// (the slot's reset in categoricalFamily) as one undo step and re-seeds the
// page. It is the wire of the "Reset <n>" buttons Build declares
// (theme-cat-reset-<n>, n = slot+1); a slot outside the palette does nothing.
func (p *ThemePage) resetCategoricalSlot(slot int) {
	i := 0
	for _, d := range categoricalFamily().derived {
		if d.reset == nil {
			continue
		}
		if i == slot {
			reportThemeSaveError(themestate.EditTokens(d.reset))
			seedThemePageVisuals(p)
			return
		}
		i++
	}
}

// wireAdvancedEdits subscribes every advanced control's edits to themestate.
// Numeric edits coalesce per key so a burst of keystrokes is one undo step.
func wireAdvancedEdits(root core.Widget) {
	for _, f := range advancedIntFields() {
		field := f
		if in, ok := core.FindByID(root, "theme-dim-"+field.name+"-in").(*inputs.NumberInput); ok {
			in.SubscribeChanged(func(val float64) {
				reportThemeSaveError(themestate.EditTokensCoalesced("dim:"+field.name, func(tk *theme.Tokens) { field.set(tk, int(val)) }))
			})
			persistOnBlur(in)
		}
	}
	bf := baseFontField()
	if in, ok := core.FindByID(root, "theme-base-font-in").(*inputs.NumberInput); ok {
		in.SubscribeChanged(func(val float64) {
			reportThemeSaveError(themestate.EditTokensCoalesced("dim:BaseFontSize", func(tk *theme.Tokens) { bf.set(tk, int(val)) }))
		})
		persistOnBlur(in)
	}

	// Corner-shape dropdown sets the app-wide Tokens.Shape; general widgets that
	// don't pin their own shape follow it automatically.
	if combo, ok := core.FindByID(root, "theme-shape-combo").(*inputs.ComboBox); ok {
		combo.SubscribeChanged(func(e inputs.ComboChangeEvent) {
			roles := shapeRoles()
			if e.Index < 0 || e.Index >= len(roles) {
				return
			}
			reportThemeSaveError(themestate.EditTokens(func(tk *theme.Tokens) { tk.Shape = roles[e.Index] }))
		})
	}
}
