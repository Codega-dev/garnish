package pagegen

import (
	"fmt"
	"strings"
)

// TemplateLibrary is the page-template collection pagegen expands
// PageLayout.Template and PageLayout.Describe against.
//
// It is an interface, and pagegen ships no implementation, because the library
// is built on top of pagegen: a template's layout is a Block tree, so the
// package that holds templates necessarily imports this one. Inverting the
// dependency here is what lets the designer's picker and a layer-1 model reach
// the same templates through the same expansion, instead of each growing its
// own.
//
// **invariant:** Expand either returns ok with a Root that names no slots, or
// returns !ok with at least one Gap explaining why.
type TemplateLibrary interface {
	// Expand resolves a layout that names or describes a template into a
	// concrete block tree.
	//
	// entities is the spec's own entity list. The library needs it to tell a
	// binding that names something real from one that names a table the spec
	// never declared — the latter must fall back to the template's placeholder,
	// because substituting it would produce a widget bound to nothing.
	Expand(layout PageLayout, entities []EntitySpec) (TemplateExpansion, bool)
	// TemplateIDs lists every template the library holds, sorted. It is the
	// candidate set a Gap offers when a name matched nothing.
	TemplateIDs() []string
}

// TemplateExpansion is one expanded template: the block tree to resolve, plus
// what the expansion had to invent along the way.
type TemplateExpansion struct {
	// Root is the concrete block tree, with every slot substituted for either a
	// caller-supplied entity or the template's placeholder.
	Root Block
	// TemplateID is the template that answered. It differs from what the layout
	// asked for whenever a Describe line was resolved by retrieval, which is
	// precisely the case a caller wants to see reported back.
	TemplateID string
	// Placeholders are the sample entities substituted for slots the layout did
	// not bind. They exist so an unbound page still renders, and they are not
	// part of the schema — nothing creates a table for them.
	Placeholders []EntitySpec
	Gaps         []Gap
}

// expandLayout resolves a template-bearing layout through lib, returning the
// layout to resolve, the placeholder entities to resolve it against, and the
// gaps that describe whatever could not be decided.
//
// A layout that names no template passes through untouched, so callers can hand
// every page to it without asking first.
func expandLayout(layout PageLayout, entities []EntitySpec, lib TemplateLibrary) (PageLayout, []EntitySpec, []Gap) {
	if !layout.UsesTemplate() {
		return layout, nil, nil
	}

	where := "page " + layout.Name
	if lib == nil {
		// Not an error: the page still has whatever Root it carried, and a
		// caller that never configured a library is not asking for templates.
		return layout, nil, []Gap{{
			Where: where,
			Kind:  GapUnknownTemplate,
			Context: fmt.Sprintf("layout asks for template %q but no template library is configured; "+
				"the page was resolved from its own root block", layout.templateRequest()),
		}}
	}

	exp, ok := lib.Expand(layout, entities)
	if !ok {
		gaps := exp.Gaps
		if len(gaps) == 0 {
			gaps = []Gap{{
				Where:      where,
				Kind:       GapUnknownTemplate,
				Candidates: lib.TemplateIDs(),
				Context: fmt.Sprintf("no template matched %q; the page was resolved from its own root block",
					layout.templateRequest()),
			}}
		}
		return layout, nil, gaps
	}

	gaps := exp.Gaps
	if len(layout.Root.Children) > 0 || strings.TrimSpace(layout.Root.Primitive) != "" {
		// Both were supplied. Expanding wins because that is what the caller
		// named most specifically, but silently discarding a hand-written tree
		// would hide real intent.
		gaps = append(gaps, Gap{
			Where: where,
			Kind:  GapDropped,
			Context: fmt.Sprintf("layout supplies both a root block and template %q; the template was expanded "+
				"and the root block ignored", exp.TemplateID),
		})
	}
	layout.Root = exp.Root
	return layout, exp.Placeholders, gaps
}

// templateRequest is what the layout asked for, for a message.
func (p PageLayout) templateRequest() string {
	if t := strings.TrimSpace(p.Template); t != "" {
		return t
	}
	return strings.TrimSpace(p.Describe)
}
