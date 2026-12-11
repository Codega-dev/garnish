package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/uml"
)

// DomainNodesSubscriberRow is one editable Subscriber row for the domain node
// cards (blob / series): a MUI two-line list item with the drag handle,
// the center column (name over the event descriptor), the click-to-cycle
// event chip, and the delete button:
//
//	[≡] onUserAdded                       [insert ▾]  [×]
//	    fires after every insert
//
// The static row skeleton lives in
// domain_nodes_subscriber_row.glimmer.go Build(); this binds one
// subscriber's data. The row has no conditional structure — every child
// is always present — so behaviour only pushes values and subscribes.
type DomainNodesSubscriberRow struct {
	*core.BaseWidget

	handle *inputs.DragHandle
	name   *uml.EditableLabel
	desc   *inputs.Label
	event  *inputs.Button
	del    *inputs.Button
}

// NewDomainNodesSubscriberRow builds an unbound subscriber row. Bind one
// subscriber with BindSubscriber before showing it; binding once per
// instance is enough, since the stamped hosts rebuild rows wholesale on
// every structural edit.
func NewDomainNodesSubscriberRow(id string) *DomainNodesSubscriberRow {
	r := &DomainNodesSubscriberRow{BaseWidget: core.NewBaseWidget(id)}
	r.Build()
	r.wireRow()
	return r
}

// wireRow resolves the Build-declared children into fields behaviour binds.
func (r *DomainNodesSubscriberRow) wireRow() {
	if h, ok := core.FindByID(r, r.ID()+"_drag").(*inputs.DragHandle); ok && h != nil {
		r.handle = h
	}
	if w, ok := core.FindByID(r, r.ID()+"_name").(*uml.EditableLabel); ok && w != nil {
		r.name = w
	}
	if l, ok := core.FindByID(r, r.ID()+"_desc").(*inputs.Label); ok && l != nil {
		r.desc = l
	}
	if b, ok := core.FindByID(r, r.ID()+"_event").(*inputs.Button); ok && b != nil {
		r.event = b
	}
	if b, ok := core.FindByID(r, r.ID()+"_del").(*inputs.Button); ok && b != nil {
		r.del = b
	}
}

// BindSubscriber binds one subscriber's data: seeds the name and
// descriptor, labels the event chip, and subscribes commits. The chip
// click cycles the event type, repaints the chip and descriptor, and
// reports through cb. Call once per row instance — the stamped hosts
// mint a fresh row per reseed, so subscriptions never stack.
func (r *DomainNodesSubscriberRow) BindSubscriber(s *models.Subscriber, idx int, cb CardCallbacks, onReorder func(from, to int), onDelete func(idx int)) {
	if r.handle != nil {
		r.handle.Index = idx
		if onReorder != nil {
			r.handle.SubscribeReorder(func(ev inputs.ReorderEvent) { onReorder(ev.From, ev.To) })
		}
	}
	if r.name != nil {
		r.name.SetText(s.Name)
		r.name.SubscribeCommitted(func(v string) {
			s.Name = v
			fireMutate(cb)
		})
	}
	if r.desc != nil {
		tok := theme.Active().Tokens
		r.desc.SetStyle(&render.Style{TextColor: &tok.OnSurfaceVariant})
		r.desc.SetText(subscriberDescriptor(s.EventType))
	}
	if r.event != nil {
		r.event.SetText(normaliseEventLabel(s.EventType))
		r.event.SubscribeClicked(func() {
			s.EventType = nextEventType(s.EventType)
			r.event.SetText(normaliseEventLabel(s.EventType))
			if r.desc != nil {
				r.desc.SetText(subscriberDescriptor(s.EventType))
				r.desc.Repaint()
			}
			fireMutate(cb)
		})
	}
	if r.del != nil && onDelete != nil {
		r.del.SubscribeClicked(func() { onDelete(idx) })
	}
}
