package pagetemplates

import (
	"fmt"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/pagegen"
)

// SlotTarget is one node a slot feeds. A single slot commonly feeds several:
// in a list-and-detail page the same collection drives both the table and the
// detail pane, which is exactly why the binder can scope the detail by the
// table's selection.
type SlotTarget struct {
	NodeID string
	Scope  pagegen.BindScope
	// Fields are the placeholder field names surfaced, in column order.
	Fields []string
	// FieldTargets are the node IDs displaying each field, index-aligned with
	// Fields. Populated for record scopes; nil for rows, where the widget owns
	// its own cells.
	FieldTargets []string
}

// SlotBinding is one slot and everything it feeds in the instantiated page —
// the hand-off a binding UI needs: ask once per SlotBinding, apply to every
// Target.
type SlotBinding struct {
	Slot    Slot
	Targets []SlotTarget
}

// Instance is one instantiated template: a page that already renders, plus the
// map from the template's slots to the nodes a caller still has to bind.
//
// **invariant:** every SlotBinding in Slots has at least one Target. A slot
// whose blocks failed to resolve is omitted rather than reported empty, so a
// binding UI never offers a step that would wire nothing; the resolver's gaps
// explain the omission.
type Instance struct {
	Page  *pagegen.Page
	Slots []SlotBinding
}

// Instantiate turns a template into a page named pageName.
//
// Slots are filled with their placeholder entities, so the result is unbound
// but complete: it emits, reads back, and renders with sample data. Binding
// real data is a separate step that mutates this document in place — nothing
// re-instantiates, because that would discard whatever the user edited after
// creating the page.
//
// It fails only on a malformed template or a missing registry. Anything the
// layout asked for that the catalog could not provide comes back as gaps
// alongside a working page, which is pagegen's contract and stays pagegen's
// contract here.
func Instantiate(reg *catalog.Registry, t Template, pageName string) (*Instance, []pagegen.Gap, error) {
	if reg == nil {
		return nil, nil, fmt.Errorf("pagetemplates: instantiate %q: nil registry", t.ID)
	}
	if err := t.Validate(); err != nil {
		return nil, nil, err
	}

	name := pageName
	if name == "" {
		name = t.Name
	}

	// No bindings: the picker's job is to produce a page, and choosing data is
	// the step after. Every slot therefore takes its placeholder, through the
	// same expansion a layer-1 caller's bindings would go through.
	root, bySlot, placeholders, _ := expand(t, nil, "page "+name)

	// Invert the mapping the expansion actually chose rather than assuming each
	// slot kept its placeholder's declared name — the expansion renames a
	// placeholder that would collide with a real entity, and re-deriving the
	// name here would then group nothing.
	byEntity := make(map[string]string, len(bySlot))
	for slot, entity := range bySlot {
		byEntity[foldKey(entity)] = slot
	}

	res := pagegen.NewResolver(reg, placeholders)
	res.MarkPlaceholders(placeholders)
	page, gaps := res.ResolvePage(pagegen.PageLayout{Name: name, Root: root})

	// Group the resolved bindables under the slot whose placeholder they read,
	// preserving slot declaration order so a wizard's steps are stable.
	targets := map[string][]SlotTarget{}
	for _, b := range page.Bindables {
		slot, ok := byEntity[foldKey(b.Entity)]
		if !ok {
			continue
		}
		targets[slot] = append(targets[slot], SlotTarget{
			NodeID:       b.NodeID,
			Scope:        b.Scope,
			Fields:       b.Fields,
			FieldTargets: b.FieldTargets,
		})
	}

	inst := &Instance{Page: page}
	for _, s := range t.Slots {
		if found := targets[s.Name]; len(found) > 0 {
			inst.Slots = append(inst.Slots, SlotBinding{Slot: s, Targets: found})
		}
	}
	return inst, gaps, nil
}

// substitute deep-copies a block tree, replacing each slot reference with the
// entity chosen for that slot. The copy matters: a registered template is
// shared, and expanding one must not write through to it.
func substitute(b pagegen.Block, entities map[string]string) pagegen.Block {
	// cloneBlock does the copying, including the values inside Props — copying
	// the map alone would leave a []string prop sharing its backing array with
	// the registered template.
	out := cloneBlock(b)
	if name, ok := slotName(b.Entity); ok {
		if entity, found := entities[name]; found {
			out.Entity = entity
		}
	}
	out.Children = nil
	for _, child := range b.Children {
		out.Children = append(out.Children, substitute(child, entities))
	}
	return out
}
