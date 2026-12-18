package pages

import (
	"encoding/json"
	"sort"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/omniblocks"
	"example.com/garnish/app/ops"
	"example.com/omni/omnitable"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// This file adapts the Configure-data wizard to omni-table fence blocks (the
// wiki editor's live tables), replacing omniblocks' hand-built "Table
// binding" dialog. The block is projected into a synthetic one-node document
// (a Tree target + its Dataset), the wizard edits that, and every commit maps
// the Dataset back onto the fence body.

// fenceTableTarget is the synthetic node/dataset Target id the adapter uses.
const fenceTableTarget = "omni-table"

// installFenceTableWizard hands omniblocks the wizard opener. Called once at
// startup (NewMainPage), before any document parses build embeds.
func installFenceTableWizard() {
	omniblocks.ConfigureTableBinding = openFenceTableWizard
}

// fenceFilterOps are the filter operators the clause editor represents
// faithfully (operatorIndex renders them). Anything else a hand-authored
// fence carries (_in lists, _gte/_lte, non-string operands, …) is preserved
// opaquely: the wizard never shows it and the commit writes it back verbatim.
var fenceFilterOps = map[string]bool{
	string(models.OpEq): true, string(models.OpNeq): true,
	string(models.OpSearch): true, string(models.OpILike): true,
	string(models.OpGt): true, string(models.OpLt): true,
}

// fenceFilterRefs splits a fence block's filter JSON into the clauses the
// wizard can edit (constant refs) and an opaque remainder it must preserve.
// Representable: a bare string value (equals), or a single-operator object
// {"_op": "string"} with a supported operator.
func fenceFilterRefs(raw string) (refs map[string]models.Ref, opaque map[string]any) {
	refs, opaque = map[string]models.Ref{}, map[string]any{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return refs, opaque
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return refs, opaque // validated upstream; treat unparsable as empty
	}
	for field, v := range m {
		switch val := v.(type) {
		case string:
			refs[field] = models.RefConstant(val)
		case map[string]any:
			if len(val) == 1 {
				for op, operand := range val {
					if s, ok := operand.(string); ok && fenceFilterOps[op] {
						refs[field] = models.Ref{Kind: models.RefKindConstant, Source: s, Op: models.FilterOp(op)}
					}
				}
			}
			if _, ok := refs[field]; !ok {
				opaque[field] = v
			}
		default:
			opaque[field] = v
		}
	}
	return refs, opaque
}

// fenceFilterJSON renders the wizard-authored constant clauses plus the
// preserved opaque remainder back to single-line filter JSON ("" when empty).
// A clause the user re-authored on an opaque field wins over the remainder.
// Non-constant refs (widget/context/record) have no fence representation
// and are dropped — a fence page has no widgets to read.
func fenceFilterJSON(filter map[string]models.Ref, opaque map[string]any) string {
	out := map[string]any{}
	for field, v := range opaque {
		out[field] = v
	}
	for field, ref := range filter {
		if ref.Kind != models.RefKindConstant {
			continue
		}
		out[field] = map[string]any{ref.Operator(): ref.Source}
	}
	if len(out) == 0 {
		return ""
	}
	b, err := json.Marshal(out) // sorted keys → a stable fence body
	if err != nil {
		return ""
	}
	return string(b)
}

// fenceDocFromBlock projects blk into the synthetic document the wizard
// edits, returning the doc and the opaque filter remainder to merge back on
// commit. An unbound block (no table) yields a doc with no dataset — the
// wizard's "pick a data source first" state.
func fenceDocFromBlock(blk omnitable.Block) (*models.Document, map[string]any) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: fenceTableTarget})
	refs, opaque := fenceFilterRefs(blk.Params["filter"])
	table := strings.TrimSpace(blk.Params["table"])
	if table == "" {
		return doc, opaque
	}
	cols := make([]models.ColumnBinding, len(blk.Columns))
	for i, f := range blk.Columns {
		cols[i] = models.ColumnBinding{Field: f}
	}
	ds := models.Dataset{
		Name:    datasetName(fenceTableTarget),
		Target:  fenceTableTarget,
		Op:      ops.TableQuery{Field: table},
		Columns: cols,
	}
	if len(refs) > 0 {
		ds.Filter = refs
	}
	doc.Datasets = []models.Dataset{ds}
	return doc, opaque
}

// fenceBlockFromDoc maps the edited synthetic document back onto base:
// table, columns, and filter come from the dataset; everything else on the
// block (hierarchy, insertDefaults, hand-authored computed:/actions: keys)
// is untouched. No dataset (the Standalone pick) unbinds the block.
func fenceBlockFromDoc(doc *models.Document, base omnitable.Block, opaque map[string]any) omnitable.Block {
	blk := base
	blk.Query = "table"
	blk.Columns = nil
	params := map[string]string{}
	for k, v := range base.Params {
		params[k] = v
	}
	params["table"] = ""
	delete(params, "filter")
	blk.Params = params
	ds := datasetForTarget(doc, fenceTableTarget)
	if ds == nil {
		return blk
	}
	if lq, ok := ds.Op.(interface{ QueryField() string }); ok {
		blk.Params["table"] = lq.QueryField()
	}
	for _, f := range ds.Fields() {
		if f != "" {
			blk.Columns = append(blk.Columns, f)
		}
	}
	if f := fenceFilterJSON(ds.Filter, opaque); f != "" {
		blk.Params["filter"] = f
	}
	return blk
}

// openFenceTableWizard opens the Configure-data wizard on a fence block —
// omniblocks' ConfigureTableBinding hook. Mirrors openBindingWizard's modal
// chrome; the dialog mounts on the embed's top-level root (the embed itself
// is only as big as the table) and pumps its async fetches through the
// embed's frame hook.
func openFenceTableWizard(host core.Widget, addFrameHook func(func()) func(), blk omnitable.Block, commit func(omnitable.Block)) {
	doc, opaque := fenceDocFromBlock(blk)

	// One server-schema describe per dialog session, shared by every closure.
	var schema map[string][]schemaColumn
	loadSchema := func() map[string][]schemaColumn {
		if schema == nil {
			schema = projectSchemaFields("")
			if schema == nil {
				schema = map[string][]schemaColumn{}
			}
		}
		return schema
	}

	// The embed widget is table-sized; the modal needs the window, so mount
	// it on the outermost ancestor.
	top := host
	for p := top.Parent(); p != nil; p = p.Parent() {
		top = p
	}

	ct := NewConfigureData()

	modal := dialogs.NewDialog("configure-fence-table")
	modal.Title = "Configure data — " + omnitable.Fence
	modal.MaxWidthVariant = dialogs.DialogMaxWidthMD
	modal.FullWidth = true
	modal.SetContent(ct)
	modal.SetParent(top)

	closeBtn := inputs.NewButton("configure-fence-close", "")
	closeBtn.SetVariant(theme.ButtonIcon)
	closeBtn.SetFlat(true)
	closeBtn.SetIconName(theme.IconClose)
	closeBtn.SubscribeClicked(func() { modal.Close() })
	modal.AddHeaderAction(closeBtn)

	ct.SubscribeFinished(func() { modal.Close() })

	reopening := false
	relayout := func() {
		if !modal.IsOpen() {
			return
		}
		reopening = true
		modal.Close()
		reopening = false
		w, h := pickerBounds(top)
		modal.Show(w, h)
	}

	ct.Configure(fenceTableTarget, bindingContext{
		doc: func() *models.Document { return doc },
		tables: func() []string {
			names := make([]string, 0, len(loadSchema()))
			for t := range loadSchema() {
				names = append(names, t)
			}
			sort.Strings(names)
			return names
		},
		columnsFor:  func(table string) []string { return columnNames(loadSchema()[table]) },
		columnsMeta: func(table string) []schemaColumn { return loadSchema()[table] },
		template:    func() (ids, labels []string) { return nil, nil },
		kind:        bindRows,
		fenceTable:  true,
		commit: func() {
			commit(fenceBlockFromDoc(doc, blk, opaque))
		},
		resize: relayout,
	})

	unpump := addFrameHook(ct.Poll)
	modal.SubscribeDismissed(func() {
		if !reopening {
			unpump()
		}
	})

	w, h := pickerBounds(top)
	modal.Show(w, h)
}
