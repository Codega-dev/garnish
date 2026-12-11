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

// DomainNodesFile is the editable UML widget for one models.File. Files only
// carry metadata fields — no functions or subscribers (memory: no dead
// controls — those affordances don't function on blob storage).
//
// The card roots at an inputs.Container like the uml.Card chrome it
// replaces, so the card surface reads the same. The static chrome
// (header, fields section with its trailing adder) lives in
// domain_nodes_file.glimmer.go Build(); the data-driven field rows
// stamp through SetSource over a slice source and the plain .go keeps
// only behaviour. Structural edits mutate the model and report through
// CardCallbacks (OnRebuild swaps in a fresh card), exactly like the
// builder this card replaces.
type DomainNodesFile struct {
	*inputs.Container

	f  *models.File
	cb CardCallbacks

	headerText *uml.EditableLabel
	del        *inputs.Button
	fieldsHost *inputs.Container
	fieldAdd   *inputs.Button
	fieldSrc   *domainFieldRowsSource
	fieldSeq   int
}

// NewDomainNodesFile constructs a card for f. Structural edits report through
// cb (OnRebuild swaps in a fresh card, OnMutate triggers a save);
// pass a zero CardCallbacks for previews.
func NewDomainNodesFile(f *models.File, cb CardCallbacks) *DomainNodesFile {
	c := &DomainNodesFile{
		Container: inputs.NewContainer("uml_card_" + f.NodeID),
		f:         f,
		cb:        cb,
	}
	c.Build()
	c.wireFile()
	c.refresh()
	return c
}

// wireFile binds the Build-declared chrome: header styles and
// subscriptions, the fields title style, the trailing adder, and the
// rows-host source.
func (c *DomainNodesFile) wireFile() {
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
			c.f.Name = s
			fireRename(c.cb, c.f.NodeID, s)
			rebuildDomainNodesFile(c.f, c.cb)
		})
	}
	if b, ok := core.FindByID(c, c.ID()+"_hdr_del").(*inputs.Button); ok && b != nil {
		c.del = b
		if del := deleteHandler(c.cb, c.f.NodeID, c.f.Name); del != nil {
			b.SubscribeClicked(del)
		}
	}
	if l, ok := core.FindByID(c, c.ID()+"_title0").(*inputs.Label); ok && l != nil {
		l.SetStyle(blobTitleStyle())
	}
	if h, ok := core.FindByID(c, c.ID()+"_body0").(*inputs.Container); ok && h != nil {
		c.fieldsHost = h
	}
	if b, ok := core.FindByID(c, c.ID()+"-add-field").(*inputs.Button); ok && b != nil {
		c.fieldAdd = b
		b.SubscribeClicked(func() { c.onAddField("field", "string") })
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
}

// refresh pushes the model into the declared tree: the header text and
// delete visibility plus a wholesale reseed of the fields host, exactly
// like the old clear-and-refill rebuild.
func (c *DomainNodesFile) refresh() {
	if c.headerText != nil {
		c.headerText.SetText(c.f.Name)
	}
	if c.del != nil {
		c.del.SetVisible(deleteHandler(c.cb, c.f.NodeID, c.f.Name) != nil)
	}
	if c.fieldSrc != nil {
		c.fieldSrc.Reseed(c.f.Fields)
	}
}

// fieldRowItem is the fields-host item template: one stamped DomainNodesFieldRow
// per metadata field. The row card is minted per stamp with a never-reused
// sequence id, then bound once to its field; surviving instances are never
// rebound, so subscriptions cannot stack.
func (c *DomainNodesFile) fieldRowItem() inputs.ItemTemplate {
	return func() (core.Widget, func(data.Row)) {
		c.fieldSeq++
		row := NewDomainNodesFieldRow(fmt.Sprintf("uml_%s_frow%d", c.f.NodeID, c.fieldSeq))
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

func (c *DomainNodesFile) onReorderFields(from, to int) {
	c.f.Fields = reorderFields(c.f.Fields, from, to)
	rebuildDomainNodesFile(c.f, c.cb)
}

func (c *DomainNodesFile) onDeleteField(idx int) {
	c.f.Fields = removeField(c.f.Fields, idx)
	rebuildDomainNodesFile(c.f, c.cb)
}

func (c *DomainNodesFile) onAddField(name, typ string) {
	c.f.Fields = append(c.f.Fields, models.TableField{Name: name, Type: typ})
	rebuildDomainNodesFile(c.f, c.cb)
}
