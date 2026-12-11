package pagecheck

import (
	"fmt"
	"strings"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Button emphasis and icon-use rules (docs/kb/conformance/buttons.md). They
// read the materialized, previewed, laid-out tree, so each button's variant is
// the resolved one (including what a ButtonGroup stamped) and its bounds are
// real. They see what Build() declares, not buttons built in Go wire code.
//
// Definitions, used exactly by every check below:
//
//   - A button is a visible widget whose concrete type is *inputs.Button
//     (derived widgets such as Chip and FAB are other types and are not
//     buttons here), whose variant is not Tab or Nav. A widget inside an
//     invisible ancestor is not visible.
//   - Grouped: the button's parent is an *inputs.ButtonGroup, or it is inside
//     an *inputs.Toolbar. A group is one control with its own selection model.
//   - Icon-only: IsIconOnly() reports true and the label text is empty.
//     Labelled: the label text is not empty.
//   - Contained: the variant is Filled, Outlined or Elevated (it paints a
//     container).
//   - Siblings: visible buttons sharing one direct parent.
//   - Repeated: at least two other visible buttons in the same document carry
//     the same label text and the same variant and do not share this button's
//     parent (the shape a stamped row or card template produces after
//     preview).
//   - Command row: a parent with a horizontal linear layout holding three or
//     more visible, ungrouped buttons.
//   - Normalised label: lower-cased, surrounding space trimmed, a trailing "…"
//     or "..." removed (conformance.NormaliseLabel).

// buttonAreaBudget is the largest share of the laid-out page area that
// visible, ungrouped Filled buttons may cover together: 0.02 is about three
// medium buttons on the 1000×700 default page.
const buttonAreaBudget = 0.02

// buttonSite is one button (per the definitions above) with the context the
// rules read.
type buttonSite struct {
	b         *inputs.Button
	parent    core.Widget
	variant   theme.ButtonVariant
	grouped   bool
	inToolbar bool
}

func (s buttonSite) labelled() bool { return strings.TrimSpace(s.b.Text) != "" }
func (s buttonSite) iconOnly() bool { return s.b.IsIconOnly() && !s.labelled() }
func (s buttonSite) filled() bool   { return s.variant == theme.ButtonFilled }
func (s buttonSite) contained() bool {
	switch s.variant {
	case theme.ButtonFilled, theme.ButtonOutlined, theme.ButtonElevated:
		return true
	}
	return false
}

// builtinButtonVariants maps the built-in variant names a VariantName can
// carry to the typed enum; VariantName wins over Variant, as in glimmer.
var builtinButtonVariants = map[string]theme.ButtonVariant{
	"Filled": theme.ButtonFilled, "Outlined": theme.ButtonOutlined,
	"Elevated": theme.ButtonElevated, "Text": theme.ButtonText,
	"Tab": theme.ButtonTab, "Icon": theme.ButtonIcon, "Nav": theme.ButtonNav,
	"Close": theme.ButtonClose, "Step": theme.ButtonStep,
}

// resolvedVariant is the variant the button renders with: a built-in
// VariantName, else the typed Variant (a custom variant's overrides land on
// the typed fields).
func resolvedVariant(b *inputs.Button) theme.ButtonVariant {
	if v, ok := builtinButtonVariants[b.VariantName]; ok {
		return v
	}
	return b.Variant
}

// buttonPage is every button of one document, in tree order, with the
// per-parent and per-label indexes the rules share.
type buttonPage struct {
	sites    []buttonSite
	parents  []core.Widget                  // first-seen order
	byParent map[core.Widget][]buttonSite   // Siblings
	byShape  map[string]map[core.Widget]int // label+variant -> parent -> count
}

func collectButtons(root core.Widget) *buttonPage {
	p := &buttonPage{byParent: map[core.Widget][]buttonSite{}, byShape: map[string]map[core.Widget]int{}}
	var visit func(w, parent core.Widget, inToolbar bool)
	visit = func(w, parent core.Widget, inToolbar bool) {
		if w == nil || !w.Base().IsVisible() {
			return
		}
		if b, ok := w.(*inputs.Button); ok && parent != nil {
			v := resolvedVariant(b)
			if v != theme.ButtonTab && v != theme.ButtonNav {
				_, inGroup := parent.(*inputs.ButtonGroup)
				s := buttonSite{b: b, parent: parent, variant: v, grouped: inGroup || inToolbar, inToolbar: inToolbar}
				p.sites = append(p.sites, s)
				if _, seen := p.byParent[parent]; !seen {
					p.parents = append(p.parents, parent)
				}
				p.byParent[parent] = append(p.byParent[parent], s)
				k := shapeKey(s)
				if p.byShape[k] == nil {
					p.byShape[k] = map[core.Widget]int{}
				}
				p.byShape[k][parent]++
			}
		}
		_, isToolbar := w.(*inputs.Toolbar)
		for _, c := range w.Children() {
			visit(c, w, inToolbar || isToolbar)
		}
	}
	visit(root, nil, false)
	return p
}

func shapeKey(s buttonSite) string { return fmt.Sprintf("%d\x00%s", s.variant, s.b.Text) }

// repeated reports whether at least two other visible buttons carry s's label
// text and variant under a parent other than s's.
func (p *buttonPage) repeated(s buttonSite) bool {
	n := 0
	for parent, c := range p.byShape[shapeKey(s)] {
		if parent != s.parent {
			n += c
		}
	}
	return n >= 2
}

// commandRow reports whether parent has a horizontal linear layout holding
// three or more visible, ungrouped buttons.
func (p *buttonPage) commandRow(parent core.Widget) bool {
	if !isHorizontal(parent) {
		return false
	}
	n := 0
	for _, s := range p.byParent[parent] {
		if !s.grouped {
			n++
		}
	}
	return n >= 3
}

// soleFilled reports whether s is the only Filled button among its Siblings.
func (p *buttonPage) soleFilled(s buttonSite) bool {
	if !s.filled() {
		return false
	}
	n := 0
	for _, o := range p.byParent[s.parent] {
		if o.filled() {
			n++
		}
	}
	return n == 1
}

func siteIDs(ss []buttonSite) string {
	ids := make([]string, len(ss))
	for i, s := range ss {
		ids[i] = s.b.ID()
	}
	return strings.Join(ids, ", ")
}

// CheckSinglePrimary flags a parent whose ungrouped Siblings include more than
// one Filled button: a region has one primary action. One finding per parent,
// naming every Filled sibling. Buttons inside a ButtonGroup or Toolbar are
// exempt — the group is one control.
func CheckSinglePrimary(root core.Widget, name string) []conformance.Finding {
	p := collectButtons(root)
	var out []conformance.Finding
	for _, parent := range p.parents {
		var filled []buttonSite
		for _, s := range p.byParent[parent] {
			if !s.grouped && s.filled() {
				filled = append(filled, s)
			}
		}
		if len(filled) < 2 {
			continue
		}
		out = append(out, conformance.Finding{
			File: name, Rule: conformance.RuleSinglePrimary, Severity: conformance.Blocking,
			Message: fmt.Sprintf("buttons %s are all Filled in %s — keep the one action the user most likely wants Filled; make the alternative that matters Outlined and the rest Text", siteIDs(filled), parent.ID()),
		})
	}
	return out
}

// CheckActionRun flags, in a parent with a horizontal linear layout, a run of
// three or more consecutive ungrouped buttons that are each Labelled and
// Contained. Another widget between them breaks the run (as in touchingRuns);
// a button that is not Labelled and Contained (a Text or icon button) breaks
// no run and is not counted in one.
func CheckActionRun(root core.Widget, name string) []conformance.Finding {
	p := collectButtons(root)
	var out []conformance.Finding
	for _, parent := range p.parents {
		if !isHorizontal(parent) {
			continue
		}
		sites := map[core.Widget]buttonSite{}
		for _, s := range p.byParent[parent] {
			sites[s.b] = s
		}
		var cur []buttonSite
		flush := func() {
			if len(cur) >= 3 {
				out = append(out, conformance.Finding{
					File: name, Rule: conformance.RuleActionRun, Severity: conformance.Advisory,
					Message: fmt.Sprintf("buttons %s line up %d contained, labelled actions in %s — keep one primary, step the others down to Text, turn vocabulary verbs into icon buttons, and move actions past the third into an overflow menu (a Button with Menu and the more_vert icon)", siteIDs(cur), len(cur), parent.ID()),
				})
			}
			cur = nil
		}
		for _, k := range core.VisibleChildren(parent.Children()) {
			if _, isButton := k.(*inputs.Button); !isButton {
				flush()
				continue
			}
			s, ok := sites[k]
			if ok && !s.grouped && s.labelled() && s.contained() {
				cur = append(cur, s)
			}
		}
		flush()
	}
	return out
}

// CheckIconFirstAction flags a Labelled, ungrouped button whose normalised
// label is in the icon vocabulary, when its entry says Anywhere, or says Dense
// and the button is Repeated, in a Command row, or inside a Toolbar. The
// button that is the only Filled one among its Siblings is exempt: the
// region's primary keeps its label. A button already using the Icon (or Close)
// variant is exempt: it already is an icon button, so telling it to become one
// is noise (its stray Text, if any, is not a labelled action this rule targets).
func CheckIconFirstAction(root core.Widget, name string) []conformance.Finding {
	p := collectButtons(root)
	var out []conformance.Finding
	for _, s := range p.sites {
		if s.grouped || !s.labelled() {
			continue
		}
		if s.b.IsIconOnly() {
			continue
		}
		icon, where, ok := conformance.IconForLabel(s.b.Text)
		if !ok {
			continue
		}
		if where == conformance.Dense && !p.repeated(s) && !p.commandRow(s.parent) && !s.inToolbar {
			continue
		}
		if p.soleFilled(s) {
			continue
		}
		out = append(out, conformance.Finding{
			File: name, Rule: conformance.RuleIconFirstAction, Severity: conformance.Advisory,
			Message: fmt.Sprintf("button %s (%q) is a verb with a recognised glyph — make it an icon button (variant Icon, icon %q) and move the label into Tooltip", s.b.ID(), s.b.Text, icon),
		})
	}
	return out
}

// buttonIconName is the glyph an icon-only button renders: its start icon,
// else its end icon.
func buttonIconName(b *inputs.Button) string {
	if b.IconName != "" {
		return b.IconName
	}
	return b.EndIconName
}

// CheckIconNeedsLabel flags an Icon-only button whose icon name is set and is
// not a universally known glyph (conformance.KnownIcon). Grouped buttons (an
// editor toolbar's formatting glyphs are a convention of their own) and
// Checkable buttons are exempt. A button with no icon name is not this rule's
// business: its glyph is set in wire code, and the static rule
// icon-button-content covers it.
func CheckIconNeedsLabel(root core.Widget, name string) []conformance.Finding {
	p := collectButtons(root)
	var out []conformance.Finding
	for _, s := range p.sites {
		if !s.iconOnly() || s.grouped || s.b.Checkable {
			continue
		}
		icon := buttonIconName(s.b)
		if icon == "" || conformance.KnownIcon(icon) {
			continue
		}
		out = append(out, conformance.Finding{
			File: name, Rule: conformance.RuleIconNeedsLabel, Severity: conformance.Advisory,
			Message: fmt.Sprintf("icon button %s shows %q, a glyph that is not universally known — give it a label, or add the glyph to the vocabulary (conformance/iconvocab.go) if it is", s.b.ID(), icon),
		})
	}
	return out
}

// CheckIconButtonTooltip flags an Icon-only button whose Tooltip is empty: an
// icon alone does not say what it does. Grouped buttons are not exempt.
func CheckIconButtonTooltip(root core.Widget, name string) []conformance.Finding {
	p := collectButtons(root)
	var out []conformance.Finding
	for _, s := range p.sites {
		if !s.iconOnly() || strings.TrimSpace(s.b.Tooltip) != "" {
			continue
		}
		out = append(out, conformance.Finding{
			File: name, Rule: conformance.RuleIconButtonTooltip, Severity: conformance.Blocking,
			Message: fmt.Sprintf("icon button %s sets no Tooltip — set Tooltip to the verb the icon stands for", s.b.ID()),
		})
	}
	return out
}

// CheckButtonAreaBudget flags a document whose visible, ungrouped Filled
// buttons together cover more than buttonAreaBudget of the laid-out page
// area. One finding per document, naming the buttons and the share. Skipped
// when the page area is zero (never laid out).
func CheckButtonAreaBudget(root core.Widget, name string) []conformance.Finding {
	rb := root.Bounds()
	return checkButtonAreaBudget(root, name, rb.W*rb.H)
}

func checkButtonAreaBudget(root core.Widget, name string, pageArea int) []conformance.Finding {
	page := pageArea
	if page <= 0 {
		return nil
	}
	p := collectButtons(root)
	var filled []buttonSite
	area := 0
	for _, s := range p.sites {
		if s.grouped || !s.filled() {
			continue
		}
		bb := s.b.Bounds()
		if bb.W <= 0 || bb.H <= 0 {
			continue
		}
		filled = append(filled, s)
		area += bb.W * bb.H
	}
	share := float64(area) / float64(page)
	if share <= buttonAreaBudget {
		return nil
	}
	return []conformance.Finding{{
		File: name, Rule: conformance.RuleButtonAreaBudget, Severity: conformance.Advisory,
		Message: fmt.Sprintf("Filled buttons %s cover %.1f%% of the page (budget %.0f%%) — keep one Filled primary per region and step the rest down to Outlined, Text or icon buttons", siteIDs(filled), share*100, buttonAreaBudget*100),
	}}
}
