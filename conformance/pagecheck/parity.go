package pagecheck

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// CheckPreviewParity compares the running page against the designer's preview
// of the same file: it materializes doc (the parsed .glimmer.go) with
// cards.Materialize — the same path the designer and cmd/page-render show —
// indexes both trees by widget id, and reports one Advisory preview-parity
// finding per difference for every id present in both trees: the concrete
// type (%T), Base().IsVisible(), and the displayed text of the text-bearing
// types (Label.Text, Button.Label.Text, Chip.Label.Text, FAB.ExtendedLabel).
//
// Both trees are walked with walkAll (AllChildren where a widget offers it),
// so hidden subtrees are indexed on both sides and invisibility itself is
// what gets compared, not a reason to skip. Ids ending in _tooltip are
// skipped: the materializer stamps tooltip scaffolding the compiled page
// never builds. Ids present in only one tree are skipped too: compiled-only
// ids are widgets Go builds at run time (go-built-cells and hand-compose
// already police those), and preview-only ids are materializer scaffolding.
//
// A nil preview (nothing registered for the root type, or a headless panic
// in materialization) is not a parity result — nil, like CheckDocument's —
// and neither is a tree whose walk panics. The preview tree is unmounted
// before returning; the compiled tree belongs to the caller and is left
// alone.
func CheckPreviewParity(compiled core.Widget, doc *models.Document, reg *catalog.Registry, name string) []conformance.Finding {
	var preview core.Widget
	if !guard(func() { preview = cards.Materialize(reg, doc) }) || preview == nil {
		return nil
	}
	defer unmount(preview)
	compiledByID := indexByID(compiled)
	previewByID := indexByID(preview)
	if compiledByID == nil || previewByID == nil {
		return nil
	}
	var ids []string
	for id := range compiledByID {
		if strings.HasSuffix(id, "_tooltip") {
			continue
		}
		if _, ok := previewByID[id]; ok {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	var out []conformance.Finding
	rootID := ""
	if doc != nil {
		rootID = doc.Root.ID
	}
	for _, id := range ids {
		cw, pw := compiledByID[id], previewByID[id]
		if id != rootID {
			if ct, pt := fmt.Sprintf("%T", cw), fmt.Sprintf("%T", pw); ct != pt {
				out = append(out, parityFinding(name, id, "type "+ct, "type "+pt))
			}
		}
		if cv, pv := visibleOf(cw), visibleOf(pw); cv != pv {
			if !cv && pv {
				out = append(out, conformance.Finding{
					File: name, Line: 0, Rule: conformance.RulePreviewParity, Severity: conformance.Advisory,
					Message: fmt.Sprintf("widget %s: the constructor leaves it hidden but the file declares it shown; declare it hidden in Build() with SetVisible(false)", id),
				})
			} else {
				out = append(out, conformance.Finding{
					File: name, Line: 0, Rule: conformance.RulePreviewParity, Severity: conformance.Advisory,
					Message: fmt.Sprintf("widget %s: the file declares it hidden but the constructor shows it; remove SetVisible(false) from Build() or stop showing it in the constructor", id),
				})
			}
		}
		if !visibleOf(cw) {
			continue
		}
		if ct, pok := displayText(cw); pok {
			if pt, ok := displayText(pw); ok && ct != pt {
				out = append(out, conformance.Finding{
					File: name, Line: 0, Rule: conformance.RulePreviewParity, Severity: conformance.Advisory,
					Message: fmt.Sprintf("widget %s: the constructor leaves the text %q but the file declares %q; declare in Build() the text the constructor leaves", id, ct, pt),
				})
			}
		}
	}
	return out
}

// CheckGlimmerFileParity parses path and checks the document it declares
// against compiled, the widget its own constructor built. Each file gets a
// fresh registry so goread can register the file's own receiver root type
// without leaking across files, with project widgets resolved the way the
// live app resolves them (see CheckGlimmerFile). A page package's own test
// is expected to call it with its constructor's result, e.g.
// findings, err := pagecheck.CheckGlimmerFileParity("cards/workflow_state_card.glimmer.go", NewWorkflowStateCard()).
func CheckGlimmerFileParity(path string, compiled core.Widget) ([]conformance.Finding, error) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient(path, reg)
	if err != nil {
		return nil, err
	}
	return CheckPreviewParity(compiled, doc, reg, path), nil
}

// parityFinding phrases one side of a parity difference the way the rule
// reads: what the compiled page has against what the designer preview has.
func parityFinding(name, id, compiled, preview string) conformance.Finding {
	return conformance.Finding{
		File: name, Line: 0, Rule: conformance.RulePreviewParity, Severity: conformance.Advisory,
		Message: fmt.Sprintf("widget %s: compiled page has %s but the designer preview has %s; the preview is wrong or the file is not what runs", id, compiled, preview),
	}
}

// indexByID indexes every widget in the tree by its non-empty id, first
// occurrence wins (a tree that reuses an id is itself broken; the parity
// comparison still needs one widget per side). The walk is the same full
// walk for both trees (see walkAll in states.go), guarded like every other
// walk in this package: a widget that panics under introspection makes the
// tree unindexable (nil), not a defect.
func indexByID(root core.Widget) map[string]core.Widget {
	if root == nil {
		return nil
	}
	out := map[string]core.Widget{}
	if !guard(func() {
		walkAll(root, func(w core.Widget) {
			if w == nil {
				return
			}
			if id := w.ID(); id != "" {
				if _, dup := out[id]; !dup {
					out[id] = w
				}
			}
		})
	}) {
		return nil
	}
	return out
}

// visibleOf reads the effective visibility of a widget, defaulting to
// visible when there is nothing to read (a nil widget or a nil base is not
// hidden — it is absent, and absent ids never reach a comparison).
func visibleOf(w core.Widget) bool {
	if w == nil || w.Base() == nil {
		return true
	}
	return w.Base().IsVisible()
}

// visWord phrases a visibility bit the way a parity message reads it.
func visWord(visible bool) string {
	if visible {
		return "visible"
	}
	return "hidden"
}

// displayText reads the displayed text of the text-bearing widget types and
// reports whether the widget is one of them. Label carries Text directly;
// Button and Chip carry it on their Label sub-widget (Chip's via its
// embedded Button); a FAB's extended (pill) label reads through
// ExtendedLabel behind SetLabel.
func displayText(w core.Widget) (string, bool) {
	switch t := w.(type) {
	case *inputs.Label:
		return t.Text, true
	case *inputs.Button:
		if t.Label == nil {
			return "", true
		}
		return t.Label.Text, true
	case *inputs.Chip:
		if t.Label == nil {
			return "", true
		}
		return t.Label.Text, true
	case *inputs.FAB:
		return t.ExtendedLabel(), true
	default:
		return "", false
	}
}
