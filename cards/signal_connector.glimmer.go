// Edit this file visually:
//
//	GARNISH_OPEN=cards/signal_connector.glimmer.go go run ./cmd/garnish
package cards

import (
	"strconv"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (signalConnector *SignalConnector) Build() {
	signalConnector.SetLayout(layout.NewVerticalLayout(0))
	signalConnector.SetStretch(1, 1)
	signal_connector_body := core.NewBaseWidget("signal-connector-body")
	signal_connector_body.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	signal_connector_body.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	signal_connector_body.SetStretch(1, 1)
	Tree1 := inputs.NewTree("Tree1")
	Tree1.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Subscriptions", Resizable: true}})
	Tree1.HideRoot = true
	Tree1.Deletable = true
	Tree1.MinimalChrome = true
	signal_connector_body.AddChild(Tree1)
	signalConnector.AddChild(signal_connector_body)
}

// makeHandlerRow is the handler-row template: one stamped TreeNode cell per
// wired handler, rebuilt by refresh through addSignalSection — the row
// template is declared once here, and the plain .go keeps only the wiring
// behaviour (candidates, sources, arg edits) around it.
func (sc *SignalConnector) makeHandlerRow(sig catalog.SignalEntry, cands []targetCandidate, w *models.Wire, senderID string) *inputs.TreeNode {
	var paramTypes []string
	var labelFromCand string
	for _, c := range cands {
		if w.OpenDialog != "" {
			if c.openDialog == w.OpenDialog {
				labelFromCand = c.label
				break
			}
			continue
		}
		if c.openDialog == "" && c.recvID == w.ReceiverID && c.method.Name == w.Method {
			paramTypes = c.method.ParamTypes
			labelFromCand = c.label
			break
		}
	}
	// A wire whose candidate can't be resolved right now — an untitled page
	// whose handler scan hasn't run, a receiver renamed underneath it — still
	// carries its own arg types. Read the slot types off the wire so the row
	// keeps its editors instead of collapsing to bare parens that hide (and
	// make uneditable) the args the wire will emit.
	if len(paramTypes) == 0 && len(w.Args) > 0 {
		paramTypes = make([]string, len(w.Args))
		for i, a := range w.Args {
			paramTypes[i] = a.Type
		}
	}

	sigName, recvID, method := sig.Name, w.ReceiverID, w.Method
	rowID := sc.ID() + "-hr-" + w.ReceiverID + "-" + w.Method
	row := core.NewBaseWidget(rowID)
	hl := layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight))
	hl.CrossAlign = core.AlignCenter // labels + inputs of different natural heights align on row centre
	row.SetLayout(hl)

	if len(w.Args) == 0 {
		// Nullary→nullary or pass-through: render the whole call as one
		// label (labelFromCand already includes the param type for the
		// pass-through case, e.g. "designer.HandleDarkMode(bool)").
		text := labelFromCand
		if text == "" {
			switch {
			case w.OpenDialog != "":
				// Dialog page no longer registered (deleted / renamed) — still
				// show the wire so the user can see and remove it.
				text = "Open dialog: " + w.OpenDialog
			case recvID != "":
				text = recvID + "." + method + "()"
			default:
				text = method + "()"
			}
		}
		row.AddChild(inputs.NewLabel(rowID+"-lbl", text))
	} else {
		// Constant-args call: splice the typed inputs inside the parens.
		// Slots with at least one matching signal param get a FreeSolo
		// Autocomplete (options: "arg0", "arg1", …; free text = constant).
		// Slots with no matching signal param get the plain typed input.
		prefix := method
		if recvID != "" {
			prefix = recvID + "." + method
		}
		row.AddChild(rigidLabel(rowID+"-open", prefix+"("))
		for i, t := range paramTypes {
			if i >= len(w.Args) {
				break
			}
			if i > 0 {
				row.AddChild(rigidLabel(rowID+"-sep-"+strconv.Itoa(i), ","))
			}
			// Collect the signal-fed sources this slot can bind to: payload
			// indices, declared payload fields, bound record columns.
			sources := sc.argSourcesFor(sig, senderID, t)
			if len(sources) > 0 {
				row.AddChild(sc.makeArgSelect(rowID, i, t, sigName, recvID, method, sources, w, senderID))
			} else if in := sc.makeArgInput(rowID, i, t, sigName, recvID, method, w, senderID); in != nil {
				row.AddChild(in)
			}
		}
		row.AddChild(rigidLabel(rowID+"-close", ")"))
	}

	node := &inputs.TreeNode{}
	node.Cells = []core.Widget{row}
	return node
}

// makeArgSelect is the per-slot select template for a slot the signal can
// feed: the source select alone when signal-bound, or the select paired
// with the typed constant editor so the value stays editable in place.
func (sc *SignalConnector) makeArgSelect(rowID string, i int, t, sigName, recvID, method string, sources []argSource, w *models.Wire, senderID string) core.Widget {
	caseVal := w.Case // captured now: w points into doc.Wires, which refresh may reslice
	inID := rowID + "-arg-" + strconv.Itoa(i)
	opts := make([]string, 0, len(sources)+1)
	for _, s := range sources {
		opts = append(opts, s.label)
	}
	opts = append(opts, argSelectOther)

	cb := inputs.NewComboBox(inID+"-sel", opts)
	// Outlined to match the constant editors beside it: a tree normally wants
	// bare cells, but here the select is nested inline in the method-call text,
	// so it needs the same field chrome as the typed inputs it sits next to.
	cb.Trigger().SetVariant(theme.TextInputOutlined)
	cb.Trigger().SetSize(theme.TextInputSizeSmall)
	cb.MinWidth = 0 // hug content (widest option + chevron); drop the standalone 180px floor

	// Reflect the current binding in the selected row: the source option
	// whose Arg the slot currently holds, else "Other…".
	isConst := !w.Args[i].FromSignal
	cb.Selected = len(opts) - 1 // default to "Other…"
	for j, s := range sources {
		if argSourceMatches(s.arg, w.Args[i]) {
			cb.Selected = j
			break
		}
	}

	slotType := t
	argIdx := i
	cb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		sc.switchArgSource(senderID, sigName, recvID, method, caseVal, argIdx, slotType, sources, ev.Index)
	})

	if !isConst {
		// Signal-bound: the select alone carries the binding.
		return cb
	}
	// Constant slot: pair the select with the typed editor so the value is
	// editable in place without reopening the dropdown.
	wrap := core.NewBaseWidget(inID + "-wrap")
	hl := layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight))
	hl.CrossAlign = core.AlignCenter
	wrap.SetLayout(hl)
	wrap.AddChild(cb)
	if in := sc.makeArgInput(rowID, i, t, sigName, recvID, method, w, senderID); in != nil {
		wrap.AddChild(in)
	}
	return wrap
}
