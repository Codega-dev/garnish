package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// The handler picker is the connector's "Add handler…" affordance: a
// filterable dropdown over the compatible page-receiver targets. It replaced
// a flat list that had grown to hundreds of undifferentiated rows once
// projectmethods started scanning whole page directories — a list nobody
// could read, of functions nobody could identify.
//
// It is a CONFIGURED inputs.ComboBox, not a widget: the single "This page"
// heading is GroupBy, the filter is its Autocomplete trigger, and each row's
// synopsis is its OptionDetail (the M3 two-line list item). An earlier
// revision hand-built a Popover + TextInput + Tree here and re-implemented
// what the ComboBox already did.

// pickerGroup is one heading in the picker tree with the candidates under it.
type pickerGroup struct {
	title string
	cands []targetCandidate
}

// groupCandidates arranges candidates under the single "This page"
// heading: the picker offers page-receiver methods only, in scan order,
// so there is nothing to rank or cluster. The heading names the receiver
// for the emitted call.
func groupCandidates(cands []targetCandidate, rootType string) []pickerGroup {
	if len(cands) == 0 {
		return nil
	}
	recvType := cands[0].recvType
	if recvType == "" {
		recvType = rootType
	}
	return []pickerGroup{{
		title: "This page (" + recvType + ")",
		cands: cands,
	}}
}

// newHandlerPicker builds the "Add handler…" dropdown over cands: an
// Autocomplete ComboBox whose options are the candidates in grouped order,
// with each group's heading supplied by GroupBy and each row's synopsis by
// OptionDetail. onPick fires with the chosen candidate.
//
// The label the dropdown shows is the candidate's callable — the receiver is
// already named by its heading, so a row reads "bindData()" under
// "This page (Bugs)" rather than repeating itself.
func newHandlerPicker(id string, cands []targetCandidate, rootType string, onPick func(targetCandidate)) *inputs.ComboBox {
	cb := inputs.NewComboBox(id, nil)
	cb.SetComboVariant(inputs.ComboAutocomplete) // the trigger IS the filter box
	flat := configureHandlerPicker(cb, cands, rootType)
	cb.SetPlaceholder("Add handler…")
	cb.Trigger().SetVariant(theme.TextInputBare)
	cb.Trigger().SetSize(theme.TextInputSizeSmall)
	cb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		if ev.Index < 0 || ev.Index >= len(flat) {
			return
		}
		onPick(flat[ev.Index])
	})
	return cb
}

// configureHandlerPicker loads cands into cb in grouped order: the options
// are the candidates' labels, GroupBy supplies each group's heading and
// OptionDetail each row's doc line; nothing is selected. It returns the
// candidates in option order, which a pick index maps back through.
func configureHandlerPicker(cb *inputs.ComboBox, cands []targetCandidate, rootType string) []targetCandidate {
	groups := groupCandidates(cands, rootType)
	var flat []targetCandidate
	var labels, headings []string
	for _, g := range groups {
		for _, c := range g.cands {
			flat = append(flat, c)
			labels = append(labels, pickerOptionLabel(c))
			headings = append(headings, g.title)
		}
	}
	cb.SetOptions(labels)
	cb.Selected = -1
	cb.GroupBy = func(idx int, _ string) string {
		if idx < 0 || idx >= len(headings) {
			return ""
		}
		return headings[idx]
	}
	cb.OptionDetail = func(idx int, _ string) string {
		if idx < 0 || idx >= len(flat) {
			return ""
		}
		return flat[idx].method.Doc
	}
	return flat
}

// pickerOptionLabel is the row text for one candidate: its callable with
// params, or the dialog action's own label.
func pickerOptionLabel(c targetCandidate) string {
	if c.kind == candDialog {
		return c.label
	}
	return formatMethodLabel(c.method)
}
