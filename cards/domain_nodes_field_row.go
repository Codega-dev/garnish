package cards

import (
	"strings"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/uml"
)

// DomainNodesFieldRow is one editable TableField row for the domain node cards
// (blob / file / series):
//
//	[≡] Name (primary)             [validators]  [×]
//	    type (secondary, muted)
//	    values: a,b,c             (only when type=="enum")
//	    check: <expr>             (only when Check is set; "+ check" placeholder otherwise)
//	    desc: <text>              (only when Description is set; "+ desc" placeholder otherwise)
//
// The static row skeleton lives in domain_nodes_field_row.glimmer.go
// Build(); this binds one field's data. The enum attribute row is the
// only conditional structure: it is declared in Build and toggled with
// SetVisible, so the row card owns no child-list mutation.
//
// The row writes through to the caller's field on every commit and
// reports structural edits (reorder / delete) through onReorder /
// onDelete, so the same row serves the blob / file / series field slices.
type DomainNodesFieldRow struct {
	*core.BaseWidget

	handle *inputs.DragHandle
	name   *uml.EditableLabel
	typ    *uml.EditableLabel
	enum   *uml.EditableLabel
	check  *uml.EditableLabel
	desc   *uml.EditableLabel
	val    *uml.EditableLabel
	del    *inputs.Button
}

// NewDomainNodesFieldRow builds an unbound field row. Bind a field with
// BindField before showing it; binding once per instance is enough, since
// the stamped hosts rebuild rows wholesale on every structural edit.
func NewDomainNodesFieldRow(id string) *DomainNodesFieldRow {
	r := &DomainNodesFieldRow{BaseWidget: core.NewBaseWidget(id)}
	r.Build()
	r.wireRow()
	return r
}

// wireRow resolves the Build-declared children into fields behaviour binds.
func (r *DomainNodesFieldRow) wireRow() {
	if h, ok := core.FindByID(r, r.ID()+"_drag").(*inputs.DragHandle); ok && h != nil {
		r.handle = h
	}
	if w, ok := core.FindByID(r, r.ID()+"_name").(*uml.EditableLabel); ok && w != nil {
		r.name = w
	}
	if w, ok := core.FindByID(r, r.ID()+"_type").(*uml.EditableLabel); ok && w != nil {
		r.typ = w
	}
	if w, ok := core.FindByID(r, r.ID()+"_enum").(*uml.EditableLabel); ok && w != nil {
		r.enum = w
	}
	if w, ok := core.FindByID(r, r.ID()+"_check").(*uml.EditableLabel); ok && w != nil {
		r.check = w
	}
	if w, ok := core.FindByID(r, r.ID()+"_desc").(*uml.EditableLabel); ok && w != nil {
		r.desc = w
	}
	if w, ok := core.FindByID(r, r.ID()+"_val").(*uml.EditableLabel); ok && w != nil {
		r.val = w
	}
	if b, ok := core.FindByID(r, r.ID()+"_del").(*inputs.Button); ok && b != nil {
		r.del = b
	}
}

// BindField binds one field's data: seeds the editable labels, toggles
// the conditional enum row, and subscribes commits. Call once per row
// instance — the stamped hosts mint a fresh row per reseed, so
// subscriptions never stack.
func (r *DomainNodesFieldRow) BindField(f *models.TableField, idx int, cb CardCallbacks, onReorder func(from, to int), onDelete func(idx int)) {
	if r.handle != nil {
		r.handle.Index = idx
		if onReorder != nil {
			r.handle.SubscribeReorder(func(ev inputs.ReorderEvent) { onReorder(ev.From, ev.To) })
		}
	}
	if r.name != nil {
		r.name.SetText(f.Name)
		r.name.SubscribeCommitted(func(s string) {
			f.Name = s
			fireMutate(cb)
		})
	}
	if r.typ != nil {
		r.typ.SetText(f.Type)
		r.typ.SubscribeCommitted(func(s string) {
			f.Type = s
			// Editing the type to "enum" reveals the enum-values row
			// inline; any other type hides it again.
			r.setEnumVisible(strings.TrimSpace(s) == "enum")
			fireMutate(cb)
		})
	}
	if r.enum != nil {
		r.enum.SetText("values: " + strings.Join(f.EnumValues, ","))
		r.enum.SubscribeCommitted(func(s string) {
			f.EnumValues = ParseEnumList(s)
			fireMutate(cb)
		})
		r.setEnumVisible(strings.TrimSpace(f.Type) == "enum")
	}
	if r.check != nil {
		r.check.SetText(attrText("check: ", f.Check, "+ check"))
		r.check.SubscribeCommitted(func(s string) {
			f.Check = parseAttrText(s, "check: ", "+ check")
			fireMutate(cb)
		})
	}
	if r.desc != nil {
		r.desc.SetText(attrText("desc: ", f.Description, "+ desc"))
		r.desc.SubscribeCommitted(func(s string) {
			f.Description = parseAttrText(s, "desc: ", "+ desc")
			fireMutate(cb)
		})
	}
	if r.val != nil {
		r.val.SetText(f.Validators)
		r.val.SubscribeCommitted(func(s string) {
			f.Validators = s
			fireMutate(cb)
		})
	}
	if r.del != nil && onDelete != nil {
		r.del.SubscribeClicked(func() { onDelete(idx) })
	}
}

// setEnumVisible toggles the conditional enum-values attribute row.
// Nil-tolerated before the wiring resolves.
func (r *DomainNodesFieldRow) setEnumVisible(v bool) {
	if r.enum != nil {
		r.enum.SetVisible(v)
	}
}
