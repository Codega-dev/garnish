package pagetemplates

import (
	"fmt"
	"strings"

	"example.com/garnish/app/pagegen"
)

// SlotKind says how a slot's data reaches the widgets that show it. A binding
// UI reads it to decide which sources to offer: a collection can come from a
// table query or a static list, a record has to be scoped by a selection.
type SlotKind string

const (
	// SlotRows is a collection: many rows rendered by a single widget.
	SlotRows SlotKind = "rows"
	// SlotRecord is one row spread across several widgets — a form or a
	// detail view, scoped by whatever the page has selected.
	SlotRecord SlotKind = "record"
)

// Valid reports whether k is a declared kind.
func (k SlotKind) Valid() bool { return k == SlotRows || k == SlotRecord }

// Slot is a data parameter of a Template. The layout refers to it as an entity
// named "$"+Name; a caller fills it with a real entity when binding.
//
// Placeholder is not a fallback for a missing answer — it is what the template
// renders before anything is bound, which is why a freshly created page reads
// as a working page instead of an empty frame.
type Slot struct {
	// Name is the slot's identifier, referenced from the layout as "$Name".
	Name string
	Kind SlotKind
	// Doc is the one-line explanation a binding UI shows for this slot,
	// e.g. "the collection listed on the left".
	Doc         string
	Placeholder pagegen.EntitySpec
}

// SlotRef is how a layout block names a slot in Block.Entity.
func SlotRef(name string) string { return "$" + name }

// slotName returns the slot that a Block.Entity references, if any.
func slotName(entity string) (string, bool) {
	if strings.HasPrefix(entity, "$") && len(entity) > 1 {
		return entity[1:], true
	}
	return "", false
}

// Template is a named page arrangement with named data slots.
//
// The Layout is pagegen's own vocabulary, so a template can name any composite
// or catalog widget, and anything that widens pagegen's reach widens what a
// template can express.
type Template struct {
	// ID is the stable slug this template is addressed by, e.g. "list-detail".
	// Generated thumbnails and embeddings are keyed on it, so changing an ID
	// is a rename of those artifacts too.
	ID string
	// Name is the card title, e.g. "List + detail".
	Name string
	// Desc is the one-line card description. It is also retrieval text, so
	// write it the way someone would describe wanting this page.
	Desc string
	// Tags carry structural vocabulary for retrieval — widget and shape names
	// a description might reach for ("table", "master-detail", "crud").
	Tags []string
	// Curated marks a template for the picker's default grid. Everything is
	// reachable by search; Curated is only about what shows unprompted.
	Curated bool
	Slots   []Slot
	Layout  pagegen.PageLayout
}

// clone returns a Template that shares no mutable state with t.
//
// A Template is passed by value but is mostly slices and maps, so handing one
// out is handing out write access to everything under it. The registry is
// process-wide and its entries are read by every caller that creates a page, so
// one caller sorting a Tags slice in place — or a test reaching in to see what
// happens — silently rewrites what every later page is built from.
func (t Template) clone() Template {
	out := t
	out.Tags = cloneStrings(t.Tags)
	out.Slots = make([]Slot, len(t.Slots))
	for i, s := range t.Slots {
		s.Placeholder = cloneEntity(s.Placeholder)
		out.Slots[i] = s
	}
	out.Layout.Root = cloneBlock(t.Layout.Root)
	return out
}

// cloneStrings copies a slice while preserving the difference between nil and
// empty. `append([]string(nil), empty...)` returns nil, which is not the same
// value: an empty "actions" list means "no action row", a nil one means "the
// default row", and they serialise differently — so collapsing them changes both
// behaviour and every hash computed over the result.
func cloneStrings(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func cloneEntity(e pagegen.EntitySpec) pagegen.EntitySpec {
	if e.Fields != nil {
		fields := make([]pagegen.FieldSpec, len(e.Fields))
		copy(fields, e.Fields)
		e.Fields = fields
	}
	return e
}

// cloneBlock deep-copies a block tree, including the values inside Props.
//
// Copying the Props map alone is not enough: a `[]string` value shares its
// backing array with the original, so the copy is only one `props[k][0] = …`
// away from writing through.
func cloneBlock(b pagegen.Block) pagegen.Block {
	out := b
	out.Fields = cloneStrings(b.Fields)
	if b.Props != nil {
		out.Props = make(map[string]any, len(b.Props))
		for k, v := range b.Props {
			out.Props[k] = cloneValue(v)
		}
	}
	out.Children = nil
	for _, child := range b.Children {
		out.Children = append(out.Children, cloneBlock(child))
	}
	return out
}

// cloneValue copies the container types a Block prop can hold. Scalars are
// returned as they are, which is safe because they cannot be mutated in place.
func cloneValue(v any) any {
	switch t := v.(type) {
	case []string:
		return cloneStrings(t)
	case []any:
		if t == nil {
			return []any(nil)
		}
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = cloneValue(e)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = cloneValue(e)
		}
		return out
	default:
		return v
	}
}

// Slot returns the named slot.
func (t Template) Slot(name string) (Slot, bool) {
	for _, s := range t.Slots {
		if s.Name == name {
			return s, true
		}
	}
	return Slot{}, false
}

// SearchText is what retrieval embeds and matches against. It is derived rather
// than authored so it cannot drift from what the card actually says.
func (t Template) SearchText() string {
	parts := []string{t.Name, t.Desc}
	for _, s := range t.Slots {
		if s.Doc != "" {
			parts = append(parts, s.Doc)
		}
	}
	parts = append(parts, t.Tags...)
	return strings.Join(parts, ". ")
}

// BindingSummary is the card's "what data does this need" line, derived from
// the slots so it cannot disagree with what the binding step will ask for.
func (t Template) BindingSummary() string {
	var rows, records int
	for _, s := range t.Slots {
		switch s.Kind {
		case SlotRows:
			rows++
		case SlotRecord:
			records++
		}
	}
	switch {
	case rows == 0 && records == 0:
		return "No data"
	case rows == 1 && records == 1:
		return "A collection and its selected record"
	case rows == 1 && records == 0:
		return "One collection"
	case rows == 0 && records == 1:
		return "One record"
	}
	var parts []string
	if rows > 0 {
		parts = append(parts, plural(rows, "collection", "collections"))
	}
	if records > 0 {
		parts = append(parts, plural(records, "record", "records"))
	}
	return strings.Join(parts, " + ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Validate reports why a template cannot be used, if it cannot. Register calls
// it, and so does Instantiate — a caller may build a template without going
// through the registry, and a dangling slot must not reach the resolver.
func (t Template) Validate() error {
	if strings.TrimSpace(t.ID) == "" {
		return fmt.Errorf("pagetemplates: template has no ID")
	}
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("pagetemplates: template %q has no Name", t.ID)
	}
	if strings.TrimSpace(t.Desc) == "" {
		return fmt.Errorf("pagetemplates: template %q has no Desc; the picker card needs one", t.ID)
	}

	// A template whose layout has nothing in it would register happily, show up
	// as a card in the picker, and create a blank page. The root block is the
	// page scaffold itself, so "has content" means it has children.
	if len(t.Layout.Root.Children) == 0 {
		return fmt.Errorf("pagetemplates: template %q has an empty layout; it would offer a card "+
			"that creates a blank page", t.ID)
	}

	seen := map[string]bool{}
	entities := map[string]string{}
	for _, s := range t.Slots {
		if strings.TrimSpace(s.Name) == "" {
			return fmt.Errorf("pagetemplates: template %q has a slot with no Name", t.ID)
		}
		if seen[s.Name] {
			return fmt.Errorf("pagetemplates: template %q declares slot %q twice", t.ID, s.Name)
		}
		seen[s.Name] = true
		if !s.Kind.Valid() {
			return fmt.Errorf("pagetemplates: template %q slot %q has unknown kind %q", t.ID, s.Name, s.Kind)
		}
		if strings.TrimSpace(s.Placeholder.Name) == "" {
			return fmt.Errorf("pagetemplates: template %q slot %q has no placeholder entity; "+
				"an unbound page still has to render", t.ID, s.Name)
		}
		if len(s.Placeholder.Fields) == 0 {
			return fmt.Errorf("pagetemplates: template %q slot %q placeholder %q has no fields",
				t.ID, s.Name, s.Placeholder.Name)
		}
		if prior, dup := entities[foldKey(s.Placeholder.Name)]; dup {
			return fmt.Errorf("pagetemplates: template %q slots %q and %q share placeholder entity %q; "+
				"instantiation maps bound nodes back to slots by entity, so placeholders must be distinct",
				t.ID, prior, s.Name, s.Placeholder.Name)
		}
		entities[foldKey(s.Placeholder.Name)] = s.Name
	}

	referenced := map[string]bool{}
	var bad error
	walkBlocks(t.Layout.Root, func(b pagegen.Block) {
		name, ok := slotName(b.Entity)
		if !ok {
			return
		}
		if !seen[name] {
			if bad == nil {
				bad = fmt.Errorf("pagetemplates: template %q layout references undeclared slot %q", t.ID, name)
			}
			return
		}
		referenced[name] = true
	})
	if bad != nil {
		return bad
	}
	for _, s := range t.Slots {
		if !referenced[s.Name] {
			return fmt.Errorf("pagetemplates: template %q declares slot %q but no block reads it; "+
				"a binding step for it would wire nothing", t.ID, s.Name)
		}
	}
	return nil
}

// walkBlocks visits b and every block beneath it.
func walkBlocks(b pagegen.Block, fn func(pagegen.Block)) {
	fn(b)
	for _, child := range b.Children {
		walkBlocks(child, fn)
	}
}

func foldKey(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
