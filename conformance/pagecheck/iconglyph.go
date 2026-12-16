// Live icon and glyph checks: what the static gates cannot see.
//
// Plan 581's unknown-icon rule and Plan 571's glyph gate read garnish source
// literals. Neither sees what a designed page shows at run time: an icon name
// or a text that arrives from a record, a sample row, a wizard-configured
// ValueIcon, or a host-registered icon provider. Since the icon-missing seam,
// an unresolved name draws the missing-icon glyph (indeterminate_question_box);
// a rune the UI font lacks draws the missing-glyph box. These checks run where
// the page checks already build the real widget tree with preview or real rows
// (CheckDocument, CheckWidget), so that is where a live check belongs. Using
// theme.Active().KnownIcon also honours any name a host registers at run time,
// which a static scan cannot know; a bare theme with no icon set falls back to
// the shipped set (iconTheme).
//
// Both rules are Blocking: each is a defect a user sees, not a composition
// taste. See docs/kb/conformance/live-icons-and-glyphs.md.
package pagecheck

import (
	"fmt"
	"strings"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/canvas"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/icons/material"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// iconCheckedCatalogNames is the catalog-name set the icon check handles
// directly: one entry per glimmer catalog widget with a catalog.FieldIcon
// field, except the empty-state owners. An empty-state owner carries its
// icon as EmptyIcon and owns an EmptyState ("<id>-empty") built from its
// Empty* fields; those owners are handled by the single generic empty-owner
// rule in CheckIconUnresolved (based on the owned id and the EmptyIcon
// field), not by the type switch, so they are absent here. The coverage
// test (TestIconRuleCoversCatalogIconWidgets) pins the direct bijection
// against glimmer's catalog.All() minus the EmptyIcon owners, plus the
// generic rule covering every EmptyIcon owner. EmptyState carries two
// (Icon and ActionIcon); its row and value icons are Labels among its
// children, judged by the Label case.
var iconCheckedCatalogNames = []string{
	"Accordion",
	"Avatar",
	"Badge",
	"Button",
	"Chip",
	"EmptyState",
	"FAB",
	"Label",
	"Link",
	"Notice",
	"RecordButton",
	"TextInput",
}

// emptyOwnerEntries lists every glimmer catalog widget carrying an EmptyIcon
// FieldIcon field: the empty-state owners the generic rule reports. Each
// entry holds the catalog Name, the finding kind (the lowercased Name, the
// same spelling the direct cases use) and the catalog Get closure reading
// the owner's EmptyIcon field.
type emptyOwnerEntry struct {
	name string
	kind string
	get  func(core.Widget) any
}

// collectEmptyOwnerEntries returns the empty-state owners in catalog.All()
// order: every entry with an EmptyIcon FieldIcon field.
func collectEmptyOwnerEntries() []emptyOwnerEntry {
	var out []emptyOwnerEntry
	for _, e := range glimcat.All() {
		spec, ok := e.LookupField("EmptyIcon")
		if !ok || spec.Type != glimcat.FieldIcon {
			continue
		}
		out = append(out, emptyOwnerEntry{name: e.Name, kind: strings.ToLower(e.Name), get: spec.Get})
	}
	return out
}

// emptyOwnerIcon reads the EmptyIcon field of w through the catalog entry
// that declares it, without naming the owner type: each candidate Get is
// tried until one does not panic on the concrete type. It returns the icon
// value and the finding kind. ok is false when w declares no EmptyIcon
// FieldIcon field.
func emptyOwnerIcon(w core.Widget, entries []emptyOwnerEntry) (icon, kind string, ok bool) {
	for _, en := range entries {
		var v any
		matched := false
		func() {
			defer func() { _ = recover() }()
			v = en.get(w)
			matched = true
		}()
		if !matched {
			continue
		}
		s, _ := v.(string)
		return s, en.kind, true
	}
	return "", "", false
}

// shippedIconTheme stands in for the active theme when that theme carries no
// icon set: a headless check (cmd/redesign-gate, the page sweeps, pagegen)
// often runs with the bare zero Theme, whose nil provider resolves nothing,
// so every name would read as unknown. The page is drawn with the shipped
// set (themes.Light and themes.Dark both carry material.Set), so that is
// what a name is judged against there.
var shippedIconTheme = &theme.Theme{Icons: material.Set}

// iconTheme is the theme CheckIconUnresolved resolves names against: the
// active theme when it has an icon provider (so a host-registered name
// counts as known), else shippedIconTheme.
func iconTheme() *theme.Theme {
	if th := theme.Active(); th.Icons != nil {
		return th
	}
	return shippedIconTheme
}

// CheckIconUnresolved flags, on the built page, any Label, Button, Chip,
// Avatar, Badge, Notice, TextInput, Accordion, FAB, Link, RecordButton,
// EmptyState (Icon and ActionIcon) or empty-state owner (EmptyIcon) icon name
// the theme cannot resolve. A non-empty name with !iconTheme().KnownIcon(n)
// shows the
// missing-icon glyph. Tree rows and value icons are Labels among the Tree's
// children, so the Label case covers them. Direct fields are read by
// concrete type, no reflection; empty-owner icons are read through the
// catalog's EmptyIcon field; a widget's own parts are skipped exactly as
// CheckTextTruncation skips them (visitManaged), so a Button and its own
// Label part never double-report.
//
// Some owners build their icon parts under an ID visitManaged cannot see as
// theirs and copy the owner's icon name onto them: a TextInput's
// "<id>_adorn" adornment, an Accordion's "<id>_hdr" header, an EmptyState's
// "<id>-icon" Label (Icon) and "<id>-action" Button (ActionIcon). The owner
// reports the name, so those parts are skipped here. An empty-state owner
// that shows its empty state owns an EmptyState ("<id>-empty") built from
// its Empty* fields: the owner reports EmptyIcon, so the owned EmptyState
// and its icon and action parts are skipped too (its action icon is always
// theme.IconAdd, so the skip loses nothing). Each use of a name is reported
// once.
func CheckIconUnresolved(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	th := iconTheme()
	flag := func(id, kind, icon string) {
		if icon == "" || th.KnownIcon(icon) {
			return
		}
		out = append(out, conformance.Finding{
			File: name, Rule: conformance.RuleIconUnresolved, Severity: conformance.Blocking,
			Message: fmt.Sprintf("%s %s names icon %q, which the icon set does not have; it shows the missing-icon glyph — use a name from the set (docs/kb/icons.md)", kind, id, icon),
		})
	}
	// skip holds the icon parts an owner already reported. visitManaged
	// visits a parent before its children, so the owner adds them first.
	skip := map[core.Widget]bool{}
	emptyEntries := collectEmptyOwnerEntries()
	visitManaged(root, nil, false, func(w core.Widget, ownChrome bool) {
		if ownChrome || skip[w] {
			return
		}
		// The single empty-owner rule: any catalog widget with an EmptyIcon
		// field owns an EmptyState ("<id>-empty") built from its Empty*
		// fields. The owner reports EmptyIcon once, so the owned EmptyState
		// and its icon and action parts are skipped. The owned state is
		// built on first use, so it is absent until the owner has shown its
		// empty state once; the owner's icon is still reported then.
		if icon, kind, ok := emptyOwnerIcon(w, emptyEntries); ok {
			if es, found := core.FindByID(w, w.ID()+"-empty").(*inputs.EmptyState); found {
				skip[es] = true
				skipEmptyStateParts(skip, es)
			}
			flag(w.ID(), kind, icon)
			return
		}
		switch t := w.(type) {
		case *inputs.Label:
			flag(t.ID(), "label", t.IconName)
			flag(t.ID(), "label", t.EndIconName)
		case *inputs.Button:
			flag(t.ID(), "button", t.IconName)
			flag(t.ID(), "button", t.EndIconName)
		case *inputs.Chip:
			flag(t.ID(), "chip", t.Icon)
		case *inputs.Avatar:
			flag(t.ID(), "avatar", t.Icon)
		case *inputs.Badge:
			flag(t.ID(), "badge", t.Icon)
		case *inputs.Notice:
			flag(t.ID(), "notice", t.Icon)
		case *inputs.TextInput:
			// An adornment is the icon Label only while the matching icon
			// name is set; a caller-supplied adornment is judged on its own.
			if t.LeadingIcon() != "" && t.StartAdornment != nil {
				skip[t.StartAdornment] = true
			}
			if t.TrailingIcon() != "" && t.EndAdornment != nil {
				skip[t.EndAdornment] = true
			}
			flag(t.ID(), "textinput", t.LeadingIcon())
			flag(t.ID(), "textinput", t.TrailingIcon())
		case *inputs.Accordion:
			// The header Label carries IconName (or EndIconName) after
			// Draw; IconName is the authored field and is read even before
			// the first frame.
			if h := t.Header(); h != nil {
				skip[h] = true
			}
			flag(t.ID(), "accordion", t.IconName)
		case *inputs.EmptyState:
			skipEmptyStateParts(skip, t)
			flag(t.ID(), "emptystate", t.Icon)
			flag(t.ID(), "emptystate", t.ActionIcon)
		case *inputs.FAB:
			flag(t.ID(), "fab", t.IconName)
			flag(t.ID(), "fab", t.EndIconName)
		case *inputs.Link:
			flag(t.ID(), "link", t.IconName)
			flag(t.ID(), "link", t.EndIconName)
		case *inputs.RecordButton:
			flag(t.ID(), "recordbutton", t.IconName)
			flag(t.ID(), "recordbutton", t.EndIconName)
		}
	})
	return out
}

// skipEmptyStateParts marks an EmptyState's icon Label ("<id>-icon", which
// carries Icon) and action Button ("<id>-action", which carries ActionIcon)
// as already reported by their owner. glimmer's EmptyState Build declares
// both under those fixed IDs.
func skipEmptyStateParts(skip map[core.Widget]bool, e *inputs.EmptyState) {
	for _, part := range []string{"-icon", "-action"} {
		if w := core.FindByID(e, e.ID()+part); w != nil {
			skip[w] = true
		}
	}
}

// CheckUndrawableText flags text holding a rune canvas.MissingUIGlyphs reports,
// which the bundled UI font cannot draw. Every run a widget paints itself
// through core.TextPainter is judged, so a Button, Chip, Badge, menu title,
// Tree subheader or any other TextPainter text is covered by the widget that
// paints it. Text no run covers keeps a concrete case: Notice fields (Notice
// paints no run), Tree column titles (reported under their own kind, with the
// run pass skipping them so each title is counted once), and a Label, Button
// or Avatar the layout has not measured yet, which reports no runs but still
// declares its text. The finding names the first missing rune in string order
// and the text's first 40 runes. Fields are read by concrete type, no
// reflection; a Button and its own Label part are not double-counted
// (visitManaged already marks own parts). A hidden widget, or one under a
// hidden ancestor, is skipped with everything else in its subtree: a hidden
// subtree paints nothing (see hiddenInTree in structure.go).
func CheckUndrawableText(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	flag := func(id, kind, text string) {
		missing := canvas.MissingUIGlyphs(text)
		if len(missing) == 0 {
			return
		}
		first := firstMissingRune(text, missing)
		out = append(out, conformance.Finding{
			File: name, Rule: conformance.RuleUndrawableText, Severity: conformance.Blocking,
			Message: fmt.Sprintf("%s %s text %q has U+%04X %c, which the UI font cannot draw; use an icon field or words", kind, id, truncateText(text, 40), first, first),
		})
	}
	visitManaged(root, nil, false, func(w core.Widget, ownChrome bool) {
		if ownChrome {
			return
		}
		// A hidden widget, or one under a hidden ancestor, paints
		// nothing — its runs and the text it declares both stay off
		// screen — so nothing in its subtree is judged, runs or
		// concrete cases alike. Same exemption the truncation check
		// takes (structure.go) and CheckTextContrast gets by walking
		// core.VisibleChildren.
		if hiddenInTree(w) {
			return
		}
		// Text no run covers: Notice paints no core.TextRun, so its fields
		// are read by concrete type.
		if n, ok := w.(*inputs.Notice); ok {
			if strings.TrimSpace(n.Title) != "" {
				flag(n.ID(), "notice", n.Title)
			}
			if strings.TrimSpace(n.Body) != "" {
				flag(n.ID(), "notice", n.Body)
			}
		}
		// A Tree's column titles are reported under their own kind; the run
		// pass below skips them so each title is counted once.
		treeTitles := map[string]bool{}
		if tr, ok := w.(*inputs.Tree); ok {
			for _, col := range tr.Columns() {
				if strings.TrimSpace(col.Title) != "" {
					flag(tr.ID(), "tree column", col.Title)
					treeTitles[col.Title] = true
				}
			}
		}
		// Every run a widget paints itself is judged, so a Button, Chip,
		// Badge, menu title, Tree subheader or any other TextPainter text
		// the font cannot draw is flagged by the widget that paints it.
		runsJudged := false
		if tp, ok := w.(core.TextPainter); ok {
			for _, run := range tp.PaintedText() {
				if strings.TrimSpace(run.Text) == "" || treeTitles[run.Text] {
					continue
				}
				flag(w.ID(), widgetKind(w), run.Text)
				runsJudged = true
			}
		}
		// A TextPainter the layout has not measured reports no runs, but
		// still declares the text it will paint: read that by concrete type
		// so the check judges a widget before its first layout too. A
		// measured painter is judged by its runs alone, never double-counted.
		if !runsJudged {
			switch t := w.(type) {
			case *inputs.Label:
				if strings.TrimSpace(t.Text) != "" {
					flag(t.ID(), "label", t.Text)
				}
			case *inputs.Button:
				if strings.TrimSpace(t.Text) != "" {
					flag(t.ID(), "button", t.Text)
				}
			case *inputs.Avatar:
				if strings.TrimSpace(t.Label) != "" {
					flag(t.ID(), "avatar", t.Label)
				}
			}
		}
	})
	return out
}

// firstMissingRune is the first rune of text that the missing set holds, in
// string order — so the reported rune is stable regardless of the order
// MissingUIGlyphs returns its set in.
func firstMissingRune(text string, missing []rune) rune {
	set := map[rune]bool{}
	for _, r := range missing {
		set[r] = true
	}
	for _, r := range text {
		if set[r] {
			return r
		}
	}
	return missing[0]
}
