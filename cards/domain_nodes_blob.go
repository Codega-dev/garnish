package cards

import (
	"fmt"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/uml"
)

// DomainNodesBlob is the editable UML widget for one models.BlobNode — a NoSQL
// document store with the same editable surface as a table: metadata
// fields plus functions and subscribers.
//
// The card roots at an inputs.Container like the uml.Card chrome it
// replaces, so the card surface reads the same. The static chrome
// (header, section titles, stamped rows hosts with their trailing
// adders) lives in domain_nodes_blob.glimmer.go Build(); the
// data-driven rows stamp through SetSource over slice sources and the
// plain .go keeps only behaviour. Structural edits mutate the model and
// report through CardCallbacks (OnRebuild swaps in a fresh card),
// exactly like the builder this card replaces.
type DomainNodesBlob struct {
	*inputs.Container

	d  *models.BlobNode
	cb CardCallbacks

	headerText *uml.EditableLabel
	del        *inputs.Button
	fieldsHost *inputs.Container
	fnHost     *inputs.Container
	subHost    *inputs.Container
	fieldAdd   *inputs.Button
	fnAdd      *inputs.Button
	subAdd     *inputs.Button
	fieldSrc   *domainFieldRowsSource
	fnSrc      *domainFunctionRowsSource
	subSrc     *domainSubscriberRowsSource
	fieldSeq   int
	fnSeq      int
	subSeq     int
}

// NewDomainNodesBlob constructs a card for d. Structural edits report through
// cb (OnRebuild swaps in a fresh card, OnMutate triggers a save);
// pass a zero CardCallbacks for previews.
func NewDomainNodesBlob(d *models.BlobNode, cb CardCallbacks) *DomainNodesBlob {
	c := &DomainNodesBlob{
		Container: inputs.NewContainer("uml_card_" + d.NodeID),
		d:         d,
		cb:        cb,
	}
	c.Build()
	c.wireBlob()
	c.refresh()
	return c
}

// wireBlob binds the Build-declared chrome: header styles and
// subscriptions, section title styles, trailing adders, and the three
// rows-host sources.
func (c *DomainNodesBlob) wireBlob() {
	if hdr, ok := core.FindByID(c, c.ID()+"_hdr").(*inputs.Container); ok && hdr != nil {
		tok := theme.Active().Tokens
		bg := tok.Surface
		hdr.SetStyle(&render.Style{
			BackgroundColor: &bg,
			Padding: render.Box{
				Left:   tok.Space(2),
				Top:    tok.Space(1),
				Right:  tok.Space(2),
				Bottom: tok.Space(1),
			},
		})
	}
	if t, ok := core.FindByID(c, c.ID()+"_hdr_text").(*uml.EditableLabel); ok && t != nil {
		c.headerText = t
		tok := theme.Active().Tokens
		fg := tok.OnSurface
		t.SetStyle(&render.Style{TextColor: &fg})
		t.SubscribeCommitted(func(s string) {
			c.d.Name = s
			fireRename(c.cb, c.d.NodeID, s)
			rebuildDomainNodesBlob(c.d, c.cb)
		})
	}
	if b, ok := core.FindByID(c, c.ID()+"_hdr_del").(*inputs.Button); ok && b != nil {
		c.del = b
		if del := deleteHandler(c.cb, c.d.NodeID, c.d.Name); del != nil {
			b.SubscribeClicked(del)
		}
	}
	for i := 0; i < 3; i++ {
		if l, ok := core.FindByID(c, fmt.Sprintf("%s_title%d", c.ID(), i)).(*inputs.Label); ok && l != nil {
			l.SetStyle(blobTitleStyle())
		}
	}
	if h, ok := core.FindByID(c, c.ID()+"_body0").(*inputs.Container); ok && h != nil {
		c.fieldsHost = h
	}
	if h, ok := core.FindByID(c, c.ID()+"_body1").(*inputs.Container); ok && h != nil {
		c.fnHost = h
	}
	if h, ok := core.FindByID(c, c.ID()+"_body2").(*inputs.Container); ok && h != nil {
		c.subHost = h
	}
	if b, ok := core.FindByID(c, c.ID()+"-add-field").(*inputs.Button); ok && b != nil {
		c.fieldAdd = b
		b.SubscribeClicked(func() { c.onAddField("field", "string") })
	}
	if b, ok := core.FindByID(c, c.ID()+"-add-function").(*inputs.Button); ok && b != nil {
		c.fnAdd = b
		b.SubscribeClicked(func() {
			c.d.Functions = append(c.d.Functions, models.Function{Name: "fn"})
			rebuildDomainNodesBlob(c.d, c.cb)
		})
	}
	if b, ok := core.FindByID(c, c.ID()+"-add-subscriber").(*inputs.Button); ok && b != nil {
		c.subAdd = b
		b.SubscribeClicked(func() {
			c.d.Subscribers = append(c.d.Subscribers, models.Subscriber{Name: "onChange", EventType: "insert"})
			rebuildDomainNodesBlob(c.d, c.cb)
		})
	}
	if c.fieldsHost != nil {
		if c.fieldAdd != nil {
			c.fieldsHost.SetTrailing(c.fieldAdd)
		}
		if c.fieldSrc == nil {
			c.fieldSrc = &domainFieldRowsSource{}
			c.fieldsHost.SetSource(c.fieldSrc, c.fieldRowItem())
		}
	}
	if c.fnHost != nil {
		if c.fnAdd != nil {
			c.fnHost.SetTrailing(c.fnAdd)
		}
		if c.fnSrc == nil {
			c.fnSrc = &domainFunctionRowsSource{}
			c.fnHost.SetSource(c.fnSrc, c.functionRowItem())
		}
	}
	if c.subHost != nil {
		if c.subAdd != nil {
			c.subHost.SetTrailing(c.subAdd)
		}
		if c.subSrc == nil {
			c.subSrc = &domainSubscriberRowsSource{}
			c.subHost.SetSource(c.subSrc, c.subscriberRowItem())
		}
	}
}

// refresh pushes the model into the declared tree: the header text and
// delete visibility plus a wholesale reseed of every rows host, exactly
// like the old clear-and-refill rebuild.
func (c *DomainNodesBlob) refresh() {
	if c.headerText != nil {
		c.headerText.SetText(c.d.Name)
	}
	if c.del != nil {
		c.del.SetVisible(deleteHandler(c.cb, c.d.NodeID, c.d.Name) != nil)
	}
	if c.fieldSrc != nil {
		c.fieldSrc.Reseed(c.d.Fields)
	}
	if c.fnSrc != nil {
		c.fnSrc.Reseed(len(c.d.Functions))
	}
	if c.subSrc != nil {
		c.subSrc.Reseed(c.d.Subscribers)
	}
}

// fieldRowItem is the fields-host item template: one stamped DomainNodesFieldRow
// per metadata field. The row card is minted per stamp with a never-reused
// sequence id, then bound once to its field; surviving instances are never
// rebound, so subscriptions cannot stack.
func (c *DomainNodesBlob) fieldRowItem() inputs.ItemTemplate {
	return func() (core.Widget, func(data.Row)) {
		c.fieldSeq++
		row := NewDomainNodesFieldRow(fmt.Sprintf("uml_%s_frow%d", c.d.NodeID, c.fieldSeq))
		done := false
		update := func(r data.Row) {
			if done {
				return
			}
			done = true
			it, ok := r.Record["field"].(domainFieldRowItem)
			if !ok {
				return
			}
			row.BindField(it.field, it.index, c.cb, c.onReorderFields, c.onDeleteField)
		}
		return row, update
	}
}

// functionRowItem is the functions-host item template: one editable label
// per function, committing back to the function's name.
func (c *DomainNodesBlob) functionRowItem() inputs.ItemTemplate {
	return func() (core.Widget, func(data.Row)) {
		c.fnSeq++
		lbl := uml.NewEditableLabel(fmt.Sprintf("uml_%s_fnrow%d_name", c.d.NodeID, c.fnSeq), "")
		done := false
		update := func(r data.Row) {
			if done {
				return
			}
			done = true
			it, ok := r.Record["function"].(domainFunctionRowItem)
			if !ok || it.index < 0 || it.index >= len(c.d.Functions) {
				return
			}
			lbl.SetText(c.d.Functions[it.index].Name)
			idx := it.index
			lbl.SubscribeCommitted(func(s string) {
				c.d.Functions[idx].Name = s
				fireMutate(c.cb)
			})
		}
		return lbl, update
	}
}

// subscriberRowItem is the subscribers-host item template: one stamped
// DomainNodesSubscriberRow per subscriber.
func (c *DomainNodesBlob) subscriberRowItem() inputs.ItemTemplate {
	return func() (core.Widget, func(data.Row)) {
		c.subSeq++
		row := NewDomainNodesSubscriberRow(fmt.Sprintf("uml_%s_subrow%d", c.d.NodeID, c.subSeq))
		done := false
		update := func(r data.Row) {
			if done {
				return
			}
			done = true
			it, ok := r.Record["subscriber"].(domainSubscriberRowItem)
			if !ok {
				return
			}
			row.BindSubscriber(it.sub, it.index, c.cb, c.onReorderSubscribers, c.onDeleteSubscriber)
		}
		return row, update
	}
}

func (c *DomainNodesBlob) onReorderFields(from, to int) {
	c.d.Fields = reorderFields(c.d.Fields, from, to)
	rebuildDomainNodesBlob(c.d, c.cb)
}

func (c *DomainNodesBlob) onDeleteField(idx int) {
	c.d.Fields = removeField(c.d.Fields, idx)
	rebuildDomainNodesBlob(c.d, c.cb)
}

func (c *DomainNodesBlob) onAddField(name, typ string) {
	c.d.Fields = append(c.d.Fields, models.TableField{Name: name, Type: typ})
	rebuildDomainNodesBlob(c.d, c.cb)
}

func (c *DomainNodesBlob) onReorderSubscribers(from, to int) {
	c.d.Subscribers = reorderSubs(c.d.Subscribers, from, to)
	rebuildDomainNodesBlob(c.d, c.cb)
}

func (c *DomainNodesBlob) onDeleteSubscriber(idx int) {
	c.d.Subscribers = removeSub(c.d.Subscribers, idx)
	rebuildDomainNodesBlob(c.d, c.cb)
}

// blobTitleStyle is the uml.Card section-title style: muted secondary
// text with the card's title padding.
func blobTitleStyle() *render.Style {
	tok := theme.Active().Tokens
	return &render.Style{
		TextColor: &tok.OnSurfaceVariant,
		Padding: render.Box{
			Left:   tok.Space(2),
			Top:    tok.Space(1),
			Right:  tok.Space(2),
			Bottom: 0,
		},
	}
}
